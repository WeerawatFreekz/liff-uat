package httpapi

// The link between the website's form (siteapply.go) and the shop's full form
// (shopjoin.go). A shop that passes gets a link that works once, for 7 days.
//
// The link works only for the phone number on the application: passed on, it
// does nothing, while its owner can close the page and come back. It is used
// when the form is sent. Only the token's hash is kept.

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	shopInviteLasts = 7 * 24 * time.Hour
	shopInviteGone  = "ลิงก์เชิญนี้ใช้ไม่ได้แล้ว อาจหมดอายุหรือถูกใช้ไปแล้ว ขอลิงก์ใหม่จากทีมงาน SLUXPOP"

	// shopInviteOpen: the invitation a can still be used.
	shopInviteOpen = `a.status = 'approved' AND a.role = 'shop' AND a.invite_used_at IS NULL AND a.invite_expires_at > now()`
	// shopInviteOwn: the person $2 has the number on the application a.
	shopInviteOwn = `EXISTS (SELECT 1 FROM users u WHERE u.id = $2 AND u.phone_hash = a.phone_hash)`
)

// siteInvite: how far an invitation has come, for the console.
type siteInvite struct {
	ExpiresAt time.Time  `json:"expiresAt"`
	By        string     `json:"by"`
	ClaimedAt *time.Time `json:"claimedAt"` // opened by an account
	UsedAt    *time.Time `json:"usedAt"`    // the full form was sent
	Shop      string     `json:"shop"`      // that form's status; "" = not sent, or removed
}

// POST /v1/admin/site-applications/{id}/invite — a new link; the one before stops working.
func (s *Server) adminInviteSiteApplication(w http.ResponseWriter, r *http.Request) {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		s.internal(w, "shop invite token", err)
		return
	}
	token := base64.RawURLEncoding.EncodeToString(b)
	by, expires := actorOf(r), time.Now().Add(shopInviteLasts)
	var ref string
	err := s.DB.QueryRow(r.Context(), `
		UPDATE site_applications a SET invite_hash = $2, invite_expires_at = $3, invited_by = $4,
			invite_user_id = NULL, invite_claimed_at = NULL, invite_used_at = NULL, shop_application_id = NULL
		WHERE a.id = $1 AND a.status = 'approved' AND a.role = 'shop'
			AND (a.invite_used_at IS NULL OR NOT EXISTS (SELECT 1 FROM shop_applications f WHERE f.id = a.shop_application_id AND f.status <> 'rejected'))
		RETURNING a.ref`, r.PathValue("id"), hashInvite(token), expires, by).Scan(&ref)
	switch {
	case errors.Is(err, pgx.ErrNoRows) || isInvalidInput(err):
		writeErr(w, http.StatusConflict, "changed", "สร้างลิงก์เชิญไม่ได้ ใบสมัครนี้ยังไม่ผ่าน หรือร้านส่งข้อมูลมาแล้ว กรุณาโหลดใหม่")
	case err != nil:
		s.internal(w, "shop invite", err)
	default:
		s.auditAs(r, "site_application_invite", ref, map[string]any{"expires": expires.UTC().Format(time.RFC3339)})
		writeJSON(w, http.StatusOK, map[string]any{"token": token, "invite": siteInvite{ExpiresAt: expires, By: by}})
	}
}

// shopInvite: what the website's form already told us, to start the full one with.
type shopInvite struct {
	ID          string   `json:"id"`
	ShopName    string   `json:"shopName"`
	Category    string   `json:"category"`
	InPlace     bool     `json:"inPlace"`
	PlaceID     string   `json:"placeId"`
	PlaceOther  string   `json:"placeOther"`
	AreaID      string   `json:"areaId"`
	AreaOther   string   `json:"areaOther"`
	NearPlace   bool     `json:"nearPlace"`
	Province    string   `json:"province"`
	District    string   `json:"district"`
	Tambon      string   `json:"tambon"`
	Stations    []string `json:"stations"`
	ContactName string   `json:"contactName"`
}

