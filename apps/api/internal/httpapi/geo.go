package httpapi

// Where a shop is, in words its customers use. In Bangkok and around it: the
// station it is near. Elsewhere, or near no station: a mall or a road people
// know, and the district. The names are a fixed list (geo/th.json, sources and
// licences in geo/README.md).

import (
	_ "embed"
	"encoding/json"
	"math"
	"slices"
	"strings"
)

const (
	bangkok = "กรุงเทพมหานคร"

	nearStation     = 1000 // metres from the pin: stations offered
	farthestStation = 1200 // a little more is taken: pins move
	maxStations     = 3
)

//go:embed geo/th.json
var geoJSON []byte

type geoLine struct {
	System string `json:"system"` // BTS, MRT...
	Name   string `json:"name"`
	Color  string `json:"color"`
}

type geoStation struct {
	ID       string  `json:"id"` // its code on the map; kept in the database
	Name     string  `json:"name"`
	Province string  `json:"province"`
	District string  `json:"district"`
	Lines    []int   `json:"lines"` // places in the list of lines
	Lat      float64 `json:"lat"`
	Lng      float64 `json:"lng"`
	Title    string  `json:"title"` // "BTS สยาม"
}

type geoDistrict struct {
	Name    string   `json:"name"`
	Tambons []string `json:"tambons"`
}

type geoData struct {
	Lines     []geoLine                `json:"lines"`
	Stations  []geoStation             `json:"stations"`
	Districts map[string][]geoDistrict `json:"districts"` // by province
}

var geo = func() geoData {
	var g geoData
	if err := json.Unmarshal(geoJSON, &g); err != nil {
		panic(err) // part of the program
	}
	for i := range g.Stations {
		s := &g.Stations[i]
		systems := []string{}
		for _, l := range s.Lines {
			if n := g.Lines[l].System; !slices.Contains(systems, n) {
				systems = append(systems, n)
			}
		}
		s.Title = strings.Join(systems, " / ") + " " + s.Name
	}
	return g
}()

func stationByID(id string) *geoStation {
	i := slices.IndexFunc(geo.Stations, func(s geoStation) bool { return s.ID == id })
	if i < 0 {
		return nil
	}
	return &geo.Stations[i]
}

func districtOf(province, name string) *geoDistrict {
	list := geo.Districts[province]
	i := slices.IndexFunc(list, func(d geoDistrict) bool { return d.Name == name })
	if i < 0 {
		return nil
	}
	return &list[i]
}

// badDistrict says what is wrong; "" = fine. Both may be empty.
func badDistrict(province, district, tambon string) string {
	if district == "" && tambon == "" {
		return ""
	}
	d := districtOf(province, district)
	if d == nil {
		return "ไม่พบเขตหรืออำเภอนี้ กรุณาเลือกใหม่"
	}
	if tambon != "" && !slices.Contains(d.Tambons, tambon) {
		return "ไม่พบตำบลนี้ กรุณาเลือกใหม่"
	}
	return ""
}

// provinceOptions: what a form chooses from once the province is known.
type provinceOptions struct {
	Province  string        `json:"province"`
	Unit      string        `json:"unit"` // เขต | อำเภอ
	Town      string        `json:"town"` // the district customers call "ในเมือง…"; "" = none
	Districts []geoDistrict `json:"districts"`
	Lines     []geoLine     `json:"lines"`
	Stations  []geoStation  `json:"stations"` // none = there is no railway here
}

func optionsOf(province string) provinceOptions {
	o := provinceOptions{Province: province, Unit: "อำเภอ", Town: townOf(province), Districts: geo.Districts[province], Lines: geo.Lines, Stations: []geoStation{}}
	if province == bangkok {
		o.Unit = "เขต"
	}
	for _, s := range geo.Stations {
		if s.Province == province {
			o.Stations = append(o.Stations, s)
		}
	}
	return o
}

// townOf: the district the provincial town is in.
func townOf(province string) string {
	switch {
	case province == bangkok:
		return ""
	case districtOf(province, "เมือง"+province) != nil:
		return "เมือง" + province
	case districtOf(province, province) != nil: // อยุธยา has no อำเภอเมือง
		return province
	}
	return ""
}

// whereabouts: what is known of where a shop is. Only what was chosen is set.
type whereabouts struct {
	Province, District, Tambon string
	Stations                   []string
	Spot                       string // a road or an area people know
	Near                       string // a mall or a market it is near, not in
}

// label is how customers read it, the most helpful part first.
// The same rules are in the forms (apps/site/src/where.ts, apps/liff/src/where.js,
// apps/admin/src/where.ts): change them together.
func (w whereabouts) label() string {
	if len(w.Stations) > 0 {
		names := []string{}
		for _, id := range w.Stations {
			if s := stationByID(id); s != nil {
				names = append(names, s.Title)
			}
		}
		if len(names) > 0 {
			return strings.Join(names, " และ ")
		}
	}
	spot := w.Spot
	if w.Near != "" {
		spot = "ใกล้" + w.Near
	}
	district := w.District
	if w.Province == bangkok && district != "" {
		district = "เขต" + district
	}
	switch {
	case spot != "" && district != "":
		return spot + ", " + district
	case spot != "":
		return spot
	case w.Tambon != "":
		return w.Tambon + ", " + district
	case district != "" && district == townOf(w.Province):
		return "ในเมือง" + w.Province
	}
	return district
}

// tags are the words its place is found and grouped by, besides the province.
func (w whereabouts) tags() []string {
	out := []string{}
	add := func(v string) {
		if v != "" && !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	add(w.District)
	add(w.Tambon)
	for _, id := range w.Stations {
		if s := stationByID(id); s != nil {
			add(s.Title)
		}
	}
	add(w.Spot)
	return out
}

// metresBetween: in a straight line.
func metresBetween(lat1, lng1, lat2, lng2 float64) int {
	rad := math.Pi / 180
	a := math.Pow(math.Sin((lat2-lat1)*rad/2), 2) + math.Cos(lat1*rad)*math.Cos(lat2*rad)*math.Pow(math.Sin((lng2-lng1)*rad/2), 2)
	return int(6371000 * 2 * math.Asin(math.Min(1, math.Sqrt(a))))
}

type stationNear struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	District string `json:"district"`
	Province string `json:"province"`
	Metres   int    `json:"metres"`
}

// stationsNear: the closest first.
func stationsNear(lat, lng float64, within int) []stationNear {
	out := []stationNear{}
	for _, s := range geo.Stations {
		if m := metresBetween(lat, lng, s.Lat, s.Lng); m <= within {
			out = append(out, stationNear{s.ID, s.Title, s.District, s.Province, m})
		}
	}
	slices.SortFunc(out, func(a, b stationNear) int { return a.Metres - b.Metres })
	return out
}
