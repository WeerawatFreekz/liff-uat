package httpapi

import (
	"strings"
	"testing"
)

func TestGeoData(t *testing.T) {
	if len(geo.Stations) != 182 || len(geo.Districts) != 77 {
		t.Fatalf("%d stations, %d provinces", len(geo.Stations), len(geo.Districts))
	}
	seen := map[string]bool{}
	for _, s := range geo.Stations {
		if seen[s.ID] || districtOf(s.Province, s.District) == nil || !inThailand(s.Lat, s.Lng) || strings.HasPrefix(s.Title, " ") {
			t.Errorf("station %+v", s)
		}
		seen[s.ID] = true
	}
	for _, r := range regions {
		for _, p := range r.Provinces {
			if len(geo.Districts[p]) == 0 || p != bangkok && townOf(p) == "" {
				t.Errorf("%s: no districts, or no town", p)
			}
		}
	}
}

func TestWhereLabel(t *testing.T) {
	for want, w := range map[string]whereabouts{
		"BTS อารีย์":             {Province: bangkok, District: "พญาไท", Stations: []string{"N5"}},
		"BTS สยาม และ BTS ชิดลม": {Province: bangkok, District: "ปทุมวัน", Stations: []string{"CEN", "E1"}, Spot: "x"},
		"เขตลาดพร้าว":            {Province: bangkok, District: "ลาดพร้าว"},
		"เลียบด่วนรามอินทรา, เขตลาดพร้าว":      {Province: bangkok, District: "ลาดพร้าว", Spot: "เลียบด่วนรามอินทรา"},
		"ใกล้เซ็นทรัล อีสต์วิลล์, เขตลาดพร้าว": {Province: bangkok, District: "ลาดพร้าว", Near: "เซ็นทรัล อีสต์วิลล์"},
		"ในเมืองกาญจนบุรี":                     {Province: "กาญจนบุรี", District: "เมืองกาญจนบุรี"},
		"ในเมืองพระนครศรีอยุธยา":               {Province: "พระนครศรีอยุธยา", District: "พระนครศรีอยุธยา"},
		"ท่าเรือ, ท่ามะกา":                     {Province: "กาญจนบุรี", District: "ท่ามะกา", Tambon: "ท่าเรือ"},
		"ท่ามะกา": {Province: "กาญจนบุรี", District: "ท่ามะกา"},
		"":        {Province: "กาญจนบุรี"},
	} {
		if got := w.label(); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

func TestStationsNear(t *testing.T) {
	ari := stationByID("N5")
	got := stationsNear(ari.Lat+0.002, ari.Lng, nearStation) // some 220 m north
	if len(got) == 0 || got[0].ID != "N5" || got[0].Metres < 200 || got[0].Metres > 250 {
		t.Errorf("%+v", got)
	}
	if got := stationsNear(13.92, 99.78, nearStation); len(got) != 0 {
		t.Errorf("ท่ามะกา: %+v", got)
	}
}
