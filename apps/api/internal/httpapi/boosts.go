package httpapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Levels on the Homepage (migration 0028). A free number made admins outbid
// each other, so there are three levels, the top one has few seats, every
// level ends, and whoever set it is shown.
const (
	boostRecommended = 1
	boostPinned      = 2
	maxPinned        = 3  // coupons pinned at a time, and campaigns
	maxBoostDays     = 30 // a level ends at most this long after it is set
)

// boostInfo: a level that is on now; null when there is none.
type boostInfo struct {
	Level int       `json:"level"` // 1 recommended, 2 pinned
	Until time.Time `json:"until"`
	By    string    `json:"by"`
}

func boostOf(level int, until *time.Time, by string) *boostInfo {
	if level == 0 || until == nil || !until.After(time.Now()) {
		return nil
	}
	return &boostInfo{Level: level, Until: *until, By: by}
}

const boostCols = `CASE WHEN boost_until > now() THEN boost ELSE 0 END, boost_until, boost_by`

type boostedItem struct {
	Kind  string `json:"kind"` // coupon | series
	ID    string `json:"id"`   // coupon id, or the campaign's name
	Title string `json:"title"`
	Shop  string `json:"shop,omitempty"`
	WS    string `json:"workspaceId,omitempty"` // coupon
	boostInfo
}

