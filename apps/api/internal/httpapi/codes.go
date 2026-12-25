package httpapi

// Coupon codes: how a campaign's codes are made (random / shared / import)
// and the pool winners take them from (migration 0005).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/platform"
)

const (
	maxPoolCodes   = 100_000 // codes per campaign (random pool or import)
	maxCodeLen     = 64
	maxCodesBody   = 8 << 20 // an import of 100,000 codes of up to 64 characters
	defaultCodeLen = 10
)

var (
	codeModes    = map[string]bool{"random": true, "shared": true, "import": true}
	codeDisplays = map[string]bool{"all": true, "qr": true, "barcode": true, "text": true}
	prefixRe     = regexp.MustCompile(`^[A-Z0-9-]{0,12}$`)
)

// codeSettings is the part of a campaign create / update about codes.
// Pointers: nil = leave unchanged (update).
type codeSettings struct {
	Mode    *string  `json:"codeMode"`
	Prefix  *string  `json:"codePrefix"`
	Length  *int     `json:"codeLength"`
	Shared  *string  `json:"sharedCode"`
	Display *string  `json:"codeDisplay"`
	Codes   []string `json:"codes"` // import: the whole list, replaces the pool
}

// badInput is a validation error raised inside a transaction; the handler
// answers 400 with its message.
type badInput struct{ msg string }

func (e badInput) Error() string { return e.msg }

func asBadInput(err error) (string, bool) {
	var b badInput
	if errors.As(err, &b) {
		return b.msg, true
	}
	return "", false
}

// validCode: printable ASCII without spaces, quotes or commas, so it fits a
// Code 128 barcode and a CSV cell unchanged.
func validCode(c string) bool {
	if c == "" || len(c) > maxCodeLen {
		return false
	}
	for i := 0; i < len(c); i++ {
		b := c[i]
		if b < 0x21 || b > 0x7e || b == ',' || b == '"' {
			return false
		}
	}
	return true
}

// normalize trims and checks the settings; it returns a message for the user.
func (c *codeSettings) normalize() string {
	if c.Mode != nil && !codeModes[*c.Mode] {
		return "วิธีสร้างรหัสไม่ถูกต้อง"
	}
	if c.Prefix != nil {
		p := strings.ToUpper(strings.TrimSpace(*c.Prefix))
		if !prefixRe.MatchString(p) {
			return "คำนำหน้ารหัสใช้ A-Z, 0-9 และ - ได้ไม่เกิน 12 ตัว"
		}
		c.Prefix = &p
	}
	if c.Length != nil && (*c.Length < 6 || *c.Length > 16) {
		return "ความยาวรหัสสุ่มต้องอยู่ระหว่าง 6–16 ตัว"
	}
	if c.Shared != nil {
		s := strings.TrimSpace(*c.Shared)
		if s != "" && !validCode(s) {
			return "รหัสใช้ตัวอักษรภาษาอังกฤษ ตัวเลข หรือสัญลักษณ์ ไม่มีช่องว่าง ไม่เกิน 64 ตัว"
		}
		c.Shared = &s
	}
	if c.Display != nil && !codeDisplays[*c.Display] {
		return "รูปแบบการแสดงรหัสไม่ถูกต้อง"
	}
	if c.Codes != nil {
		if len(c.Codes) == 0 {
			return "ไฟล์ไม่มีรหัส"
		}
		if len(c.Codes) > maxPoolCodes {
			return fmt.Sprintf("นำเข้าได้ไม่เกิน %d รหัสต่อคูปอง", maxPoolCodes)
		}
		seen := make(map[string]struct{}, len(c.Codes))
		var bad, dup []string
		for i, code := range c.Codes {
			code = strings.TrimSpace(code)
			c.Codes[i] = code
			if !validCode(code) {
				bad = append(bad, fmt.Sprintf("ลำดับที่ %d", i+1))
			} else if _, ok := seen[code]; ok {
				dup = append(dup, code)
			}
			seen[code] = struct{}{}
		}
		if len(bad) > 0 {
			return "รหัสไม่ถูกต้อง: " + firstFew(bad)
		}
		if len(dup) > 0 {
			return "รหัสซ้ำในไฟล์: " + firstFew(dup)
		}
	}
	return ""
}

// changed names the code fields in an update, for the audit log (never the codes).
func (c codeSettings) changed() []string {
	var f []string
	for name, on := range map[string]bool{"codeMode": c.Mode != nil, "codePrefix": c.Prefix != nil,
		"codeLength": c.Length != nil, "sharedCode": c.Shared != nil, "codeDisplay": c.Display != nil} {
		if on {
			f = append(f, name)
		}
	}
	if c.Codes != nil {
		f = append(f, fmt.Sprintf("codes(%d)", len(c.Codes)))
	}
	return f
}

