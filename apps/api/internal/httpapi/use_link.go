package httpapi

// How a coupon is used. "qr": shown at the shop, staff confirm (redeem.go).
// "link": opens the shop's website; "app": opens the shop's app through an
// https Universal Link / App Link (LINE opens the app when it has one, else
// the same address in the browser). With a link the customer stamps the
// coupon used themselves. Links only go to domains an owner allowed.

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/platform"
)

const (
	maxUseURL     = 2000
	maxLinkDomain = 50 // domains in the list
	// codeSlot: where the customer's code goes in a link, filled when shown.
	codeSlot = "{code}"
)

// useSettings: the fields of the coupon forms. nil = unchanged.
type useSettings struct {
	UseMode *string `json:"useMode"` // qr | link | app
	UseURL  *string `json:"useUrl"`
	// How staff confirm it at the counter: both (scan or branch code) | code.
	ConfirmBy *string `json:"confirmBy"`
	// The time after "use this coupon", and how it ends (use_timer.go).
	TimerMinutes *int    `json:"timerMinutes"` // 0 = none
	TimerEnd     *string `json:"timerEnd"`     // used | expired | expired_keep
}

var confirmBys = map[string]bool{"both": true, "code": true}

const badConfirmBy = "วิธียืนยันที่หน้าร้านต้องเป็น both หรือ code"

// cleanDomain: "Shop.example.com" -> "shop.example.com"; "" when it is not a
// plain host name.
func cleanDomain(d string) string {
	d = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(d)), ".")
	if len(d) > 253 || !strings.Contains(d, ".") || net.ParseIP(d) != nil {
		return ""
	}
	for _, label := range strings.Split(d, ".") {
		if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return ""
		}
		for _, r := range label {
			if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-') {
				return ""
			}
		}
	}
	return d
}

// hostAllowed: the host is one of the domains or under one.
func hostAllowed(host string, domains []string) bool {
	host = strings.ToLower(host)
	return slices.ContainsFunc(domains, func(d string) bool { return host == d || strings.HasSuffix(host, "."+d) })
}

// checkUseURL returns a message when the link cannot be used.
func checkUseURL(raw string, domains []string) string {
	if raw == "" {
		return "กรุณาใส่ลิงก์"
	}
	if utf8.RuneCountInString(raw) > maxUseURL || strings.ContainsAny(raw, " \t\r\n") {
		return "ลิงก์ยาวเกินไปหรือมีช่องว่าง"
	}
	u, err := url.Parse(strings.ReplaceAll(raw, codeSlot, "CODE"))
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.Port() != "" {
		return "ลิงก์ต้องขึ้นต้นด้วย https:// (ไม่รับแบบ myapp://)"
	}
	if !hostAllowed(u.Hostname(), domains) {
		return "โดเมน " + u.Hostname() + " ยังไม่อยู่ในรายการที่อนุญาต (ผู้ดูแลระบบเพิ่มได้ที่หน้าสถานะระบบ)"
	}
	return ""
}

