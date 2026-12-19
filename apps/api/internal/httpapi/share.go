package httpapi

// What a chat shows of a shared coupon's link (app.sluxpop.com/?c=...): its
// name, shop and picture, while it can be claimed. A message keeps what it
// showed when it was sent, so it says until when, and never how many are left.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/images"
)

// shareDesign is raised when the ticket is drawn anew: chats remember a
// picture by its address.
const shareDesign = "1"

var couponIDRe = regexp.MustCompile(`^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)

// sharedCoupon finds the coupon of a link and where it stands now.
// pgx.ErrNoRows: there is none, or customers may not see it yet.
func (s *Server) sharedCoupon(ctx context.Context, id string) (campaignRow, string, error) {
	if !couponIDRe.MatchString(id) {
		return campaignRow{}, "", pgx.ErrNoRows
	}
	row, err := s.campaigns.get(ctx, id, s.loadCampaignRow)
	if err != nil {
		return row, "", err
	}
	full, _ := s.Queue.IsFull(ctx, id)
	return row, phaseOf(time.Now(), row.OpensAt, row.ClosesAt, row.Status, full || row.ShopFull || row.Granted >= row.Capacity), nil
}

// asCoupon turns the app's head into that of one coupon. The app's own
// picture stays for one that can no longer be claimed.
func (v *seoView) asCoupon(c campaignRow, phase string) {
	v.Page = "/?c=" + c.ID
	v.Indexed = false // search results hold the app, not coupons that come and go
	switch phase {
	case "closed", "full":
		v.Title = "คูปองใบนี้ปิดรับแล้ว"
		if phase == "full" {
			v.Title = "คูปองใบนี้สิทธิ์เต็มแล้ว"
		}
		v.Description = "ดูคูปองอื่นที่ยังรับได้ใน SLUXPOP"
		return
	case "upcoming":
		v.Description = "เปิดให้รับ " + thaiDate(c.OpensAt)
	default:
		v.Description = "รับได้ถึง " + thaiDate(c.ClosesAt)
	}
	v.Title = c.Title
	if c.ShopName != "" {
		v.Description = c.ShopName + " · " + v.Description
	}
	v.Description += " กดรับฟรีใน SLUXPOP"
	v.ImageURL = v.SiteURL + "/v1/share/" + c.ID + "?v=" + shareVersion(c.ImageURL)
	v.ImageAlt = c.Title
}

func shareVersion(image string) string {
	sum := sha256.Sum256([]byte(shareDesign + image))
	return hex.EncodeToString(sum[:4])
}

// thaiDate: "2 ม.ค. 2570", in Thai time.
func thaiDate(t time.Time) string {
	t = t.In(time.FixedZone("ICT", 7*3600))
	months := []string{"ม.ค.", "ก.พ.", "มี.ค.", "เม.ย.", "พ.ค.", "มิ.ย.", "ก.ค.", "ส.ค.", "ก.ย.", "ต.ค.", "พ.ย.", "ธ.ค."}
	return fmt.Sprintf("%d %s %d", t.Day(), months[t.Month()-1], t.Year()+543)
}

// shareCards keeps the pictures made lately, about 100 KB each.
type shareCards struct {
	mu     sync.Mutex
	made   map[string][]byte
	flight flight
}

const shareCardsMax = 100

// GET /v1/share/{id}: the picture of a coupon's link. ?v= only tells chats
// that it has changed.
func (s *Server) sharePicture(w http.ResponseWriter, r *http.Request) {
	row, phase, err := s.sharedCoupon(r.Context(), r.PathValue("id"))
	switch {
	case errors.Is(err, pgx.ErrNoRows) || (err != nil && isInvalidInput(err)):
		writeErr(w, http.StatusNotFound, "not_found", "ไม่พบคูปองนี้")
		return
	case err != nil:
		s.internal(w, "share picture", err)
		return
	case phase == "closed" || phase == "full":
		http.Redirect(w, r, s.WebURL+"/og.png", http.StatusFound)
		return
	}
	body, keep := s.shareCard(row.ImageURL)
	if body == nil {
		http.Redirect(w, r, s.WebURL+"/og.png", http.StatusFound)
		return
	}
	age := "public, max-age=86400"
	if !keep {
		age = "public, max-age=60"
	}
	w.Header().Set("Cache-Control", age)
	w.Header().Set("Content-Type", "image/jpeg")
	_, _ = w.Write(body)
}

// shareCard makes the picture once, however many ask. Without the coupon's
// own picture it is the plain ticket; keep = false when that is only because
// the picture could not be fetched just now.
func (s *Server) shareCard(image string) (body []byte, keep bool) {
	if !s.Images.Owns(image) { // none, or a link to another site: never fetched from here
		body, err := images.PlainShareCard()
		if err != nil {
			s.Log.Error("share picture", "err", err)
		}
		return body, true
	}
	s.cards.mu.Lock()
	body = s.cards.made[image]
	s.cards.mu.Unlock()
	if body != nil {
		return body, true
	}
	body, _ = s.cards.flight.do(image, func() any {
		// Not the visitor's context: others may be waiting for the same picture.
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		photo, err := s.Images.Get(ctx, images.SmallKey(image))
		if err != nil { // stored before there were small copies
			photo, err = s.Images.Get(ctx, image)
		}
		var card []byte
		if err == nil {
			card, err = images.ShareCard(photo)
		}
		if err != nil {
			s.Log.Warn("share picture", "image", image, "err", err)
			return []byte(nil)
		}
		s.cards.mu.Lock()
		defer s.cards.mu.Unlock()
		if s.cards.made == nil || len(s.cards.made) >= shareCardsMax {
			s.cards.made = map[string][]byte{}
		}
		s.cards.made[image] = card
		return card
	}).([]byte)
	if body != nil {
		return body, true
	}
	body, err := images.PlainShareCard()
	if err != nil {
		s.Log.Error("share picture", "err", err)
	}
	return body, false
}

// couponHead: seoHeadHTML for a link to a coupon. Whatever goes wrong, the
// app's own head is still right.
func (s *Server) couponHead(ctx context.Context, v *seoView, id string) {
	if id = strings.ToLower(id); id == "" {
		return
	}
	row, phase, err := s.sharedCoupon(ctx, id)
	if err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			s.Log.Warn("seo head of a coupon", "err", err)
		}
		return
	}
	v.asCoupon(row, phase)
}
