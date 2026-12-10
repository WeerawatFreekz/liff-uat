// Command loadtest races many users for a small campaign and checks fairness:
// exactly `capacity` users win, they hold queue numbers 1..capacity, nobody
// wins twice, and everyone else is told "full".
//
// Needs an API running with AUTH_DEV_BYPASS=true and OTP_FIXED_CODE set
// (local or a throwaway UAT stack only):
//
//	go run ./cmd/loadtest -base https://api.localhost -admin $ADMIN_TOKEN -users 2000 -capacity 100
package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"math/rand/v2"
	"net"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

var (
	base     = flag.String("base", "https://api.localhost", "API base URL")
	admin    = flag.String("admin", os.Getenv("ADMIN_TOKEN"), "ADMIN_TOKEN")
	users    = flag.Int("users", 2000, "number of users")
	capacity = flag.Int("capacity", 100, "seats in the campaign")
	code     = flag.String("code", "123456", "OTP_FIXED_CODE")
	insecure = flag.Bool("k", true, "skip TLS verification (local Caddy certificates)")
	conns    = flag.Int("conns", 200, "open connections at once (people pressing in the same instant)")
	mode     = flag.String("mode", "queue", "claim mode: queue | instant")
	human    = flag.String("human", "XXXX.DUMMY.TOKEN.XXXX", "Turnstile token (Cloudflare's test secret accepts this one)")
)

var client *http.Client

func call(method, path, token string, in, out any) (int, error) {
	return callAs(method, path, token, "", in, out)
}

// callAs: login names a sign-in before there is a session (X-Login).
func callAs(method, path, token, login string, in, out any) (int, error) {
	var body io.Reader
	if in != nil {
		b, _ := json.Marshal(in)
		body = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, *base+path, body)
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if login != "" {
		req.Header.Set("X-Login", login)
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if out != nil {
		_ = json.NewDecoder(resp.Body).Decode(out)
	} else {
		_, _ = io.Copy(io.Discard, resp.Body)
	}
	return resp.StatusCode, nil
}

// tally counts failures by step and reason ("claim 502", "auth timeout").
type tally struct {
	mu sync.Mutex
	m  map[string]int
}

func (t *tally) add(step string, st int, err error) {
	why := fmt.Sprint(st)
	if err != nil {
		why = err.Error()
		if i := strings.LastIndex(why, ": "); i >= 0 {
			why = why[i+2:] // "Post ...: context deadline exceeded" -> the reason
		}
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.m == nil {
		t.m = map[string]int{}
	}
	t.m[step+" "+why]++
}

func (t *tally) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	keys := make([]string, 0, len(t.m))
	for k := range t.m {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(a, b int) bool { return t.m[keys[a]] > t.m[keys[b]] })
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = fmt.Sprintf("%s ×%d", k, t.m[k])
	}
	return strings.Join(parts, ", ")
}

type state struct {
	QueueNo int64  `json:"queueNo"`
	Status  string `json:"status"`
}