func firstFew(list []string) string {
	if len(list) <= 5 {
		return strings.Join(list, ", ")
	}
	return strings.Join(list[:5], ", ") + fmt.Sprintf(" และอีก %d รายการ", len(list)-5)
}

// enough random codes for the seats: at most about 1 in 1,000 of the space is used.
func randomSpaceOK(length, capacity int) bool {
	return math.Pow(32, float64(length)) >= float64(capacity)*1000
}

func randomPoolOK(length, capacity int) error {
	if capacity > maxPoolCodes {
		return badInput{fmt.Sprintf("แบบสุ่มรหัสรองรับไม่เกิน %d สิทธิ์ต่อคูปอง", maxPoolCodes)}
	}
	if !randomSpaceOK(length, capacity) {
		return badInput{"รหัสสั้นเกินไปสำหรับจำนวนสิทธิ์นี้ กรุณาเพิ่มความยาวรหัส"}
	}
	return nil
}

// rebuildPool replaces a campaign's unassigned codes, before anyone queued.
// tx must already be scoped to the workspace.
func rebuildPool(ctx context.Context, tx pgx.Tx, cid, wsID, mode, prefix string, length, capacity int, codes []string) error {
	if _, err := tx.Exec(ctx, `DELETE FROM coupon_codes WHERE campaign_id = $1 AND claim_id IS NULL`, cid); err != nil {
		return err
	}
	switch mode {
	case "random":
		return fillPool(ctx, tx, cid, wsID, prefix, length, capacity)
	case "import":
		// The same code in another campaign of this shop would let two people
		// hold one code at the till.
		rows, err := tx.Query(ctx, `
			SELECT DISTINCT code FROM coupon_codes
			WHERE workspace_id = $1 AND campaign_id <> $2 AND code = ANY($3::text[]) LIMIT 6`, wsID, cid, codes)
		if err != nil {
			return err
		}
		taken, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return err
		}
		if len(taken) > 0 {
			return badInput{"รหัสซ้ำกับคูปองอื่นของร้านนี้: " + firstFew(taken)}
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO coupon_codes (campaign_id, workspace_id, code)
			SELECT $1, $2, unnest($3::text[])`, cid, wsID, codes)
		return err
	}
	return nil // shared: no pool
}

// fillPool makes random codes until every seat has one; those there stay.
func fillPool(ctx context.Context, tx pgx.Tx, cid, wsID, prefix string, length, capacity int) error {
	if err := randomPoolOK(length, capacity); err != nil {
		return err
	}
	for range 10 { // collisions are skipped by ON CONFLICT
		var have int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM coupon_codes WHERE campaign_id = $1`, cid).Scan(&have); err != nil {
			return err
		}
		if have >= capacity {
			return nil
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO coupon_codes (campaign_id, workspace_id, code)
			SELECT $1, $2, $3 || new_coupon_code($4) FROM generate_series(1, $5)
			ON CONFLICT (campaign_id, code) DO NOTHING`, cid, wsID, prefix, length, capacity-have); err != nil {
			return err
		}
	}
	return errors.New("could not generate enough unique codes")
}

// readJSONMax is readJSON with a larger body limit (code imports).
func readJSONMax(w http.ResponseWriter, r *http.Request, v any, max int64) bool {
	r.Body = http.MaxBytesReader(w, r.Body, max)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			writeErr(w, http.StatusRequestEntityTooLarge, "too_large", "ไฟล์ใหญ่เกินไป")
			return false
		}
		writeErr(w, http.StatusBadRequest, "bad_request", "ข้อมูลไม่ถูกต้อง")
		return false
	}
	return true
}

type poolCode struct {
	Code     string `json:"code"`
	QueueNo  *int64 `json:"queueNo"` // nil = not handed out yet
	Redeemed bool   `json:"redeemed"`
}

// GET /v1/admin/workspaces/{ws}/campaigns/{id}/codes — the pool, for the
// shop's POS (download before the campaign opens) and for checking.
func (s *Server) adminCampaignCodes(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	wsID, id := r.PathValue("ws"), r.PathValue("id")
	var out []poolCode
	err := platform.WithWorkspace(ctx, s.DB, wsID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT p.code, cl.queue_no, cl.redeemed_at IS NOT NULL
			FROM coupon_codes p LEFT JOIN claims cl ON cl.id = p.claim_id
			WHERE p.campaign_id = $1 AND p.workspace_id = $2
			ORDER BY p.id LIMIT $3`, id, wsID, maxPoolCodes)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (poolCode, error) {
			var p poolCode
			return p, row.Scan(&p.Code, &p.QueueNo, &p.Redeemed)
		})
		return err
	})
	if isInvalidInput(err) {
		writeErr(w, http.StatusNotFound, "not_found", "ไม่พบคูปองนี้")
		return
	}
	if err != nil {
		s.internal(w, "list codes", err)
		return
	}
	if out == nil {
		out = []poolCode{}
	}
	writeJSON(w, http.StatusOK, out)
}
