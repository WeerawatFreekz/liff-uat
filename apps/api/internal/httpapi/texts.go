package httpapi

// The app's own texts in three languages (package apptexts). What admins change
// here, one by one or from the translators' Excel file, customers read without
// a new version of the app.

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/apptexts"
)

const (
	textsTTL     = 15 * time.Second
	maxTextsFile = 4 << 20
)

// textsCache: the app asks for these each time it is opened.
type textsCache struct {
	mu   sync.Mutex
	list apptexts.Changes
	at   time.Time
}

func (c *textsCache) forget() {
	c.mu.Lock()
	c.list = nil
	c.mu.Unlock()
}

func (s *Server) loadTexts(ctx context.Context) (apptexts.Changes, error) {
	rows, err := s.DB.Query(ctx, `SELECT lang, thai, text FROM app_texts`)
	if err != nil {
		return nil, err
	}
	out := apptexts.NewChanges()
	var lang, thai, text string
	_, err = pgx.ForEachRow(rows, []any{&lang, &thai, &text}, func() error {
		// A text the app no longer has stays in the table, unused.
		if t, ok := apptexts.Find(thai); ok && t.Thai == thai && out[lang] != nil {
			out[lang][thai] = text
		}
		return nil
	})
	return out, err
}

// GET /v1/texts/{lang}: what differs from the texts the app was built with.
func (s *Server) appTexts(w http.ResponseWriter, r *http.Request) {
	lang := r.PathValue("lang")
	if apptexts.LangName[lang] == "" {
		writeErr(w, http.StatusNotFound, "not_found", "ไม่รู้จักภาษานี้")
		return
	}
	c := &s.texts
	c.mu.Lock()
	defer c.mu.Unlock() // the others wait for one query
	if c.list == nil || time.Since(c.at) > textsTTL {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 3*time.Second)
		defer cancel()
		list, err := s.loadTexts(ctx)
		if err != nil && c.list == nil {
			s.internal(w, "app texts", err)
			return
		}
		if err != nil {
			s.Log.Error("app texts", "err", err) // the ones from before will do
		} else {
			c.list = list
		}
		c.at = time.Now()
	}
	w.Header().Set("Cache-Control", "no-cache")
	writeJSON(w, http.StatusOK, c.list[lang])
}

type adminText struct {
	Thai    string            `json:"thai"`
	Section string            `json:"section"`
	Note    string            `json:"note"`
	Legal   bool              `json:"legal"`
	Ours    map[string]string `json:"ours"`    // by language: what the app was built with
	Changed map[string]string `json:"changed"` // by language: shown instead
}

// GET /v1/admin/texts
func (s *Server) adminTexts(w http.ResponseWriter, r *http.Request) {
	now, err := s.loadTexts(r.Context())
	if err != nil {
		s.internal(w, "texts", err)
		return
	}
	out := []adminText{}
	for _, sec := range apptexts.Sections {
		for _, t := range sec.Texts {
			a := adminText{Thai: t.Thai, Section: sec.Name, Note: t.Note, Legal: t.Legal, Ours: map[string]string{}, Changed: map[string]string{}}
			for _, l := range apptexts.Langs {
				a.Ours[l] = t.In(l)
				if c := now[l][t.Thai]; c != "" {
					a.Changed[l] = c
				}
			}
			out = append(out, a)
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// saveTexts writes texts by language, then by Thai text. "" or our own text
// takes a change back.
func (s *Server) saveTexts(ctx context.Context, set apptexts.Changes) error {
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		for lang, list := range set {
			for thai, text := range list {
				var err error
				if t, _ := apptexts.Find(thai); text == "" || text == t.In(lang) {
					_, err = tx.Exec(ctx, `DELETE FROM app_texts WHERE lang = $1 AND thai = $2`, lang, thai)
				} else {
					_, err = tx.Exec(ctx, `INSERT INTO app_texts (lang, thai, text) VALUES ($1, $2, $3)
						ON CONFLICT (lang, thai) DO UPDATE SET text = EXCLUDED.text, updated_at = now()`, lang, thai, text)
				}
				if err != nil {
					return err
				}
			}
		}
		return nil
	})
	s.texts.forget()
	return err
}

// PUT /v1/admin/texts {thai, th, en, zh}: one text, named by our Thai. A
// language left out stays as it is; "" = back to ours.
func (s *Server) adminSaveText(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Thai string  `json:"thai"`
		Th   *string `json:"th"`
		En   *string `json:"en"`
		Zh   *string `json:"zh"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	t, ok := apptexts.Find(in.Thai)
	if !ok {
		writeErr(w, http.StatusNotFound, "not_found", "ไม่พบข้อความนี้ในแอป")
		return
	}
	set, saved := apptexts.Changes{}, map[string]any{}
	for i, v := range []*string{in.Th, in.En, in.Zh} { // as in Langs
		if v == nil {
			continue
		}
		l, text := apptexts.Langs[i], strings.TrimSpace(*v)
		if text != "" {
			if bad := apptexts.Check(t, l, text); bad != "" {
				writeErr(w, http.StatusBadRequest, "bad_request", "ภาษา"+apptexts.LangName[l]+": "+bad)
				return
			}
		}
		set[l] = map[string]string{t.Thai: text}
		saved[l] = text
	}
	if err := s.saveTexts(r.Context(), set); err != nil {
		s.internal(w, "save text", err)
		return
	}
	s.auditAs(r, "text_save", t.Thai, saved)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// GET /v1/admin/texts/export: the Excel file for translators.
func (s *Server) adminExportTexts(w http.ResponseWriter, r *http.Request) {
	now, err := s.loadTexts(r.Context())
	var buf bytes.Buffer
	if err == nil {
		err = apptexts.Write(&buf, now)
	}
	if err != nil {
		s.internal(w, "export texts", err)
		return
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="app-translations.xlsx"`)
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(buf.Bytes())
}

