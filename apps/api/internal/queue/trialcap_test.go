package queue

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

// TestTrialCap needs a real Postgres (owner role, migrated) and Redis:
// QUEUE_TEST_DB and QUEUE_TEST_REDIS (host:port), QUEUE_TEST_REDIS_PASSWORD.
// It makes its own shop, campaigns and customers and deletes them after.
func TestTrialCap(t *testing.T) {
	dsn, addr := os.Getenv("QUEUE_TEST_DB"), os.Getenv("QUEUE_TEST_REDIS")
	if dsn == "" || addr == "" {
		t.Skip("QUEUE_TEST_DB / QUEUE_TEST_REDIS not set")
	}
	ctx := context.Background()
	db, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	q := &Queue{R: redis.NewClient(&redis.Options{Addr: addr, Password: os.Getenv("QUEUE_TEST_REDIS_PASSWORD")})}

	var ws string
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(db.QueryRow(ctx, `INSERT INTO workspaces (slug, name, claim_cap) VALUES ('trialcap-test', 'trial cap test', 3) RETURNING id::text`).Scan(&ws))
	var users []string
	defer func() {
		db.Exec(ctx, `DELETE FROM claims WHERE workspace_id = $1`, ws)
		db.Exec(ctx, `DELETE FROM campaigns WHERE workspace_id = $1`, ws)
		db.Exec(ctx, `DELETE FROM workspaces WHERE id = $1`, ws)
		db.Exec(ctx, `DELETE FROM users WHERE id = ANY($1::uuid[])`, users)
	}()
	campaign := func() string {
		var id string
		must(db.QueryRow(ctx, `INSERT INTO campaigns (workspace_id, title, capacity, opens_at, closes_at, status, claim_mode)
			VALUES ($1, 'trial cap test', 100, now() - interval '1 hour', now() + interval '1 hour', 'open', 'instant') RETURNING id::text`, ws).Scan(&id))
		return id
	}
	for i := 0; i < 12; i++ {
		var u string
		must(db.QueryRow(ctx, `INSERT INTO users (display_name) VALUES ($1) RETURNING id::text`, fmt.Sprint("trialcap ", i)).Scan(&u))
		users = append(users, u)
	}
	a, b := campaign(), campaign()

	// 10 presses at the same moment over two campaigns of one shop: exactly 3 win.
	var mu sync.Mutex
	got := map[string]int{}
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			cid := a
			if i%2 == 1 {
				cid = b
			}
			st, err := q.ClaimNow(ctx, db, cid, users[i], "link", "")
			if err != nil {
				t.Error(err)
				return
			}
			mu.Lock()
			got[st.Status]++
			mu.Unlock()
		}(i)
	}
	wg.Wait()
	if got[StatusGranted] != 3 || got[StatusFull] != 7 {
		t.Fatalf("want 3 granted and 7 full, got %v", got)
	}
	var taken int
	must(db.QueryRow(ctx, `SELECT claims_taken FROM workspaces WHERE id = $1`, ws).Scan(&taken))
	if taken != 3 {
		t.Fatalf("claims_taken = %d, want 3", taken)
	}

	// Lift the cap: the next press wins.
	must(execErr(db.Exec(ctx, `UPDATE workspaces SET claim_cap = NULL WHERE id = $1`, ws)))
	if st, err := q.ClaimNow(ctx, db, a, users[10], "link", ""); err != nil || st.Status != StatusGranted {
		t.Fatalf("after lifting the cap: %v %v", st.Status, err)
	}
	must(db.QueryRow(ctx, `SELECT claims_taken FROM workspaces WHERE id = $1`, ws).Scan(&taken))
	if taken != 4 {
		t.Fatalf("claims_taken = %d, want 4", taken)
	}

	// Past the last free day nobody gets one, cap or no cap.
	must(execErr(db.Exec(ctx, `UPDATE workspaces SET trial_ends_at = now() WHERE id = $1`, ws)))
	if st, err := q.ClaimNow(ctx, db, a, users[11], "link", ""); err != nil || st.Status != StatusFull {
		t.Fatalf("after the free days: %v %v", st.Status, err)
	}
	must(execErr(db.Exec(ctx, `UPDATE workspaces SET trial_ends_at = now() + interval '1 hour' WHERE id = $1`, ws)))

	// The queue: cap the shop at 2 more, 5 people queue, the worker gives 2.
	must(execErr(db.Exec(ctx, `UPDATE workspaces SET claim_cap = claims_taken + 2 WHERE id = $1`, ws)))
	var c string
	must(db.QueryRow(ctx, `INSERT INTO campaigns (workspace_id, title, capacity, opens_at, closes_at, status, claim_mode)
		VALUES ($1, 'trial cap test', 100, now() - interval '1 hour', now() + interval '1 hour', 'open', 'queue') RETURNING id::text`, ws).Scan(&c))
	for i := 0; i < 5; i++ {
		if _, _, err := q.Enqueue(ctx, c, users[i], "link", "", 100, func() (Seed, error) { return Seed{}, nil }); err != nil {
			t.Fatal(err)
		}
	}
	p := &Processor{Q: q, DB: db, Log: slog.Default(), Owner: "trialcap-test"}
	if _, err := p.processCampaign(ctx, c); err != nil {
		t.Fatal(err)
	}
	statuses, err := q.R.HGetAll(ctx, keys{c}.status()).Result()
	must(err)
	n := map[string]int{}
	for _, st := range statuses {
		n[st]++
	}
	if n[StatusGranted] != 2 || n[StatusFull] != 3 {
		t.Fatalf("queue: want 2 granted and 3 full, got %v", n)
	}
	must(db.QueryRow(ctx, `SELECT claims_taken FROM workspaces WHERE id = $1`, ws).Scan(&taken))
	if taken != 6 {
		t.Fatalf("claims_taken = %d, want 6", taken)
	}
	for _, c := range []string{a, b, c} {
		q.R.Del(ctx, keys{c}.all()...)
		q.R.SRem(ctx, activeSet, c)
	}
}

func execErr[T any](_ T, err error) error { return err }
