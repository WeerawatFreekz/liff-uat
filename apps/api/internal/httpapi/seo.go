package httpapi

// The head of the customers' app on the web: title, description and picture
// for search engines and link previews. Those do not run our scripts, so the
// web container puts it into the page itself (infra/web/nginx.conf, /_seo).

import (
	"bytes"
	"context"
	"html/template"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

type seoSettings struct {
	Title              string `json:"title"`
	Description        string `json:"description"`
	ImageURL           string `json:"imageUrl"`           // "" = the app's own picture
	Indexed            bool   `json:"indexed"`            // search engines may list the site
	GoogleVerification string `json:"googleVerification"` // the code in Search Console's HTML tag
}

type seoView struct {
	seoSettings
	SiteURL   string    `json:"siteUrl"` // https://app.sluxpop.com
	UpdatedBy string    `json:"updatedBy"`
	UpdatedAt time.Time `json:"updatedAt"`

	// For a link to one coupon (share.go).
	Page     string `json:"-"` // "/?c=<id>"; "" = the first page
	ImageAlt string `json:"-"`
}

func (s *Server) loadSEO(ctx context.Context) (seoView, error) {
	v := seoView{SiteURL: s.WebURL}
	err := s.DB.QueryRow(ctx, `SELECT title, description, image_url, indexed, google_verification, updated_by, updated_at FROM seo_settings`).
		Scan(&v.Title, &v.Description, &v.ImageURL, &v.Indexed, &v.GoogleVerification, &v.UpdatedBy, &v.UpdatedAt)
	return v, err
}

// The page has one address in search results, whatever the link carried (?c=, ?s=).
// og:url is the link itself: Facebook reads that address instead of the one sent.
var seoHead = template.Must(template.New("seo").Parse(`<title>{{.Title}}</title>
<meta name="description" content="{{.Description}}">
{{if not .Indexed}}<meta name="robots" content="noindex">
{{end}}{{with .GoogleVerification}}<meta name="google-site-verification" content="{{.}}">
{{end}}<link rel="canonical" href="{{.SiteURL}}/">
<meta property="og:type" content="website">
<meta property="og:site_name" content="SLUXPOP">
<meta property="og:locale" content="th_TH">
<meta property="og:title" content="{{.Title}}">
<meta property="og:description" content="{{.Description}}">
<meta property="og:url" content="{{.SiteURL}}{{or .Page "/"}}">
<meta property="og:image" content="{{if .ImageURL}}{{.ImageURL}}{{else}}{{.SiteURL}}/og.png{{end}}">
{{with .ImageAlt}}<meta property="og:image:width" content="1200">
<meta property="og:image:height" content="630">
<meta property="og:image:alt" content="{{.}}">
{{end}}<meta name="twitter:card" content="summary_large_image">
`))

// GET /v1/seo/head?c=<coupon>, ?q=<code> or ?s=<name of a shop's link> — a piece of HTML, not JSON.
func (s *Server) seoHeadHTML(w http.ResponseWriter, r *http.Request) {
	v, err := s.loadSEO(r.Context())
	if err != nil {
		s.internal(w, "seo head", err) // the page keeps its built-in title
		return
	}
	s.couponHead(r.Context(), &v, r.URL.Query().Get("c"))
	s.shopHead(r.Context(), &v, r.URL.Query().Get)
	var b bytes.Buffer
	if err := seoHead.Execute(&b, v); err != nil {
		s.internal(w, "seo head", err)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(b.Bytes())
}

// GET /v1/admin/seo
func (s *Server) adminSEO(w http.ResponseWriter, r *http.Request) {
	v, err := s.loadSEO(r.Context())
	if err != nil {
		s.internal(w, "seo settings", err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

var (
	googleTagRe  = regexp.MustCompile(`content\s*=\s*["']([^"']+)["']`)
	googleCodeRe = regexp.MustCompile(`^[A-Za-z0-9_=-]{10,100}$`)
)

// clean tidies the settings and says what is wrong, in Thai, or "".
func (in *seoSettings) clean() string {
	in.Title, in.Description = oneLine(in.Title), oneLine(in.Description)
	in.ImageURL, in.GoogleVerification = strings.TrimSpace(in.ImageURL), strings.TrimSpace(in.GoogleVerification)
	if m := googleTagRe.FindStringSubmatch(in.GoogleVerification); m != nil {
		in.GoogleVerification = m[1] // the whole tag was pasted
	}
	switch {
	case in.Title == "" || utf8.RuneCountInString(in.Title) > 100:
		return "กรุณาใส่ชื่อเว็บ ไม่เกิน 100 ตัวอักษร"
	case in.Description == "" || utf8.RuneCountInString(in.Description) > 300:
		return "กรุณาใส่คำอธิบาย ไม่เกิน 300 ตัวอักษร"
	case in.GoogleVerification != "" && !googleCodeRe.MatchString(in.GoogleVerification):
		return "รหัสยืนยันของ Google ไม่ถูกต้อง"
	}
	return ""
}

// PUT /v1/admin/seo
func (s *Server) adminSaveSEO(w http.ResponseWriter, r *http.Request) {
	var in seoSettings
	if !readJSON(w, r, &in) {
		return
	}
	msg := in.clean()
	if msg == "" && in.ImageURL != "" && !s.validImageURL(in.ImageURL) {
		msg = s.imageURLMessage()
	}
	if msg != "" {
		writeErr(w, http.StatusBadRequest, "bad_request", msg)
		return
	}
	if _, err := s.DB.Exec(r.Context(), `UPDATE seo_settings SET title = $1, description = $2, image_url = $3, indexed = $4,
		google_verification = $5, updated_by = $6, updated_at = now()`,
		in.Title, in.Description, in.ImageURL, in.Indexed, in.GoogleVerification, actorOf(r)); err != nil {
		s.internal(w, "save seo settings", err)
		return
	}
	s.auditAs(r, "seo_settings", "", map[string]any{"title": in.Title, "description": in.Description, "imageUrl": in.ImageURL,
		"indexed": in.Indexed, "googleVerification": in.GoogleVerification})
	s.adminSEO(w, r)
}