func (s *Server) linkDomains(ctx context.Context) ([]string, error) {
	rows, err := s.DB.Query(ctx, `SELECT domain FROM link_domains ORDER BY domain`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// cleanUse checks the form's fields against what the coupon has now (before:
// "" when it is new) and returns the values to store; nil = unchanged.
func (s *Server) cleanUse(ctx context.Context, in useSettings, beforeMode, beforeURL string) (mode, link *string, msg string, err error) {
	if in.UseMode == nil && in.UseURL == nil {
		return nil, nil, "", nil
	}
	m, u := beforeMode, beforeURL
	if in.UseMode != nil {
		m = *in.UseMode
	}
	if in.UseURL != nil {
		u = strings.TrimSpace(*in.UseURL)
	}
	switch m {
	case "qr":
		u = ""
	case "link", "app":
		domains, err := s.linkDomains(ctx)
		if err != nil {
			return nil, nil, "", err
		}
		if msg := checkUseURL(u, domains); msg != "" {
			return nil, nil, msg, nil
		}
	default:
		return nil, nil, "วิธีใช้คูปองต้องเป็น qr, link หรือ app", nil
	}
	return &m, &u, "", nil
}

// useLink: the link shown to this customer, with their code in it; "" when
// the coupon is shown at the shop or its domain is no longer allowed.
func useLink(mode, raw, code string, domains []string) string {
	if mode == "qr" || checkUseURL(raw, domains) != "" {
		return ""
	}
	return strings.ReplaceAll(raw, codeSlot, url.QueryEscape(code))
}

// fillUse sets how each coupon is used, for the customer.
func (s *Server) fillUse(ctx context.Context, ms []myClaim) {
	need := slices.ContainsFunc(ms, func(m myClaim) bool { return m.UseMode != "qr" })
	if !need {
		return
	}
	domains, err := s.linkDomains(ctx)
	if err != nil {
		s.Log.Warn("link domains", "err", err)
	}
	for i := range ms {
		m := &ms[i]
		if m.UseURL = useLink(m.UseMode, m.UseURL, m.Code, domains); m.UseURL == "" {
			m.UseMode = "qr"
		}
	}
}

// walletCoupons: the person's coupons that can still be used, ending soonest
// first, up to n.
func (s *Server) walletCoupons(ctx context.Context, userID string, n int, lang string) ([]myClaim, error) {
	out := []myClaim{}
	now := time.Now()
	err := platform.WithUser(ctx, s.DB, userID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, myClaimSelect+` AND `+redeemedSQL+` IS NULL AND `+expiresSQL+` > now()
			ORDER BY LEAST(cl.auto_used_at, `+expiresSQL+`), cl.created_at LIMIT $2`, userID, n)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var m myClaim
			if err := scanMyClaim(rows, &m, now, lang); err != nil {
				return err
			}
			out = append(out, m)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}
	s.fillUse(ctx, out)
	return out, nil
}

// POST /v1/me/claims/{campaignId}/used — the customer used a coupon on the
// shop's website or app. Coupons shown at the shop are confirmed by staff.
func (s *Server) selfUseClaim(w http.ResponseWriter, r *http.Request) {
	sess, _ := sessionFrom(r)
	ctx := r.Context()
	if !s.allow(ctx, "rl:redeem:"+sess.UserID, 60, 10*time.Minute) {
		writeErr(w, http.StatusTooManyRequests, "rate_limited", "ลองบ่อยเกินไป กรุณารอสักครู่")
		return
	}
	var claimID, wsID string
	var m myClaim
	now := time.Now()
	err := platform.WithUser(ctx, s.DB, sess.UserID, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT cl.id::text, cl.workspace_id::text FROM claims cl
			WHERE cl.user_id = $1 AND cl.campaign_id = $2 AND cl.status = 'granted'`,
			sess.UserID, r.PathValue("campaignId")).Scan(&claimID, &wsID); err != nil {
			return err
		}
		return scanMyClaim(tx.QueryRow(ctx, myClaimSelect+` AND cl.id = $2`, sess.UserID, claimID), &m, now, langOf(r))
	})
	if errors.Is(err, pgx.ErrNoRows) || isInvalidInput(err) {
		writeErr(w, http.StatusNotFound, "not_found", "ไม่พบสิทธิ์นี้")
		return
	}
	if err != nil {
		s.internal(w, "load coupon", err)
		return
	}
	switch {
	case m.State == "used":
		writeJSON(w, http.StatusOK, m)
		return
	case m.State == "expired":
		writeExpired(w, m)
		return
	case m.UseMode == "qr":
		writeErr(w, http.StatusConflict, "staff_confirm", "คูปองนี้ใช้ที่ร้าน ให้พนักงานเป็นคนกดยืนยัน")
		return
	}
	err = platform.WithWorkspace(ctx, s.DB, wsID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE claims SET redeemed_at = now(), `+usedAtSQL("NULL::uuid")+`
			WHERE id = $1 AND workspace_id = $2 AND `+usableSQL, claimID, wsID)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO redemption_events (claim_id, workspace_id, action, actor, ip, method)
			VALUES ($1, $2, 'used', 'customer-self', $3, 'self')`, claimID, wsID, clientIP(r))
		return err
	})
	if err != nil {
		s.internal(w, "self use", err)
		return
	}
	err = platform.WithUser(ctx, s.DB, sess.UserID, func(tx pgx.Tx) error {
		return scanMyClaim(tx.QueryRow(ctx, myClaimSelect+` AND cl.id = $2`, sess.UserID, claimID), &m, time.Now(), langOf(r))
	})
	if err != nil {
		s.internal(w, "reload coupon", err)
		return
	}
	if m.State != "used" { // its time ran out between the check and the stamp
		writeExpired(w, m)
		return
	}
	ms := []myClaim{m}
	s.fillUse(ctx, ms)
	writeJSON(w, http.StatusOK, ms[0])
}

// ---------------------------------------------------------------------------
// admin

type linkDomain struct {
	Domain  string    `json:"domain"`
	AddedBy string    `json:"addedBy"`
	AddedAt time.Time `json:"addedAt"`
	Coupons int       `json:"coupons"` // coupons linking there now
}

func (s *Server) listLinkDomains(ctx context.Context) ([]linkDomain, error) {
	rows, err := s.DB.Query(ctx, `
		SELECT d.domain, d.added_by, d.added_at,
		       (SELECT count(*) FROM campaigns c WHERE c.use_mode <> 'qr'
		          AND (substring(c.use_url from '^https://([^/?#]+)') = d.domain
		            OR substring(c.use_url from '^https://([^/?#]+)') LIKE '%.' || d.domain))::int
		FROM link_domains d ORDER BY d.domain`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (linkDomain, error) {
		var d linkDomain
		return d, r.Scan(&d.Domain, &d.AddedBy, &d.AddedAt, &d.Coupons)
	})
}

// GET /v1/admin/link-domains
func (s *Server) adminLinkDomains(w http.ResponseWriter, r *http.Request) {
	ds, err := s.listLinkDomains(r.Context())
	if err != nil {
		s.internal(w, "link domains", err)
		return
	}
	writeJSON(w, http.StatusOK, ds)
}

// PUT /v1/admin/link-domains {"domains": [...]} — owners; the whole list.
// Coupons linking to a removed domain are shown at the shop until it is back.
func (s *Server) adminSetLinkDomains(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Domains []string `json:"domains"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	clean := []string{}
	for _, d := range in.Domains {
		c := cleanDomain(d)
		if c == "" {
			writeErr(w, http.StatusBadRequest, "bad_request", "โดเมนไม่ถูกต้อง: "+d+" (ใส่แค่ชื่อ เช่น shop.example.com)")
			return
		}
		if !slices.Contains(clean, c) {
			clean = append(clean, c)
		}
	}
	if len(clean) > maxLinkDomain {
		writeErr(w, http.StatusBadRequest, "bad_request", "ใส่ได้ไม่เกิน 50 โดเมน")
		return
	}
	ctx := r.Context()
	by := adminFrom(r).Email
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM link_domains WHERE NOT (domain = ANY($1::text[]))`, clean); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO link_domains (domain, added_by) SELECT unnest($1::text[]), $2 ON CONFLICT DO NOTHING`, clean, by)
		return err
	})
	if err != nil {
		s.internal(w, "set link domains", err)
		return
	}
	s.auditAs(r, "link_domains", "", map[string]any{"domains": clean})
	ds, err := s.listLinkDomains(ctx)
	if err != nil {
		s.internal(w, "link domains", err)
		return
	}
	writeJSON(w, http.StatusOK, ds)
}