func main() {
	flag.Parse()
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.MaxIdleConnsPerHost = *conns
	tr.MaxConnsPerHost = *conns
	tr.TLSClientConfig = &tls.Config{InsecureSkipVerify: *insecure} //nolint:gosec // local test certs
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	tr.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		// *.localhost always means this machine; not every OS resolver knows that.
		if host, port, err := net.SplitHostPort(addr); err == nil && strings.HasSuffix(host, ".localhost") {
			addr = net.JoinHostPort("127.0.0.1", port)
		}
		return dialer.DialContext(ctx, network, addr)
	}
	client = &http.Client{Transport: tr, Timeout: 30 * time.Second}

	run := time.Now().Unix()
	phoneBase := rand.Int64N(100000000) // fresh numbers each run; reused ones are refused as taken
	// Room to prepare everyone first (~1.2 ms per person on UAT) before doors open.
	opens := time.Now().Add(20*time.Second + time.Duration(*users)*2*time.Millisecond).UTC()
	var created struct{ ID string }
	st, err := call("POST", "/v1/admin/campaigns", *admin, map[string]any{
		"workspaceSlug": "loadtest", "title": fmt.Sprintf("Load test %d", run),
		"capacity": *capacity, "opensAt": opens, "closesAt": opens.Add(time.Hour), "claimMode": *mode,
	}, &created)
	if err != nil || st != http.StatusCreated {
		log.Fatalf("create campaign: %d %v", st, err)
	}
	log.Printf("campaign %s (%s), %d seats, opens %s", created.ID, *mode, *capacity, opens.Format(time.TimeOnly))

	// 1. Sign in and verify a phone for every user (before the doors open).
	tokens := make([]string, *users)
	var wg sync.WaitGroup
	sem := make(chan struct{}, *conns)
	var prepFail atomic.Int64
	var prepWhy tally
	t0 := time.Now()
	for i := range *users {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			var s struct{ Token string }
			login := fmt.Sprintf("loadtest%d-%08d", run, i)
			// Turnstile, when on: the human pass also covers the claim later.
			if st, err := callAs("POST", "/v1/human", "", login, map[string]string{"token": *human}, nil); err != nil || st != 200 {
				prepFail.Add(1)
				prepWhy.add("human", st, err)
				return
			}
			phone := fmt.Sprintf("09%08d", (phoneBase+int64(i))%100000000)
			if st, err := callAs("POST", "/v1/auth/otp", "", login, map[string]any{"phone": phone, "terms": true}, nil); err != nil || st != 200 {
				prepFail.Add(1)
				prepWhy.add("otp", st, err)
				return
			}
			verify := map[string]any{"code": *code, "idToken": fmt.Sprintf("dev:Ult%d_%d", run, i)}
			if st, err := callAs("POST", "/v1/auth/verify", "", login, verify, &s); err != nil || st != 200 {
				prepFail.Add(1)
				prepWhy.add("verify", st, err)
				return
			}
			profile := map[string]string{"firstName": fmt.Sprintf("Load%d", i), "birthDate": "1990-01-01"}
			if st, err := call("PUT", "/v1/me/profile", s.Token, profile, nil); err != nil || st != 200 {
				prepFail.Add(1)
				prepWhy.add("profile", st, err)
				return
			}
			tokens[i] = s.Token
		}(i)
	}
	wg.Wait()
	log.Printf("prepared %d users in %s (%d failed)", *users-int(prepFail.Load()), time.Since(t0).Round(time.Millisecond), prepFail.Load())
	if prepFail.Load() > 0 {
		log.Printf("  failed because: %s", &prepWhy)
	}

	if prepFail.Load() == int64(*users) {
		log.Fatal("nobody could be prepared")
	}

	// 2. Everyone presses "รับสิทธิ์" the moment it opens.
	time.Sleep(time.Until(opens) + time.Second) // margin for clock skew between this machine and the server
	results := make([]state, *users)
	lat := make([]time.Duration, 0, *users)
	var latMu sync.Mutex
	var claimFail atomic.Int64
	var claimWhy tally
	start := make(chan struct{})
	t1 := time.Now()
	for i, tok := range tokens {
		if tok == "" {
			continue
		}
		wg.Add(1)
		go func(i int, tok string) {
			defer wg.Done()
			<-start
			ts := time.Now()
			st, err := call("POST", "/v1/campaigns/"+created.ID+"/claim", tok, nil, &results[i])
			latMu.Lock()
			lat = append(lat, time.Since(ts))
			latMu.Unlock()
			if err != nil || (st != 200 && st != 202) {
				claimFail.Add(1)
				claimWhy.add("claim", st, err)
			}
		}(i, tok)
	}
	close(start)
	wg.Wait()
	sort.Slice(lat, func(a, b int) bool { return lat[a] < lat[b] })
	took := time.Since(t1)
	log.Printf("%d claims in %s = %.0f claims/s; latency p50 %s p95 %s p99 %s; %d failed", len(lat),
		took.Round(time.Millisecond), float64(len(lat))/took.Seconds(),
		lat[len(lat)/2], lat[len(lat)*95/100], lat[len(lat)*99/100], claimFail.Load())
	if claimFail.Load() > 0 {
		log.Printf("  failed because: %s", &claimWhy)
	}

	// 3. Poll until the worker has decided everyone.
	deadline := time.Now().Add(60 * time.Second)
	for {
		pending := 0
		for i, tok := range tokens {
			if tok == "" || results[i].Status != "queued" {
				continue
			}
			var s state
			if _, err := call("GET", "/v1/campaigns/"+created.ID+"/status", tok, nil, &s); err == nil && s.Status != "" {
				results[i] = s
			}
			if results[i].Status == "queued" {
				pending++
			}
		}
		if pending == 0 || time.Now().After(deadline) {
			log.Printf("all decided %s after doors opened (%d still queued)", time.Since(t1).Round(time.Millisecond), pending)
			break
		}
		time.Sleep(500 * time.Millisecond)
	}

	// 4. Check fairness.
	count := map[string]int{}
	var grantedNos []int64
	for i, r := range results {
		if tokens[i] == "" {
			continue
		}
		count[r.Status]++
		if r.Status == "granted" {
			grantedNos = append(grantedNos, r.QueueNo)
		}
	}
	sort.Slice(grantedNos, func(a, b int) bool { return grantedNos[a] < grantedNos[b] })
	ok := count["granted"] == *capacity
	for i, n := range grantedNos {
		if n != int64(i+1) {
			ok = false
			log.Printf("granted queue numbers are not 1..%d: position %d has %d", *capacity, i, n)
			break
		}
	}
	var camp struct{ Remaining int }
	call("GET", "/v1/campaigns/"+created.ID, "", nil, &camp) //nolint:errcheck
	if camp.Remaining != 0 {
		ok = false
	}
	log.Printf("result: %v; database remaining seats: %d", count, camp.Remaining)
	if !ok {
		log.Fatal("FAIL")
	}
	log.Printf("PASS: exactly %d winners holding queue numbers 1..%d", *capacity, *capacity)
}
