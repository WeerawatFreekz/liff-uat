package activity

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestCleanRemovesSecrets(t *testing.T) {
	got := Clean(map[string]any{
		"phone": "0812345678", "otp": "123456", "branchCode": "4821", "lineUserId": "U123",
		"note": "ลูกค้าแจ้ง", "deadline": "พรุ่งนี้", "codes": 3, "codeMode": "pool",
		"nested": map[string]any{"password": "x", "ok": true},
	})
	raw, _ := json.Marshal(got)
	for _, leak := range []string{"0812345678", "123456", "4821", "U123", `"x"`} {
		if strings.Contains(string(raw), leak) {
			t.Errorf("%s leaked: %s", leak, raw)
		}
	}
	for _, keep := range []string{"ลูกค้าแจ้ง", `"codes":3`, `"codeMode":"pool"`, `"ok":true`, "พรุ่งนี้"} {
		if !strings.Contains(string(raw), keep) {
			t.Errorf("%s was dropped: %s", keep, raw)
		}
	}
}

func TestArgsDefaultsAndLimits(t *testing.T) {
	a := Entry{ActorType: Customer, Action: "coupon.claim", Reason: strings.Repeat("ก", 200)}.Args()
	if a[9] != OK {
		t.Errorf("result = %v, want ok", a[9])
	}
	if r := a[10].(string); len(r) > 300 || !strings.HasPrefix("ก"+r, "ก") || strings.ToValidUTF8(r, "?") != r {
		t.Errorf("reason not cut on a character: %d bytes", len(r))
	}
	if a[12] != "{}" {
		t.Errorf("detail = %v, want {}", a[12])
	}
}

func TestActionAlwaysValid(t *testing.T) {
	for in, want := range map[string]string{
		"admin.campaign_create": "admin.campaign_create",
		"admin.Home-Boost2":     "admin.home_boost_",
		"login":                 "other.login",
		"":                      "other.unknown",
		"a..b.":                 "a.b",
	} {
		if got := action(in); got != want {
			t.Errorf("action(%q) = %q, want %q", in, got, want)
		}
	}
}
