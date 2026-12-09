package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

// homeButton: one button of a "choose a category" shelf (category_cards), as
// the console sets it. It leads somewhere inside the app only: LINE allows
// third-party ads in a MINI App through LY Ads alone.
type homeButton struct {
	Label  string       `json:"label"`          // "" = the category's own name (category buttons)
	I18n   translations `json:"i18n,omitempty"` // the label in English and Chinese
	Icon   string       `json:"icon"`           // one of buttonIcons
	Image  string       `json:"image"`          // a picture instead of the icon
	Target string       `json:"target"`         // category | series | coupon | search
	Value  string       `json:"value"`          // the category, campaign name, coupon id or words
}

const (
	maxButtons     = 16
	maxButtonLabel = 30
)

// The hand-drawn icons of the customer's app (apps/liff/src/icons.json) that
// make sense on a button.
var buttonIcons = []string{"food", "drink", "dessert", "beauty", "fashion", "travel", "lifestyle", "other", "gift", "ticket", "pin", "search", "home"}

// defaultButtons: one per category, in the app's order.
func defaultButtons() []homeButton {
	out := make([]homeButton, len(homeCategories))
	for i, c := range homeCategories {
		out[i] = homeButton{Icon: c, Target: "category", Value: c}
	}
	return out
}

// cleanButtons reads the console's list: nil = unchanged, "null" = back to
// one button per category.
func (s *Server) cleanButtons(raw json.RawMessage) (set bool, list []homeButton, msg string) {
	if raw == nil {
		return false, nil, ""
	}
	if string(raw) == "null" {
		return true, nil, ""
	}
	if err := json.Unmarshal(raw, &list); err != nil {
		return false, nil, "ข้อมูลปุ่มไม่ถูกต้อง"
	}
	if len(list) == 0 {
		return false, nil, "ต้องมีอย่างน้อย 1 ปุ่ม"
	}
	if len(list) > maxButtons {
		return false, nil, fmt.Sprintf("ใส่ได้ไม่เกิน %d ปุ่ม", maxButtons)
	}
	for i := range list {
		b := &list[i]
		n := i + 1
		b.Label, b.Value, b.Image = strings.TrimSpace(b.Label), strings.TrimSpace(b.Value), strings.TrimSpace(b.Image)
		switch b.Target {
		case "category":
			if !campaignCategories[b.Value] || b.Value == "" {
				return false, nil, fmt.Sprintf("ปุ่มที่ %d: เลือกหมวดหมู่", n)
			}
		case "series":
			if name, ok := cleanSeries(b.Value); (!ok || name == "") && b.Value != nearKey {
				return false, nil, fmt.Sprintf("ปุ่มที่ %d: เลือกแคมเปญ", n)
			}
		case "coupon":
			if !uuidRe.MatchString(b.Value) {
				return false, nil, fmt.Sprintf("ปุ่มที่ %d: เลือกคูปอง", n)
			}
		case "search":
			if b.Value == "" || utf8.RuneCountInString(b.Value) > 60 {
				return false, nil, fmt.Sprintf("ปุ่มที่ %d: ใส่คำค้นหา ไม่เกิน 60 ตัวอักษร", n)
			}
		default:
			return false, nil, fmt.Sprintf("ปุ่มที่ %d: เลือกว่ากดแล้วไปที่ไหน", n)
		}
		switch {
		case b.Label == "" && b.Target != "category":
			return false, nil, fmt.Sprintf("ปุ่มที่ %d: ใส่ชื่อปุ่ม", n)
		case utf8.RuneCountInString(b.Label) > maxButtonLabel:
			return false, nil, fmt.Sprintf("ปุ่มที่ %d: ชื่อปุ่มยาวได้ไม่เกิน %d ตัวอักษร", n, maxButtonLabel)
		case b.Icon != "" && !slices.Contains(buttonIcons, b.Icon):
			return false, nil, fmt.Sprintf("ปุ่มที่ %d: ไอคอนไม่ถูกต้อง", n)
		case b.Image != "" && !s.validImageURL(b.Image):
			return false, nil, fmt.Sprintf("ปุ่มที่ %d: %s", n, s.imageURLMessage())
		case b.Icon == "" && b.Image == "":
			return false, nil, fmt.Sprintf("ปุ่มที่ %d: เลือกไอคอนหรือใส่รูป", n)
		}
		if msg := s.cleanI18n(b.I18n, maxButtonLabel, 0); msg != "" {
			return false, nil, fmt.Sprintf("ปุ่มที่ %d: %s", n, msg)
		}
	}
	return true, list, ""
}

// liveButtons: the shelf's buttons that lead to something open now. A button
// to a category, campaign or coupon with nothing to claim is left out, as the
// categories were before buttons could be set.
func (s *Server) liveButtons(ctx context.Context, f *homeFeed, list []homeButton, cats []homeCategory) ([]homeButton, error) {
	if list == nil {
		list = defaultButtons()
	}
	var ids []string
	for _, b := range list {
		if b.Target == "coupon" {
			ids = append(ids, b.Value)
		}
	}
	open := map[string]bool{}
	if len(ids) > 0 {
		rows, err := s.DB.Query(ctx, `SELECT c.id::text FROM campaigns c WHERE c.id = ANY($1::uuid[]) AND`+cardLive, ids)
		if err != nil {
			return nil, err
		}
		got, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return nil, err
		}
		for _, id := range got {
			open[id] = true
		}
	}
	out := make([]homeButton, 0, len(list))
	for _, b := range list {
		live := true
		switch b.Target {
		case "category":
			live = slices.ContainsFunc(cats, func(c homeCategory) bool { return c.ID == b.Value })
		case "series":
			live = len(f.series[b.Value]) > 0 || (b.Value == nearKey && f.Near != nil)
		case "coupon":
			live = open[b.Value]
		}
		if live {
			out = append(out, b)
		}
	}
	return out, nil
}

// buttonsIn: the buttons in a language. A copy: the feed is shared.
func buttonsIn(list []homeButton, lang string) []homeButton {
	if list == nil {
		return nil
	}
	out := make([]homeButton, len(list))
	for i, b := range list {
		if b.Label != "" {
			b.Label = b.I18n.title(lang, b.Label)
		}
		b.I18n = nil
		out[i] = b
	}
	return out
}

// jsonOrNull: the list as jsonb text, or SQL NULL for none.
func jsonOrNull(list []homeButton) any {
	if list == nil {
		return nil
	}
	b, _ := json.Marshal(list)
	return string(b)
}
