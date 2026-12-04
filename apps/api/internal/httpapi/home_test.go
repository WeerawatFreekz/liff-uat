package httpapi

import (
	"testing"
	"time"
)

func TestHomeRefValid(t *testing.T) {
	id := "0b6f3c2e-4a1d-4c8e-9f00-123456789abc"
	cases := []struct {
		ref  homeRef
		want bool
	}{
		{homeRef{"banner", id}, true},
		{homeRef{"shelf", id}, true},
		{homeRef{"campaign", id}, false},
		{homeRef{"banner", "not-a-uuid"}, false},
		{homeRef{"banner", "0B6F3C2E-4A1D-4C8E-9F00-123456789ABC"}, false}, // Postgres prints lower case
		{homeRef{"banner", id + "x"}, false},
	}
	for _, c := range cases {
		if got := c.ref.valid(); got != c.want {
			t.Errorf("%+v.valid() = %v, want %v", c.ref, got, c.want)
		}
	}
}

func TestHomeItemCheck(t *testing.T) {
	str := func(s string) *string { return &s }
	now := time.Now()
	later := now.Add(time.Hour)
	cases := []struct {
		name   string
		in     homeItemInput
		create bool
		bad    bool
	}{
		{"create needs a title", homeItemInput{}, true, true},
		{"blank title", homeItemInput{Title: str("   ")}, false, true},
		{"update without title is fine", homeItemInput{}, false, false},
		{"long title", homeItemInput{Title: str(string(make([]rune, 121)))}, true, true},
		{"ends before starts", homeItemInput{Title: str("x"), StartsAt: &later, EndsAt: &now}, true, true},
		{"ok", homeItemInput{Title: str(" x "), StartsAt: &now, EndsAt: &later}, true, false},
	}
	for _, c := range cases {
		in := c.in
		if msg := in.check(c.create); (msg != "") != c.bad {
			t.Errorf("%s: check() = %q", c.name, msg)
		}
	}
	in := homeItemInput{Title: str("  trimmed  ")}
	in.check(true)
	if *in.Title != "trimmed" {
		t.Errorf("title not trimmed: %q", *in.Title)
	}
}
