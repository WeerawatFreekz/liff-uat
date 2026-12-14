package httpapi

// "Near me": places (malls, streets, shops on their own) that have coupons to claim, and the
// coupons of one place. The phone works out which place is near: where a
// customer is never reaches the API, so there is nothing to store or leak.
//
// For admins it is a campaign (near_campaign): it has a name, a picture and a
// text, banners and campaign shelves can lead to it. Its coupons are not
// picked: each coupon is in it where its branches are.

import (
	"context"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
)

// nearKey stands for it where a campaign's name is kept (banners, shelves).
const nearKey = "@near"

type nearInfo struct {
	Name        string  `json:"name"`
	ImageURL    string  `json:"imageUrl"`
	Description string  `json:"description"`
	NearbyKm    float64 `json:"nearbyKm"` // in no place: places this close show their coupons; 0 = off

	coupons int
	i18n    translations
}

func (n *nearInfo) in(lang string) *nearInfo {
	if n == nil {
		return nil
	}
	return &nearInfo{Name: n.i18n.title(lang, n.Name), ImageURL: n.i18n.image(lang, n.ImageURL), Description: n.i18n.description(lang, n.Description), NearbyKm: n.NearbyKm}
}

func (s *Server) loadNear(ctx context.Context, f *homeFeed) error {
	f.places = []nearPlace{}
	var in nearInfo
	var active bool
	if err := s.DB.QueryRow(ctx, `SELECT name, image_url, description, active, i18n, nearby_km::float8 FROM near_campaign`).
		Scan(&in.Name, &in.ImageURL, &in.Description, &active, &in.i18n, &in.NearbyKm); err != nil || !active {
		return err
	}
	places, err := s.loadPlaces(ctx, f.Now)
	if err != nil || len(places) == 0 {
		return err
	}
	ids := map[string]bool{}
	for _, p := range places {
		for _, c := range p.cards {
			ids[c.ID] = true
		}
	}
	in.coupons = len(ids)
	f.places, f.Near = places, &in
	return nil
}

type nearPlace struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Province string   `json:"province"`
	Lat      *float64 `json:"lat"` // null: in the list, not found by location
	Lng      *float64 `json:"lng"`
	Radius   int      `json:"radius"` // metres: within it they are there
	Coupons  int      `json:"coupons"`
	ImageURL string   `json:"imageUrl"` // of its first coupon

	i18n  translations
	cards []homeCard
	hot   []homeCard // the same, most used there first (rankPlaces)
}

// placeLink: a coupon that can be used at a branch in a place.
type placeLink struct {
	place          nearPlace
	coupon, branch string
	quota          *int // nil: the branch shares the coupon's seats
	granted        int
}

// nearBranch: the branches (b, in place p) where coupon c can be used. Without
// chosen branches that is every branch of its shop, in the coupon's provinces.
const nearBranch = `(EXISTS (SELECT 1 FROM campaign_branches x WHERE x.campaign_id = c.id AND x.branch_id = b.id)
	OR NOT EXISTS (SELECT 1 FROM campaign_branches x WHERE x.campaign_id = c.id)
	   AND (c.provinces = '{}' OR p.province = ANY (c.provinces)))`

func (s *Server) loadPlaces(ctx context.Context, now time.Time) ([]nearPlace, error) {
	cards, err := s.homeCards(ctx, now, "placed", 5000)
	if err != nil {
		return nil, err
	}
	rows, err := s.DB.Query(ctx, `
		SELECT p.id::text, p.name, p.province, p.lat, p.lng, p.radius_m, p.i18n, c.id::text, b.id::text, cb.quota, COALESCE(cb.granted, 0)
		FROM campaigns c
		JOIN branches b ON b.workspace_id = c.workspace_id
		JOIN places p ON p.id = b.place_id
		LEFT JOIN campaign_branches cb ON cb.campaign_id = c.id AND cb.branch_id = b.id
		WHERE`+cardLive+` AND c.show_on_home AND `+nearBranch+`
		ORDER BY p.name, b.name LIMIT 50000`)
	if err != nil {
		return nil, err
	}
	links, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (placeLink, error) {
		var l placeLink
		return l, r.Scan(&l.place.ID, &l.place.Name, &l.place.Province, &l.place.Lat, &l.place.Lng, &l.place.Radius, &l.place.i18n, &l.coupon, &l.branch, &l.quota, &l.granted)
	})
	if err != nil {
		return nil, err
	}
	return placesOf(cards, links), nil
}

// placesOf puts each coupon under its places, in the order of cards. With
// seats per branch the card shows the seats of the branch in that place, and
// is left out where they are gone.
func placesOf(cards []homeCard, links []placeLink) []nearPlace {
	type key struct{ place, coupon string }
	at := map[key]homeCard{}
	byID := make(map[string]homeCard, len(cards))
	for _, c := range cards {
		byID[c.ID] = c
	}
	out := []nearPlace{}
	seen := map[string]bool{}
	for _, l := range links {
		c, ok := byID[l.coupon]
		if !ok {
			continue
		}
		if l.quota != nil {
			c.Capacity, c.Remaining, c.ByBranch = *l.quota, *l.quota-l.granted, false
			c.BranchID = l.branch
			if c.Remaining <= 0 {
				continue
			}
		}
		// A shop with two branches in one place: the one with more seats left.
		k := key{l.place.ID, l.coupon}
		if was, ok := at[k]; !ok || c.Remaining > was.Remaining {
			at[k] = c
		}
		if !seen[l.place.ID] {
			seen[l.place.ID] = true
			out = append(out, l.place)
		}
	}
	for i := range out {
		for _, c := range cards {
			if v, ok := at[key{out[i].ID, c.ID}]; ok {
				out[i].cards = append(out[i].cards, v)
			}
		}
		out[i].Coupons = len(out[i].cards)
	}
	return out
}

// GET /v1/places — every place with coupons to claim. The coupons of one:
// GET /v1/home/list?place=<id>.
func (s *Server) nearPlaces(w http.ResponseWriter, r *http.Request) {
	feed, err := s.loadHomeFeed(r.Context())
	if err != nil {
		s.internal(w, "places", err)
		return
	}
	lang := langOf(r)
	places := make([]nearPlace, len(feed.places))
	for i, p := range feed.places {
		p.Name = p.i18n.title(lang, p.Name)
		p.ImageURL = p.cards[0].in(lang).ImageURL // only places with coupons are here
		places[i] = p
	}
	writeJSON(w, http.StatusOK, map[string]any{"near": feed.Near.in(lang), "places": places})
}
