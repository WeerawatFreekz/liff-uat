package httpapi

import "testing"

func TestLinkProblem(t *testing.T) {
	for name, ok := range map[string]bool{
		"padaeng": true, "pa-daeng-2": true, "7eleven": true, "abcd": true, "abcdefghijklmnopqrstuvwxyz1234": true,
		"": false, "pa": false, "abcdefghijklmnopqrstuvwxyz12345": false, "-padaeng": false, "padaeng-": false, "pa--daeng": false,
		"ป้าแดง": false, "Padaeng": false, "pa daeng": false, "pa_daeng": false, "pa%daeng": false, "padaeng\n": false,
	} {
		if got := linkProblem(name, minShopLink) == ""; got != ok {
			t.Errorf("linkProblem(%q): ok = %v", name, got)
		}
	}
}

func TestLinkSlug(t *testing.T) {
	for in, want := range map[string]string{
		"The Mall Bangkapi": "the-mall-bangkapi", "Swensen's": "swensens", "Café Amazon": "cafe-amazon",
		"เดอะมอลล์": "", " Central  World! ": "central-world", "A very long name of a shopping centre": "a-very-long-name-of-a-shopping",
	} {
		if got := linkSlug(in); got != want {
			t.Errorf("linkSlug(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestPinAt(t *testing.T) {
	ari := stationByID("N5")
	a := shopApplication{shopDetails: shopDetails{Stations: []string{"N5", "CEN"}}}
	a.pinAt(ari.Lat, ari.Lng)
	if len(a.Stations) != 1 || a.Stations[0] != "N5" || *a.Lat != ari.Lat {
		t.Errorf("pinned: %+v", a)
	}
}

func TestShopDetailsClean(t *testing.T) {
	lat, lng := 13.8, 100.6
	street := func() shopDetails {
		return shopDetails{ShopName: " ก๋วยเตี๋ยว  ป้าแดง ", Category: "food", Hours: "ทุกวัน 08:00–20:00", ContactName: "แดง",
			LineOA: "PaDaeng", AreaID: "x", Lat: &lat, Lng: &lng, PlaceID: "old", Floor: "G", Province: bangkok, District: "ลาดพร้าว"}
	}
	d := street()
	if msg := d.clean(false); msg != "" {
		t.Fatal(msg)
	}
	if d.ShopName != "ก๋วยเตี๋ยว ป้าแดง" || d.LineOA != "@padaeng" || d.PlaceID != "" || d.Floor != "" {
		t.Errorf("not tidied: %+v", d)
	}
	mall := street()
	mall.InPlace = true
	if msg := mall.clean(false); msg != "" || mall.Lat != nil || mall.AreaID != "" || mall.PlaceID != "old" {
		t.Errorf("in a mall: %q %+v", msg, mall)
	}
	for what, change := range map[string]func(*shopDetails){
		"no name":         func(d *shopDetails) { d.ShopName = " " },
		"markup":          func(d *shopDetails) { d.ShopName = "<b>ร้าน" },
		"category":        func(d *shopDetails) { d.Category = "bank" },
		"half a pin":      func(d *shopDetails) { d.Lng = nil },
		"pin abroad":      func(d *shopDetails) { d.Lat, d.Lng = &lng, &lat },
		"no province":     func(d *shopDetails) { d.Province, d.District = "", "" },
		"no district":     func(d *shopDetails) { d.District = "" },
		"district":        func(d *shopDetails) { d.District = "ท่ามะกา" },
		"tambon":          func(d *shopDetails) { d.Tambon = "ท่าเรือ" },
		"no such station": func(d *shopDetails) { d.Stations = []string{"X9"} },
		"far station":     func(d *shopDetails) { d.Stations = []string{"CEN"} },
		"station, no pin": func(d *shopDetails) {
			d.Lat, d.Lng, d.Province, d.District, d.Stations = nil, nil, "ชลบุรี", "ศรีราชา", []string{"N5"}
		},
		"line oa":          func(d *shopDetails) { d.LineOA = "https://lin.ee/x" },
		"contact":          func(d *shopDetails) { d.ContactName = "123" },
		"no place":         func(d *shopDetails) { d.InPlace, d.PlaceID = true, "" },
		"photo, no upload": func(d *shopDetails) { d.PhotoURL = "https://elsewhere.example/a.jpg" },
	} {
		d := street()
		change(&d)
		if d.clean(false) == "" {
			t.Errorf("%s: taken", what)
		}
	}
	ari := stationByID("N5")
	d = street()
	d.Lat, d.Lng, d.District, d.Stations, d.NearPlace = &ari.Lat, &ari.Lng, "พญาไท", []string{"N5", "N5"}, true
	if msg := d.clean(false); msg != "" || len(d.Stations) != 1 || d.AreaID != "" || d.PlaceID != "" || d.NearPlace {
		t.Errorf("by a station: %q %+v", msg, d)
	}
	d = street()
	d.Lat, d.Lng, d.District, d.Stations = nil, nil, "พญาไท", []string{"N5"}
	if msg := d.clean(false); msg != "" || len(d.Stations) != 1 {
		t.Errorf("no pin: %q %+v", msg, d)
	}
	d = street()
	d.NearPlace = true
	if msg := d.clean(false); msg != "" || d.PlaceID != "old" || d.AreaID != "" {
		t.Errorf("near a mall: %q %+v", msg, d)
	}
	d = street()
	if d.clean(true) == "" {
		t.Error("no picture where pictures can be uploaded: taken")
	}
}
