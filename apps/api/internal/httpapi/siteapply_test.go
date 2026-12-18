package httpapi

import (
	"regexp"
	"testing"
)

func TestSiteApplicationClean(t *testing.T) {
	const id = "0b8f5d2e-6a51-4c1e-9d7a-3f1f0d9c1a11"
	shop := func() siteApplication {
		return siteApplication{SendID: id, Role: "shop", Kind: "agency", Name: " ครัว  บ้านส้ม ", Category: "food", Size: "1", Province: "เชียงใหม่",
			PlaceOther: "กาดหลวง", ContactName: "ส้ม ใจดี", Phone: "081-234-4417", LineID: "@Som", Src: "line", Consent: true}
	}
	creator := func() siteApplication {
		a := shop()
		a.Role, a.Kind, a.Size, a.Channel, a.ProfileURL = "partner", "creator", "<10k", "tiktok", "https://www.tiktok.com/@som"
		return a
	}
	a := shop()
	if f, msg := a.clean(); msg != "" {
		t.Fatal(f, msg)
	}
	if a.Name != "ครัว บ้านส้ม" || a.Kind != "" || a.LineID != "@som" || a.Phone != "+66812344417" || a.PlaceOther != "กาดหลวง" {
		t.Errorf("not tidied: %+v", a)
	}
	a = shop()
	a.Province, a.PlaceOther, a.Station, a.PlaceID = bangkok, "x", "N5", id
	if f, msg := a.clean(); msg != "" || a.District != "พญาไท" || a.PlaceID != "" || a.PlaceOther != "" {
		t.Errorf("by a station: %s %s %+v", f, msg, a)
	}
	a = shop()
	a.Province, a.PlaceOther, a.District, a.Tambon = "กาญจนบุรี", "", "ท่ามะกา", "ท่าเรือ"
	if f, msg := a.clean(); msg != "" || a.Tambon != "ท่าเรือ" {
		t.Errorf("by a district: %s %s %+v", f, msg, a)
	}
	a = creator()
	if f, msg := a.clean(); msg != "" || a.Category != "" || a.PlaceOther != "" {
		t.Errorf("creator: %s %s %+v", f, msg, a)
	}
	a = shop()
	a.Src = "<script>"
	if _, msg := a.clean(); msg != "" || a.Src != "" {
		t.Error("an odd src is dropped, not refused")
	}
	for field, change := range map[string]func(*siteApplication){
		"role":        func(a *siteApplication) { a.Role = "admin" },
		"name":        func(a *siteApplication) { a.Name = "<b>x" },
		"category":    func(a *siteApplication) { a.Category = "" },
		"size":        func(a *siteApplication) { a.Size = "11-50" },
		"province":    func(a *siteApplication) { a.Province = "โตเกียว" },
		"place":       func(a *siteApplication) { a.PlaceID = "1" },
		"contactName": func(a *siteApplication) { a.ContactName = "" },
		"phone":       func(a *siteApplication) { a.Phone = "02 123" },
		"email":       func(a *siteApplication) { a.Email = "Som <som@example.test>" },
		"lineId":      func(a *siteApplication) { a.LineID = "ส้ม" },
		"consent":     func(a *siteApplication) { a.Consent = false },
		"":            func(a *siteApplication) { a.SendID = "x" },
	} {
		a := shop()
		change(&a)
		if f, msg := a.clean(); msg == "" || f != field {
			t.Errorf("%q: got %q %q", field, f, msg)
		}
	}
	for what, change := range map[string]func(*siteApplication){
		"nowhere":             func(a *siteApplication) { a.PlaceOther = "" },
		"station elsewhere":   func(a *siteApplication) { a.Station = "N5" },
		"district elsewhere":  func(a *siteApplication) { a.District = "ท่ามะกา" },
		"tambon, no district": func(a *siteApplication) { a.Tambon = "ท่าเรือ" },
	} {
		a := shop()
		change(&a)
		if f, _ := a.clean(); f != "place" {
			t.Errorf("%s: taken", what)
		}
	}
	for _, u := range []string{"", "http://tiktok.com/@a", "javascript:alert(1)", "https://user@tiktok.com/", "https://localhost/"} {
		a := creator()
		a.ProfileURL = u
		if f, _ := a.clean(); f != "profileUrl" {
			t.Errorf("profile %q taken", u)
		}
	}
}

func TestApplyRef(t *testing.T) {
	re := regexp.MustCompile(`^AP-[2-9A-HJKMNP-Z]{6}$`)
	seen := map[string]bool{}
	for range 200 {
		r := applyRef()
		if !re.MatchString(r) || seen[r] {
			t.Fatal(r)
		}
		seen[r] = true
	}
}