// myInvite is the invitation this person may fill in now; nil = none.
func (s *Server) myInvite(ctx context.Context, user string) (*shopInvite, error) {
	var v shopInvite
	var other string
	var name []byte
	err := s.DB.QueryRow(ctx, `
		SELECT a.id::text, left(a.name, 60), a.category, COALESCE(p.id::text, ''), COALESCE(a.area_id::text, ''), a.place_other, a.province,
			a.contact_name_enc,
			a.near_place AND p.id IS NOT NULL, a.district, a.tambon, array_remove(ARRAY[a.station], '')
		FROM site_applications a JOIN users u ON u.id = a.invite_user_id AND u.phone_hash = a.phone_hash
		LEFT JOIN places p ON p.id = a.place_id AND p.kind IN ('mall', 'market')
		WHERE a.invite_user_id = $1 AND `+shopInviteOpen+`
		ORDER BY a.invite_claimed_at DESC LIMIT 1`, user).
		Scan(&v.ID, &v.ShopName, &v.Category, &v.PlaceID, &v.AreaID, &other, &v.Province, &name,
			&v.NearPlace, &v.District, &v.Tambon, &v.Stations)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	v.InPlace = v.PlaceID != "" && !v.NearPlace
	// Typed, not chosen: it may be a mall or a street. The shop says which.
	v.PlaceOther, v.AreaOther = other, other
	v.ContactName = s.decrypt(name)
	return &v, err
}

func (s *Server) replyInvite(w http.ResponseWriter, r *http.Request, user string) {
	v, err := s.myInvite(r.Context(), user)
	if err != nil {
		s.internal(w, "my invite", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]*shopInvite{"invite": v})
}

// GET /v1/shop/invite — the one opened before, if it can still be used.
func (s *Server) shopInvite(w http.ResponseWriter, r *http.Request) {
	sess, _ := sessionFrom(r)
	s.replyInvite(w, r, sess.UserID)
}

// POST /v1/shop/invite {token} — opens the link, for the phone number on the application.
func (s *Server) claimShopInvite(w http.ResponseWriter, r *http.Request) {
	sess, _ := sessionFrom(r)
	ctx := r.Context()
	var in struct {
		Token string `json:"token"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if !s.allow(ctx, "rl:shopinvite:"+sess.UserID, 60, time.Hour) {
		writeErr(w, http.StatusTooManyRequests, "rate_limited", "ลองบ่อยเกินไป กรุณารอสักครู่")
		return
	}
	var ref string
	err := s.DB.QueryRow(ctx, `
		UPDATE site_applications a SET invite_user_id = $2, invite_claimed_at = now()
		WHERE a.invite_hash = $1 AND `+shopInviteOwn+` AND `+shopInviteOpen+`
		RETURNING a.ref`, hashInvite(in.Token), sess.UserID).Scan(&ref)
	if errors.Is(err, pgx.ErrNoRows) {
		// The same person opening it again after sending: they come to see the answer.
		err = s.DB.QueryRow(ctx, `SELECT ref FROM site_applications WHERE invite_hash = $1 AND invite_user_id = $2 AND invite_used_at IS NOT NULL`,
			hashInvite(in.Token), sess.UserID).Scan(&ref)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		// A good link, but another number: say which one to sign in with.
		var phone []byte
		err = s.DB.QueryRow(ctx, `SELECT a.phone_enc FROM site_applications a WHERE a.invite_hash = $1 AND `+shopInviteOpen, hashInvite(in.Token)).Scan(&phone)
		if err == nil {
			writeErr(w, http.StatusForbidden, "invite_phone", shopInvitePhone(s.decrypt(phone)))
			return
		}
	}
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		writeErr(w, http.StatusGone, "invite_gone", shopInviteGone)
	case err != nil:
		s.internal(w, "open shop invite", err)
	default:
		noteTarget(w, ref)
		s.replyInvite(w, r, sess.UserID)
	}
}

// shopInvitePhone gives only the last digits: enough for the owner to know it.
func shopInvitePhone(phone string) string {
	end := ""
	if len(phone) >= 4 {
		end = " (ลงท้ายด้วย " + phone[len(phone)-4:] + ")"
	}
	return "ลิงก์นี้ใช้ได้เฉพาะเบอร์ที่กรอกในใบสมัคร" + end + " เข้าสู่ระบบด้วยเบอร์นั้นเพื่อกรอกข้อมูลต่อ"
}

var errInviteGone = errors.New("shop invite gone")

// useInvite runs send, which stores the full form and returns its id, and marks
// the invitation used: both or neither.
func (s *Server) useInvite(ctx context.Context, invite, user string, send func(pgx.Tx) (string, error)) error {
	if !uuidRe.MatchString(invite) {
		return errInviteGone
	}
	return pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		var ok bool
		err := tx.QueryRow(ctx, `SELECT true FROM site_applications a WHERE a.id = $1 AND a.invite_user_id = $2 AND `+shopInviteOwn+` AND `+shopInviteOpen+` FOR UPDATE`,
			invite, user).Scan(&ok)
		if errors.Is(err, pgx.ErrNoRows) {
			return errInviteGone
		}
		if err != nil {
			return err
		}
		id, err := send(tx)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE site_applications SET invite_used_at = now(), shop_application_id = $2 WHERE id = $1`, invite, id)
		return err
	})
}
