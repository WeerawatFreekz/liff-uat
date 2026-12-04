package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestTurnstileVerify(t *testing.T) {
	var gotIP string
	cf := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		gotIP = r.PostForm.Get("remoteip")
		if r.PostForm.Get("secret") != "s3cret" {
			_, _ = w.Write([]byte(`{"success":false,"error-codes":["invalid-input-secret"]}`))
			return
		}
		switch r.PostForm.Get("response") {
		case "good":
			_, _ = w.Write([]byte(`{"success":true,"hostname":"liff.example","action":"liff"}`))
		case "other-site":
			_, _ = w.Write([]byte(`{"success":true,"hostname":"evil.example","action":"liff"}`))
		case "spent":
			_, _ = w.Write([]byte(`{"success":false,"error-codes":["timeout-or-duplicate"]}`))
		case "cf-down":
			_, _ = w.Write([]byte(`{"success":false,"error-codes":["internal-error"]}`))
		default:
			_, _ = w.Write([]byte(`{"success":false,"error-codes":["invalid-input-response"]}`))
		}
	}))
	defer cf.Close()
	ts := &Turnstile{SiteKey: "k", Secret: "s3cret", Hostname: "liff.example", Client: cf.Client(), URL: cf.URL}
	ctx := context.Background()

	if ok, _, err := ts.Verify(ctx, "good", "203.0.113.9"); !ok || err != nil {
		t.Fatalf("good token: ok=%v err=%v", ok, err)
	}
	if gotIP != "203.0.113.9" {
		t.Errorf("remoteip = %q", gotIP)
	}
	for _, tok := range []string{"other-site", "spent", "forged", ""} {
		if ok, _, err := ts.Verify(ctx, tok, ""); ok || err != nil {
			t.Errorf("%q: ok=%v err=%v, want rejected without error", tok, ok, err)
		}
	}
	if _, _, err := ts.Verify(ctx, "cf-down", ""); err == nil {
		t.Error("internal-error should be an error (Cloudflare unavailable), not a rejection")
	}
	bad := &Turnstile{Secret: "wrong", Client: cf.Client(), URL: cf.URL}
	if _, _, err := bad.Verify(ctx, "good", ""); err == nil {
		t.Error("a wrong secret is a configuration error")
	}
	// Test keys (no hostname configured): the hostname/action check is skipped.
	noHost := &Turnstile{Secret: "s3cret", Client: cf.Client(), URL: cf.URL}
	if ok, _, _ := noHost.Verify(ctx, "other-site", ""); !ok {
		t.Error("without TURNSTILE_HOSTNAME any hostname is accepted")
	}
	if (&Turnstile{}).Enabled() || (*Turnstile)(nil).Enabled() {
		t.Error("no secret = off")
	}
}