type textChange struct {
	Where string `json:"where"` // sheet and row
	Thai  string `json:"thai"`
	Lang  string `json:"lang"`
	Was   string `json:"was"`
	Text  string `json:"text"`
	Error string `json:"error"` // why it is left out
	Long  bool   `json:"long"`  // may not fit
	Legal bool   `json:"legal"`
}

type textComment struct {
	Where string `json:"where"`
	Thai  string `json:"thai"`
	Text  string `json:"text"`
}

type textsReport struct {
	DryRun   bool          `json:"dryRun"`
	Ready    int           `json:"ready"` // saved, or would be
	Same     int           `json:"same"`  // filled in, but what customers read already
	Changes  []textChange  `json:"changes"`
	Comments []textComment `json:"comments"`
}

// readTexts compares a file with what customers read now. Rows stand on their
// own, so a wrong one is left out and the rest can go in.
func readTexts(rows []apptexts.Row, now apptexts.Changes) (textsReport, apptexts.Changes) {
	rep := textsReport{Changes: []textChange{}, Comments: []textComment{}}
	set := apptexts.NewChanges()
	for _, row := range rows {
		where := row.Sheet + " แถว " + strconv.Itoa(row.Line)
		if row.Comment != "" {
			rep.Comments = append(rep.Comments, textComment{where, row.Thai, row.Comment})
		}
		t, ok := apptexts.Find(row.Thai)
		for _, l := range apptexts.Langs {
			text := row.New[l]
			if text == "" {
				continue
			}
			c := textChange{Where: where, Thai: row.Thai, Lang: l, Text: text, Legal: t.Legal}
			before, twice := set[l][t.Thai]
			if ok {
				c.Was = now.In(l, t)
				c.Error = apptexts.Check(t, l, text)
			} else {
				c.Error = "ไม่พบข้อความนี้ในแอป ช่อง ไทย (ต้นฉบับ) อาจถูกแก้ในไฟล์ หรือแอปเปลี่ยนไปแล้ว"
			}
			if c.Error == "" && twice {
				if before == text {
					continue
				}
				c.Error = "ข้อความนี้ถูกแก้เป็นอย่างอื่นในไฟล์แล้ว ใช้อันแรก"
			}
			if c.Error == "" {
				if text == c.Was {
					rep.Same++
					continue
				}
				c.Long = apptexts.TooLong(t.In(l), text)
				set[l][t.Thai] = text
				rep.Ready++
			}
			rep.Changes = append(rep.Changes, c)
		}
	}
	return rep, set
}

// POST /v1/admin/texts/import {dryRun, data}: data is the Excel file in base64.
func (s *Server) adminImportTexts(w http.ResponseWriter, r *http.Request) {
	var in struct {
		DryRun bool   `json:"dryRun"`
		Data   string `json:"data"`
	}
	if !readJSONMax(w, r, &in, int64(base64.StdEncoding.EncodedLen(maxTextsFile)+1024)) {
		return
	}
	file, err := base64.StdEncoding.DecodeString(in.Data)
	if err != nil || len(file) == 0 {
		writeErr(w, http.StatusBadRequest, "bad_request", "ข้อมูลไม่ถูกต้อง")
		return
	}
	rows, err := apptexts.Read(bytes.NewReader(file))
	if errors.Is(err, apptexts.ErrNoTable) {
		writeErr(w, http.StatusBadRequest, "no_table", "ไม่พบตารางข้อความในไฟล์ ใช้ไฟล์ที่ Export จากหน้านี้ และอย่าแก้หัวตาราง")
		return
	}
	if err != nil {
		writeErr(w, http.StatusBadRequest, "not_excel", "เปิดไฟล์ไม่ได้ ต้องเป็น Excel (.xlsx) ที่ไม่ได้ใส่รหัสผ่าน")
		return
	}
	now, err := s.loadTexts(r.Context())
	if err != nil {
		s.internal(w, "import texts", err)
		return
	}
	rep, set := readTexts(rows, now)
	rep.DryRun = in.DryRun
	if !in.DryRun && rep.Ready > 0 {
		if err := s.saveTexts(r.Context(), set); err != nil {
			s.internal(w, "import texts", err)
			return
		}
		s.auditAs(r, "texts_import", "", map[string]any{"changes": set})
	}
	writeJSON(w, http.StatusOK, rep)
}