// GET /v1/admin/boosts — what is pushed up now, pinned first.
func (s *Server) adminBoosts(w http.ResponseWriter, r *http.Request) {
	list, err := s.boosted(r.Context(), "")
	if err != nil {
		s.internal(w, "boosts", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": list, "maxPinned": maxPinned, "maxDays": maxBoostDays})
}

// boosted: live coupons and campaigns with a level now; kind "" = both.
func (s *Server) boosted(ctx context.Context, kind string) ([]boostedItem, error) {
	rows, err := s.DB.Query(ctx, `
		SELECT 'coupon', c.id::text, c.title, w.name, c.workspace_id::text, c.boost, c.boost_until, c.boost_by
		FROM campaigns c JOIN workspaces w ON w.id = c.workspace_id
		WHERE`+cardLive+` AND c.boost > 0 AND c.boost_until > now() AND $1 IN ('', 'coupon')
		UNION ALL
		SELECT 'series', i.name, i.name, '', '', i.boost, i.boost_until, i.boost_by FROM series_info i
		WHERE i.boost > 0 AND i.boost_until > now() AND $1 IN ('', 'series')
		ORDER BY 6 DESC, 7`, kind)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (boostedItem, error) {
		var b boostedItem
		return b, r.Scan(&b.Kind, &b.ID, &b.Title, &b.Shop, &b.WS, &b.Level, &b.Until, &b.By)
	})
}

// PUT /v1/admin/boosts {"kind": "coupon"|"series", "id", "workspaceId" (coupon),
// "level": 0|1|2, "until"} — level 0 takes it off.
func (s *Server) adminSetBoost(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Kind        string     `json:"kind"`
		ID          string     `json:"id"`
		WorkspaceID string     `json:"workspaceId"`
		Level       int        `json:"level"`
		Until       *time.Time `json:"until"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	in.ID = strings.TrimSpace(in.ID)
	now := time.Now()
	msg := ""
	switch {
	case in.Kind == "coupon" && (!uuidRe.MatchString(in.ID) || !uuidRe.MatchString(in.WorkspaceID)),
		in.Kind == "series" && in.ID == "",
		in.Kind != "coupon" && in.Kind != "series":
		msg = "ไม่พบคูปองหรือแคมเปญนี้"
	case in.Level < 0 || in.Level > boostPinned:
		msg = "ระดับไม่ถูกต้อง"
	case in.Level > 0 && (in.Until == nil || !in.Until.After(now)):
		msg = "กรุณาเลือกวันสิ้นสุด"
	case in.Level > 0 && in.Until.After(now.AddDate(0, 0, maxBoostDays).Add(time.Hour)):
		msg = fmt.Sprintf("ดันขึ้นได้ไม่เกิน %d วันต่อครั้ง หมดแล้วตั้งใหม่ได้", maxBoostDays)
	}
	if msg != "" {
		writeErr(w, http.StatusBadRequest, "bad_request", msg)
		return
	}
	if in.Level == 0 {
		in.Until = nil
	}
	by := ""
	if in.Level > 0 {
		if a := adminFrom(r); a.ViaToken {
			by = "token"
		} else {
			by = a.Email
		}
	}
	ctx := r.Context()
	var full []boostedItem
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		// One admin at a time, so two cannot take the last seat together.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('home_boost'))`); err != nil {
			return err
		}
		if in.Level == boostPinned {
			list, err := s.boostedTx(ctx, tx, in.Kind)
			if err != nil {
				return err
			}
			for _, b := range list {
				if b.Level == boostPinned && b.ID != in.ID {
					full = append(full, b)
				}
			}
			if len(full) >= maxPinned {
				return errPinsFull
			}
		}
		if in.Kind == "series" {
			var n int
			if err := tx.QueryRow(ctx, `SELECT (SELECT count(*) FROM series_info WHERE name = $1) +
				(SELECT count(*) FROM campaigns c WHERE c.series = $1 AND`+cardLive+`)`, in.ID).Scan(&n); err != nil {
				return err
			}
			if n == 0 {
				return badInput{"ไม่พบแคมเปญนี้"}
			}
			_, err := tx.Exec(ctx, `
				INSERT INTO series_info (name, boost, boost_until, boost_by) VALUES ($1, $2, $3, $4)
				ON CONFLICT (name) DO UPDATE SET boost = $2, boost_until = $3, boost_by = $4, updated_at = now()`,
				in.ID, in.Level, in.Until, by)
			return err
		}
		if _, err := tx.Exec(ctx, "SELECT set_config('app.workspace_id', $1, true)", in.WorkspaceID); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `UPDATE campaigns SET boost = $3, boost_until = $4, boost_by = $5
			WHERE id = $1 AND workspace_id = $2 AND (status = 'open' AND closes_at > now() OR $3 = 0)`,
			in.ID, in.WorkspaceID, in.Level, in.Until, by)
		if err == nil && tag.RowsAffected() == 0 {
			return badInput{"ดันขึ้นได้เฉพาะคูปองที่เผยแพร่แล้วและยังไม่ปิด"}
		}
		return err
	})
	if errors.Is(err, errPinsFull) {
		names := make([]string, len(full))
		for i, b := range full {
			names[i] = fmt.Sprintf("%s (โดย %s ถึง %s)", b.Title, b.By, b.Until.In(thaiTime).Format("2/1 15:04"))
		}
		what := map[string]string{"coupon": "คูปอง", "series": "แคมเปญ"}[in.Kind]
		writeErr(w, http.StatusConflict, "pins_full", fmt.Sprintf("ปักหมุด%sได้พร้อมกัน %d รายการ ตอนนี้เต็มแล้ว: %s · เอาหมุดอันใดอันหนึ่งออกก่อน หรือเลือกระดับ \"แนะนำ\"",
			what, maxPinned, strings.Join(names, ", ")))
		return
	}
	if msg, ok := asBadInput(err); ok {
		writeErr(w, http.StatusBadRequest, "bad_request", msg)
		return
	}
	if err != nil {
		s.internal(w, "set boost", err)
		return
	}
	s.home.forget()
	s.auditAs(r, "home_boost", in.Kind+":"+in.ID, map[string]any{"level": in.Level, "until": in.Until})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

var errPinsFull = errors.New("pins full")

func (s *Server) boostedTx(ctx context.Context, tx pgx.Tx, kind string) ([]boostedItem, error) {
	rows, err := tx.Query(ctx, `
		SELECT c.id::text, c.title, w.name, c.boost, c.boost_until, c.boost_by
		FROM campaigns c JOIN workspaces w ON w.id = c.workspace_id
		WHERE`+cardLive+` AND c.boost > 0 AND c.boost_until > now() AND $1 = 'coupon'
		UNION ALL
		SELECT i.name, i.name, '', i.boost, i.boost_until, i.boost_by FROM series_info i
		WHERE i.boost > 0 AND i.boost_until > now() AND $1 = 'series'`, kind)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (boostedItem, error) {
		b := boostedItem{Kind: kind}
		return b, r.Scan(&b.ID, &b.Title, &b.Shop, &b.Level, &b.Until, &b.By)
	})
}
