package httpapi

import (
	"net/http/httptest"
	"testing"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/perm"
)

func TestSameOrigin(t *testing.T) {
	for _, c := range []struct {
		name, origin, referer string
		want                  bool
	}{
		{"our page", "https://admin.example.com", "", true},
		{"old browser, Referer only", "", "https://admin.example.com/shops?x=1", true},
		{"neither", "", "", false},
		{"another site", "https://evil.example", "", false},
		{"a sister site", "https://app.example.com", "", false},
		{"Origin wins over Referer", "https://evil.example", "https://admin.example.com/", false},
		{"another site's Referer", "", "https://evil.example/admin.example.com", false},
		{"opaque origin", "null", "https://admin.example.com/", false},
		{"our name as a user part", "https://admin.example.com@evil.example", "", false},
	} {
		r := httptest.NewRequest("POST", "https://admin.example.com/v1/admin/x", nil)
		if c.origin != "" {
			r.Header.Set("Origin", c.origin)
		}
		if c.referer != "" {
			r.Header.Set("Referer", c.referer)
		}
		if got := sameOrigin(r); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

func TestMaskEmail(t *testing.T) {
	for in, want := range map[string]string{
		"somchai@gmial.com": "s***@gmial.com", "ก@x.co": "ก***@x.co",
		"my-password-typed-here": "***", "@x.co": "***", "": "***",
	} {
		if got := maskEmail(in); got != want {
			t.Errorf("maskEmail(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestPictureForms(t *testing.T) {
	if got := permNames([]perm.Perm{perm.HomeEdit, perm.ContentEdit}); got != "home.edit | content.edit" {
		t.Errorf("permNames: %q", got)
	}
}
