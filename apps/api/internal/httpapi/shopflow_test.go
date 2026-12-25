//go:build shopflow

package httpapi

// Run from apps/api: go test -tags shopflow -count=1 -run '^TestShopFlow$' -v ./internal/httpapi
// This suite never takes a database address, credentials or an API URL from .env.
// The owner seeds fixtures and checks invariants. HTTP handlers and workers use app_user.

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/migrate"
	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/phone"
	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/queue"
)

type flowDB struct {
	owner, app *pgxpool.Pool
	cache      *redis.Client
}

func flowContainer(t *testing.T, port, data string, env []string, args ...string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 40*time.Second)
	defer cancel()
	run := []string{"run", "-d", "--rm", "--pull=never", "-p", "127.0.0.1::" + port, "--tmpfs", data}
	for _, pair := range env {
		name, _, _ := strings.Cut(pair, "=")
		run = append(run, "-e", name)
	}
	cmd := exec.CommandContext(ctx, "docker", append(run, args...)...)
	cmd.Env = append(os.Environ(), env...)
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("start temporary container: %v", err)
	}
	id := strings.TrimSpace(string(out))
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := exec.CommandContext(ctx, "docker", "stop", "-t", "3", id).Run(); err != nil {
			t.Errorf("stop test container %s: %v", id, err)
		}
	})
	out, err = exec.CommandContext(ctx, "docker", "port", id, port+"/tcp").Output()
	if err != nil {
		t.Fatal(err)
	}
	addr := strings.TrimSpace(string(out))
	if host, _, err := net.SplitHostPort(addr); err != nil || host != "127.0.0.1" {
		t.Fatal("unexpected test port mapping")
	}
	return addr
}

func newFlowDB(t *testing.T) *flowDB {
	initDir, err := filepath.Abs("../../../../infra/postgres/init")
	if err != nil {
		t.Fatal(err)
	}
	rootPass, appPass := rand.Text(), rand.Text()
	pg := flowContainer(t, "5432", "/var/lib/postgresql/data",
		[]string{"POSTGRES_PASSWORD=" + rootPass, "APP_DB_PASSWORD=" + appPass, "POSTGRES_DB=shopflow"},
		"--mount", "type=bind,source="+initDir+",target=/docker-entrypoint-initdb.d,readonly", "postgres:17-alpine")
	addr := flowContainer(t, "6379", "/data", nil, "valkey/valkey:8-alpine", "valkey-server", "--maxmemory-policy", "noeviction")
	cache := redis.NewClient(&redis.Options{Addr: addr})
	t.Cleanup(func() { cache.Close() })
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	dsn := func(role, pass string) string {
		return fmt.Sprintf("postgres://%s:%s@%s/shopflow?sslmode=disable", role, pass, pg)
	}
	pool := func(role, pass string) *pgxpool.Pool {
		db, err := pgxpool.New(ctx, dsn(role, pass))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(db.Close)
		return db
	}
	owner := pool("postgres", rootPass)
	for owner.Ping(ctx) != nil || cache.Ping(ctx).Err() != nil {
		if ctx.Err() != nil {
			t.Fatal("temporary Postgres / Valkey did not become ready")
		}
		time.Sleep(150 * time.Millisecond)
	}
	if err := migrate.Run(ctx, dsn("postgres", rootPass), quiet()); err != nil {
		t.Fatal(err)
	}
	app := pool("app_user", appPass)
	var ordinary bool
	if err := app.QueryRow(ctx, "SELECT current_user='app_user' AND NOT rolsuper AND NOT rolbypassrls FROM pg_roles WHERE rolname=current_user").Scan(&ordinary); err != nil || !ordinary {
		t.Fatalf("expected application role with RLS: %v", err)
	}
	return &flowDB{owner, app, cache}
}

type flowUser struct {
	id, token string
	line      bool
	admin     bool
}

type shopFlow struct {
	*flowDB
	ctx                             context.Context
	s                               *Server
	handler                         http.Handler
	a, b, a1, a2, b1                string
	alice, bob, staff, buyer, other flowUser
}

