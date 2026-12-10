package httpapi

import (
	"testing"
	"time"
)

func TestSessionLife(t *testing.T) {
	r := defaultLoginRules
	if max, idle := sessionLife(r, false, false); max != 60*24*time.Hour || idle != 0 {
		t.Errorf("LINE: %v %v", max, idle)
	}
	if max, idle := sessionLife(r, true, true); max != 30*24*time.Hour || idle != 7*24*time.Hour {
		t.Errorf("web remembered: %v %v", max, idle)
	}
	if _, idle := sessionLife(r, true, false); idle != 30*time.Minute {
		t.Errorf("web not remembered: %v", idle)
	}
	now := time.Unix(1_000_000, 0)
	if got := sessionTTL(now, now.Add(time.Hour), 7*24*time.Hour); got != time.Hour {
		t.Errorf("near the end the end wins: %v", got)
	}
	if got := sessionTTL(now, now.Add(30*24*time.Hour), 30*time.Minute); got != 30*time.Minute {
		t.Errorf("idle wins: %v", got)
	}
	if got := sessionTTL(now, now.Add(60*24*time.Hour), 0); got != 60*24*time.Hour {
		t.Errorf("no idle: %v", got)
	}
}

func TestAgeAndBirth(t *testing.T) {
	now := time.Date(2026, 12, 10, 9, 0, 0, 0, ict)
	day := func(s string) time.Time { d, _ := time.ParseInLocation("2006-01-02", s, ict); return d }
	for in, want := range map[string]int{"2016-12-10": 10, "2016-12-11": 9, "2000-02-29": 26, "2026-12-10": 0} {
		if got := age(day(in), now); got != want {
			t.Errorf("age(%s) = %d, want %d", in, got, want)
		}
	}
	for in, ok := range map[string]bool{
		"1990-05-01": true, "2026-12-10": true, "2026-12-11": false, "1900-01-01": false,
		"2023-02-29": false, "01/05/1990": false, "": false,
	} {
		if _, got := parseBirth(in, now); got != ok {
			t.Errorf("parseBirth(%q) = %v, want %v", in, got, ok)
		}
	}
}

func TestCleanName(t *testing.T) {
	cases := []struct {
		in       string
		required bool
		want     string
		ok       bool
	}{
		{"  สมชาย  ", true, "สมชาย", true},
		{"Mary  Ann", true, "Mary Ann", true},
		{"王小明", true, "王小明", true},
		{"O'Brien-Smith", true, "O'Brien-Smith", true},
		{"", true, "", false},
		{"", false, "", true},
		{"12345", true, "", false},
		{"<script>", true, "", false},
		{"a\tb", true, "a b", true},
		{"ก\x00", true, "", false},
		{string(make([]rune, 61)), true, "", false},
	}
	for _, c := range cases {
		got, ok := cleanName(c.in, 60, c.required)
		if got != c.want || ok != c.ok {
			t.Errorf("cleanName(%q) = %q %v, want %q %v", c.in, got, ok, c.want, c.ok)
		}
	}
}

func TestTermsAccepted(t *testing.T) {
	at := time.Now()
	if !termsAccepted(&at, "") || !termsAccepted(&at, termsVersion) {
		t.Error("consent from before versions, or this version, counts")
	}
	if termsAccepted(nil, termsVersion) || termsAccepted(&at, "0") {
		t.Error("no consent, or another version, does not")
	}
}

func TestValidLoginSettings(t *testing.T) {
	ok := loginSettings{WebIdleMinutes: 10080, WebMaxDays: 30, WebShortMinutes: 30, LineMaxDays: 60, MinAge: 10,
		TermsURL: " https://sluxpop.com/terms ", PrivacyURL: ""}
	if msg := validLoginSettings(&ok); msg != "" || ok.TermsURL != "https://sluxpop.com/terms" {
		t.Fatalf("valid settings refused: %q", msg)
	}
	for name, change := range map[string]func(*loginSettings){
		"idle longer than max": func(l *loginSettings) { l.WebIdleMinutes, l.WebMaxDays = 43200, 7 },
		"short too long":       func(l *loginSettings) { l.WebShortMinutes = 2000 },
		"line zero":            func(l *loginSettings) { l.LineMaxDays = 0 },
		"age":                  func(l *loginSettings) { l.MinAge = 30 },
		"http link":            func(l *loginSettings) { l.PrivacyURL = "http://sluxpop.com/privacy" },
		"script link":          func(l *loginSettings) { l.TermsURL = "javascript:alert(1)" },
	} {
		l := ok
		change(&l)
		if validLoginSettings(&l) == "" {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestTurnstileHost(t *testing.T) {
	list := "liff-uat.sluxpop.com, app-uat.sluxpop.com"
	if !turnstileHost(list, "app-uat.sluxpop.com") || !turnstileHost(list, "LIFF-UAT.sluxpop.com") {
		t.Error("listed hosts are allowed")
	}
	if turnstileHost(list, "evil.com") || turnstileHost(list, "") {
		t.Error("other hosts are not")
	}
}

func TestLoginIDPattern(t *testing.T) {
	for in, ok := range map[string]bool{
		"Zx8_-abcdefghijk0": true, "short": false, "has space in it here": false, "": false,
	} {
		if loginIDPattern.MatchString(in) != ok {
			t.Errorf("%q", in)
		}
	}
}
