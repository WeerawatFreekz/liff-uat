package httpapi

import "testing"

func TestCleanDomain(t *testing.T) {
	for in, want := range map[string]string{
		"Shop.Example.com":   "shop.example.com",
		" shop.example.com.": "shop.example.com",
		"localhost":          "",
		"1.2.3.4":            "",
		"https://shop.com":   "",
		"shop.com/path":      "",
		"-bad.com":           "",
		"a..com":             "",
		"ร้าน.com":           "",
	} {
		if got := cleanDomain(in); got != want {
			t.Errorf("cleanDomain(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCheckUseURL(t *testing.T) {
	domains := []string{"shop.com"}
	ok := []string{
		"https://shop.com",
		"https://www.shop.com/cart?promo={code}",
		"https://app.shop.com/coupon/{code}",
	}
	for _, u := range ok {
		if msg := checkUseURL(u, domains); msg != "" {
			t.Errorf("%s refused: %s", u, msg)
		}
	}
	bad := []string{
		"",
		"http://shop.com",
		"myapp://coupon",
		"intent://x#Intent;end",
		"javascript:alert(1)",
		"https://evilshop.com",
		"https://shop.com.evil.com",
		"https://user@shop.com",
		"https://shop.com:8443/",
		"https://shop.com/a b",
	}
	for _, u := range bad {
		if checkUseURL(u, domains) == "" {
			t.Errorf("%s accepted", u)
		}
	}
}

func TestUseLink(t *testing.T) {
	d := []string{"shop.com"}
	if got := useLink("link", "https://shop.com/c?p={code}", "A B&1", d); got != "https://shop.com/c?p=A+B%261" {
		t.Errorf("code not escaped: %s", got)
	}
	if got := useLink("app", "https://shop.com/x", "C", nil); got != "" {
		t.Errorf("removed domain still linked: %s", got)
	}
	if got := useLink("qr", "", "C", d); got != "" {
		t.Errorf("qr has a link: %s", got)
	}
}