func (db *flowDB) fixture(t *testing.T) *shopFlow {
	crypto, err := phone.NewCrypto(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{DB: db.app, Redis: db.cache, Phone: crypto, Queue: &queue.Queue{R: db.cache}, Log: quiet()}
	f := &shopFlow{flowDB: db, ctx: t.Context(), s: s, handler: s.Routes()}
	shop := func(name, code string) string {
		return f.id(t, "INSERT INTO workspaces(slug,name,redeem_code) VALUES($1,$2,$3) RETURNING id::text", rand.Text(), name, code)
	}
	branch := func(shop, name, code string) string {
		place := f.id(t, "INSERT INTO places(name,province) VALUES($1,'Bangkok') RETURNING id::text", rand.Text())
		return f.id(t, "INSERT INTO branches(workspace_id,place_id,name,redeem_code) VALUES($1,$2,$3,$4) RETURNING id::text", shop, place, name, code)
	}
	f.a, f.b = shop("A", "1000"), shop("B", "2000")
	f.a1, f.a2, f.b1 = branch(f.a, "A1", "1111"), branch(f.a, "A2", "1112"), branch(f.b, "B1", "2221")
	f.alice, f.bob = f.user(t, "Alice"), f.user(t, "Bob")
	f.staff, f.buyer, f.other = f.user(t, "Staff"), f.user(t, "Buyer"), f.user(t, "Other")
	f.exec(t, "INSERT INTO memberships(workspace_id,user_id,role) VALUES ($1,$3,'shop_owner'),($2,$4,'shop_owner'),($1,$5,'shop_branch')", f.a, f.b, f.alice.id, f.bob.id, f.staff.id)
	f.exec(t, "INSERT INTO member_branches(workspace_id,user_id,branch_id) VALUES ($1,$2,$3)", f.a, f.staff.id, f.a1)
	return f
}

func (f *shopFlow) id(t *testing.T, sql string, args ...any) string {
	t.Helper()
	var id string
	if err := f.owner.QueryRow(f.ctx, sql, args...).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func (f *shopFlow) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	tag, err := f.owner.Exec(f.ctx, sql, args...)
	if err != nil {
		t.Fatal(err)
	}
	if tag.RowsAffected() == 0 {
		t.Fatal("fixture did not change any rows")
	}
}

func (f *shopFlow) check(t *testing.T, sql string, args ...any) {
	t.Helper()
	var ok bool
	if err := f.owner.QueryRow(f.ctx, sql, args...).Scan(&ok); err != nil || !ok {
		t.Fatalf("invariant failed: %s (%v)", sql, err)
	}
}

func (f *shopFlow) user(t *testing.T, name string) flowUser {
	return f.session(t, f.id(t, "INSERT INTO users(display_name) VALUES ($1) RETURNING id::text", name), false)
}

func (f *shopFlow) session(t *testing.T, id string, line bool) flowUser {
	n := newSession{UserID: id, Web: !line, Remember: true, Profile: true}
	if line {
		n.Line = "test-" + id
	}
	token, _, err := f.s.openSession(f.ctx, n)
	if err != nil {
		t.Fatal(err)
	}
	return flowUser{id: id, token: token, line: line}
}

func shopPath(ws string) string { return "/v1/vendor/shops/" + ws }

func claimPath(cid string) string { return "/v1/campaigns/" + cid + "/claim" }

func walletPath(cid string) string { return "/v1/me/claims/" + cid }

type flowReply struct {
	Wallet                                                    []myClaim
	Error, Status, State, Code, Result, ClaimID, Branch, Pass string
	Shops                                                     []myShop
	Branches                                                  []branchNumbers
	Uses                                                      []struct{ ClaimID string }
	ID, Token                                                 string
	Cookie                                                    string `json:"-"`
}

func (f *shopFlow) call(t *testing.T, who flowUser, method, path, body string, want int) flowReply {
	t.Helper()
	req := httptest.NewRequest(method, "https://shop.example.test"+path, strings.NewReader(body)).WithContext(f.ctx)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "https://shop.example.test")
	req.Header.Set("User-Agent", "shopflow")
	if who.admin {
		req.AddCookie(&http.Cookie{Name: adminCookie, Value: who.token})
	} else if who.line {
		req.Header.Set("Authorization", "Bearer "+who.token)
	} else if who.token != "" {
		req.AddCookie(&http.Cookie{Name: sessCookie, Value: who.token})
	}
	w := httptest.NewRecorder()
	f.handler.ServeHTTP(w, req)
	var got flowReply
	var dest any = &got
	if path == "/v1/me/claims" && w.Code == 200 {
		dest = &got.Wallet
	}
	if err := json.Unmarshal(w.Body.Bytes(), dest); err != nil {
		t.Errorf("%s %s: invalid JSON (%d): %v", method, path, w.Code, err)
	}
	if w.Code != want {
		t.Errorf("%s %s: got %d (%s), want %d", method, path, w.Code, got.Error, want)
	}
	for _, c := range w.Result().Cookies() {
		if c.Name == sessCookie {
			got.Cookie = c.Value
		}
	}
	return got
}

func (f *shopFlow) post(t *testing.T, u flowUser, path, body string, status int) flowReply {
	t.Helper()
	return f.call(t, u, http.MethodPost, path, body, status)
}

func (f *shopFlow) get(t *testing.T, u flowUser, path string, status int) flowReply {
	t.Helper()
	return f.call(t, u, http.MethodGet, path, "", status)
}

func flowWant(t *testing.T, got, want string) {
	t.Helper()
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestShopFlow(t *testing.T) {
	db := newFlowDB(t)
	for _, tc := range []struct {
		name string
		run  func(*shopFlow, *testing.T)
	}{
		{"ShopScope", (*shopFlow).shopScope},
		{"WalletAndRLS", (*shopFlow).walletAndRLS},
		{"StaffChanges", (*shopFlow).staffChanges},
		{"Sessions", (*shopFlow).sessions},
		{"BlockAccount", (*shopFlow).blockAccount},
		{"AdminCorrection", (*shopFlow).adminCorrection},
		{"ClaimRules", (*shopFlow).claimRules},
		{"Concurrent", (*shopFlow).concurrent},
		{"Counter", (*shopFlow).counter},
		{"Timers", (*shopFlow).timers},
		{"Queue", (*shopFlow).queued},
		{"QueueBranches", (*shopFlow).queuedBranches},
		{"QueueSeatsCut", (*shopFlow).queueSeatsCut},
		{"ReleasedCode", (*shopFlow).releasedCode},
		{"VendorBranches", (*shopFlow).vendorBranches},
		{"VendorCoupons", (*shopFlow).vendorCoupons},
		{"LateFull", (*shopFlow).lateFull},
		{"ShopPictures", (*shopFlow).shopPictures},
	} {
		t.Run(tc.name, func(t *testing.T) { tc.run(db.fixture(t), t) })
	}
}
