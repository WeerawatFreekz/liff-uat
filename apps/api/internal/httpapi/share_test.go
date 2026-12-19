package httpapi

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

func TestCouponHead(t *testing.T) {
	c := campaignRow{ID: "6f1c2d3e-0000-4000-8000-000000000001", Title: `ลด "50%" <b>`, ShopName: "ร้านตัวอย่าง",
		OpensAt: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), ClosesAt: time.Date(2026, 12, 31, 18, 0, 0, 0, time.UTC)}
	head := func(phase string) string {
		v := seoView{SiteURL: "https://app.example.com", seoSettings: seoSettings{Title: "แอป", Description: "d", Indexed: true}}
		v.asCoupon(c, phase)
		var b bytes.Buffer
		if err := seoHead.Execute(&b, v); err != nil {
			t.Fatal(err)
		}
		return b.String()
	}
	open := head("open")
	for _, want := range []string{
		"ร้านตัวอย่าง · รับได้ถึง 1 ม.ค. 2570 กดรับฟรีใน SLUXPOP", // already the 1st in Thailand
		`og:url" content="https://app.example.com/?c=` + c.ID + `"`,
		`og:image" content="https://app.example.com/v1/share/` + c.ID + `?v=`,
		`<link rel="canonical" href="https://app.example.com/">`, "noindex",
	} {
		if !strings.Contains(open, want) {
			t.Errorf("open: no %s in\n%s", want, open)
		}
	}
	if strings.Contains(open, "<b>") {
		t.Error("the title is not escaped")
	}
	// No offer that is over.
	for _, phase := range []string{"closed", "full"} {
		if got := head(phase); strings.Contains(got, "50%") || strings.Contains(got, "/v1/share/") || !strings.Contains(got, "/og.png") {
			t.Errorf("%s:\n%s", phase, got)
		}
	}
	if !strings.Contains(head("upcoming"), "เปิดให้รับ 1 ธ.ค. 2569") {
		t.Error("upcoming: no opening day")
	}
	if shareVersion("a") == shareVersion("b") {
		t.Error("a new picture needs a new address")
	}
}

func TestCouponIDRe(t *testing.T) {
	for _, bad := range []string{"", "x", "6f1c2d3e-0000-4000-8000-00000000000", "6f1c2d3e-0000-4000-8000-000000000001'--"} {
		if couponIDRe.MatchString(bad) {
			t.Errorf("taken: %q", bad)
		}
	}
}
