package httpapi

import (
	"strings"
	"testing"
)

func TestWhereUsed(t *testing.T) {
	list := func(usable ...string) []codeBranch {
		out := []codeBranch{{id: "1", name: "บางกะปิ", code: "BKP1"}, {id: "2", name: "บางแค", code: "BKA1"}}
		for i := range out {
			for _, u := range usable {
				out[i].usable = out[i].usable || out[i].id == u
			}
		}
		return out
	}
	for _, c := range []struct {
		what, code, shop string
		branches         []codeBranch
		branch, problem  string
	}{
		{"its branch", "BKP1", "SHOP", list("1"), "1", ""},
		{"another branch", "BKA1", "SHOP", list("1"), "", "wrong_branch"},
		{"shop code does not go around the branch", "SHOP", "SHOP", list("1"), "", "wrong_branch"},
		{"either of two", "BKA1", "SHOP", list("1", "2"), "2", ""},
		{"no branches on the coupon: shop code", "SHOP", "SHOP", list(), "", ""},
		{"no branches on the coupon: a branch code says where", "BKA1", "SHOP", list(), "2", ""},
		{"wrong", "nope", "SHOP", list("1"), "", "wrong_code"},
		{"letter case counts", "bkp1", "SHOP", list("1"), "", "wrong_code"},
		{"empty is never the code of a shop without one", "", "", list(), "", "wrong_code"},
		{"nothing set up: used on a tap", "", "", nil, "", ""},
	} {
		if b, p, _ := whereUsed(c.code, c.shop, c.branches); b != c.branch || p != c.problem {
			t.Errorf("%s: branch %q problem %q", c.what, b, p)
		}
	}
}

func TestBranchSeats(t *testing.T) {
	n := func(i int) *int { return &i }
	a, b := "00000000-0000-0000-0000-00000000000a", "00000000-0000-0000-0000-00000000000b"
	if total, per, msg := branchSeats([]branchChoice{{a, n(100)}, {b, n(50)}}); total != 150 || !per || msg != "" {
		t.Error(total, per, msg)
	}
	if total, per, msg := branchSeats([]branchChoice{{a, nil}, {b, nil}}); total != 0 || per || msg != "" {
		t.Error(total, per, msg)
	}
	for what, l := range map[string][]branchChoice{
		"half": {{a, n(1)}, {b, nil}}, "twice": {{a, n(1)}, {a, n(1)}}, "zero": {{a, n(0)}}, "id": {{"x", nil}},
	} {
		if _, _, msg := branchSeats(l); msg == "" {
			t.Error("took", what)
		}
	}
}

func TestCleanPlace(t *testing.T) {
	p := placeRow{Name: " เดอะมอลล์  บางกะปิ ", Province: "กรุงเทพมหานคร", Tags: []string{"บางกะปิ", " รามคำแหง", "บางกะปิ", "กรุงเทพมหานคร", ""}}
	if msg := cleanPlace(&p); msg != "" || p.Name != "เดอะมอลล์ บางกะปิ" || len(p.Tags) != 2 {
		t.Error(msg, p)
	}
	x := 13.7
	if cleanPlace(&placeRow{Name: "x", Province: "ตาก", Lat: &x}) == "" {
		t.Error("took half a position")
	}
	for r, ok := range map[int]bool{0: true, 50: true, 5000: true, 49: false, 5001: false, -1: false} {
		if msg := cleanPlace(&placeRow{Name: "x", Province: "ตาก", Radius: r}); (msg == "") != ok {
			t.Errorf("radius %d: %q", r, msg)
		}
	}
}

func TestCodeMethod(t *testing.T) {
	for _, c := range []struct{ branch, code, shop, want string }{
		{"b1", "BKP1", "SHOP", "branch_code"},
		{"b1", "BKP1", "", "branch_code"},
		{"", "SHOP", "SHOP", "shop_code"},
		{"", "", "", "tap"},     // the shop set no code
		{"", "", "SHOP", "tap"}, // not reached: whereUsed refuses it
	} {
		if got := codeMethod(c.branch, c.code, c.shop); got != c.want {
			t.Errorf("codeMethod(%q, %q, %q) = %q, want %q", c.branch, c.code, c.shop, got, c.want)
		}
	}
	if got := eventNote("  " + strings.Repeat("ก", maxEventNote+5) + " "); len([]rune(got)) != maxEventNote {
		t.Errorf("eventNote kept %d letters", len([]rune(got)))
	}
}
