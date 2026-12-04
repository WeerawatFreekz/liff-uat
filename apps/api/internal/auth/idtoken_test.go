package auth

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

var b64 = base64.RawURLEncoding

func jwk(kid string, k *ecdsa.PrivateKey) map[string]string {
	pad := func(b []byte) []byte { return append(make([]byte, 32-len(b)), b...) }
	return map[string]string{
		"kty": "EC", "crv": "P-256", "kid": kid, "alg": "ES256", "use": "sig",
		"x": b64.EncodeToString(pad(k.X.Bytes())), "y": b64.EncodeToString(pad(k.Y.Bytes())),
	}
}

func sign(t *testing.T, k *ecdsa.PrivateKey, header, claims map[string]any) string {
	t.Helper()
	h, _ := json.Marshal(header)
	c, _ := json.Marshal(claims)
	in := b64.EncodeToString(h) + "." + b64.EncodeToString(c)
	d := sha256.Sum256([]byte(in))
	r, s, err := ecdsa.Sign(rand.Reader, k, d[:])
	if err != nil {
		t.Fatal(err)
	}
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	s.FillBytes(sig[32:])
	return in + "." + b64.EncodeToString(sig)
}

type fakeLINE struct {
	srv     *httptest.Server
	keys    []map[string]string
	fetches atomic.Int32
	down    atomic.Bool
}

func newFakeLINE(t *testing.T) *fakeLINE {
	f := &fakeLINE{}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/verify":
			_ = r.ParseForm()
			if r.PostForm.Get("client_id") == "1" {
				_, _ = w.Write([]byte(`{"iss":"https://access.line.me","sub":"Uremote","aud":"1"}`))
				return
			}
			w.WriteHeader(400)
		case "/certs":
			f.fetches.Add(1)
			if f.down.Load() {
				w.WriteHeader(503)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"keys": f.keys})
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func TestVerifyLocal(t *testing.T) {
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	other, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	line := newFakeLINE(t)
	line.keys = []map[string]string{jwk("k1", key)}

	now := time.Unix(1_800_000_000, 0)
	v := &LineVerifier{
		ChannelIDs: []string{"2012859865", "2012859867"},
		Client:     line.srv.Client(),
		CertsURL:   line.srv.URL + "/certs",
		Now:        func() time.Time { return now },
	}
	hdr := map[string]any{"typ": "JWT", "alg": "ES256", "kid": "k1"}
	claims := func(mod func(map[string]any)) map[string]any {
		c := map[string]any{
			"iss": "https://access.line.me", "sub": "Uabc", "aud": "2012859867",
			"exp": now.Add(time.Hour).Unix(), "iat": now.Unix(), "name": "Taro", "picture": "https://p/x",
		}
		if mod != nil {
			mod(c)
		}
		return c
	}
	ctx := context.Background()

	id, err := v.Verify(ctx, sign(t, key, hdr, claims(nil)))
	if err != nil || id.UserID != "Uabc" || id.Name != "Taro" || id.Picture != "https://p/x" {
		t.Fatalf("valid token: %+v %v", id, err)
	}

	bad := map[string]string{
		"wrong channel": sign(t, key, hdr, claims(func(c map[string]any) { c["aud"] = "999" })),
		"wrong issuer":  sign(t, key, hdr, claims(func(c map[string]any) { c["iss"] = "https://evil" })),
		"expired":       sign(t, key, hdr, claims(func(c map[string]any) { c["exp"] = now.Add(-2 * time.Minute).Unix() })),
		"issued later":  sign(t, key, hdr, claims(func(c map[string]any) { c["iat"] = now.Add(10 * time.Minute).Unix() })),
		"no subject":    sign(t, key, hdr, claims(func(c map[string]any) { delete(c, "sub") })),
		"other key":     sign(t, other, hdr, claims(nil)),
		"HS256":         sign(t, key, map[string]any{"alg": "HS256", "kid": "k1"}, claims(nil)),
		"alg none":      sign(t, key, map[string]any{"alg": "none", "kid": "k1"}, claims(nil)),
		"garbage":       "a.b.c",
		"two parts":     "a.b",
	}
	// A valid signature with the payload swapped.
	good := sign(t, key, hdr, claims(nil))
	forged := sign(t, key, hdr, claims(func(c map[string]any) { c["sub"] = "Uother" }))
	bad["swapped payload"] = good[:indexDot(good)] + forged[indexDot(forged):lastDot(forged)] + good[lastDot(good):]

	for name, tok := range bad {
		if _, err := v.Verify(ctx, tok); !errors.Is(err, ErrInvalidToken) {
			t.Errorf("%s: want ErrInvalidToken, got %v", name, err)
		}
	}

	// Keys are cached: all of the above used one fetch.
	if n := line.fetches.Load(); n != 1 {
		t.Errorf("certs fetched %d times, want 1", n)
	}

	// LINE rotates keys: an unknown kid triggers one refetch, then works.
	key2, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	line.keys = append(line.keys, jwk("k2", key2))
	v.keys().triedAt = time.Time{} // pretend the retry window has passed
	if _, err := v.Verify(ctx, sign(t, key2, map[string]any{"alg": "ES256", "kid": "k2"}, claims(nil))); err != nil {
		t.Fatalf("rotated key: %v", err)
	}
	// Forged kids cannot make us refetch again within the window.
	before := line.fetches.Load()
	for range 5 {
		_, _ = v.Verify(ctx, sign(t, key, map[string]any{"alg": "ES256", "kid": "nope"}, claims(nil)))
	}
	if line.fetches.Load() != before {
		t.Errorf("unknown kids caused %d extra fetches", line.fetches.Load()-before)
	}
}

func TestVerifyFallsBackWhenKeysUnavailable(t *testing.T) {
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	line := newFakeLINE(t)
	line.down.Store(true)
	var fellBack bool
	v := &LineVerifier{
		ChannelIDs: []string{"1"},
		Client:     line.srv.Client(),
		CertsURL:   line.srv.URL + "/certs",
		VerifyURL:  line.srv.URL + "/verify",
		OnFallback: func(error) { fellBack = true },
	}
	tok := sign(t, key, map[string]any{"alg": "ES256", "kid": "k1"}, map[string]any{
		"iss": "https://access.line.me", "sub": "U1", "aud": "1",
		"exp": time.Now().Add(time.Hour).Unix(), "iat": time.Now().Unix(),
	})
	id, err := v.Verify(context.Background(), tok)
	if !fellBack || err != nil || id.UserID != "Uremote" {
		t.Fatalf("fallback: called=%v id=%+v err=%v", fellBack, id, err)
	}
}

func indexDot(s string) int {
	for i := range s {
		if s[i] == '.' {
			return i
		}
	}
	return -1
}

func lastDot(s string) int {
	for i := len(s) - 1; i >= 0; i-- {
		if s[i] == '.' {
			return i
		}
	}
	return -1
}
