package httpapi

import (
	"encoding/base64"
	"errors"
	"net/http"
	"net/url"
	"time"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/images"
	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/perm"
)

// uploads: pictures being received at once. Each can hold 20 MB before it is
// even opened, and the API's container is small.
var uploads = make(chan struct{}, 3)

var uploadWait = 10 * time.Second

// upload lets a few pictures in at a time; the others wait a moment.
func (s *Server) upload(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		t := time.NewTimer(uploadWait)
		defer t.Stop()
		select {
		case uploads <- struct{}{}:
			defer func() { <-uploads }()
			next(w, r)
		case <-t.C:
			writeErr(w, http.StatusServiceUnavailable, "busy", "มีคนอัปโหลดรูปพร้อมกันหลายคน กรุณาลองใหม่อีกครั้ง")
		case <-r.Context().Done():
		}
	}
}

// pictureForms: who has a form with a picture in it (coupons, the first page,
// the app's texts and SEO, a shop's page). Nobody else needs to fill the bucket.
var pictureForms = []perm.Perm{perm.CampaignsEdit, perm.HomeEdit, perm.ContentEdit, perm.ShopsEdit}

// POST /v1/admin/images  {"data": "<base64 of the picture>"}
//
// JSON (not multipart) so the admin cookie's CSRF rule stays the same for
// every change. The picture is decoded and encoded again before it is
// stored, so nothing but its pixels reaches the bucket.
func (s *Server) adminUploadImage(w http.ResponseWriter, r *http.Request) {
	if s.Images == nil {
		writeErr(w, http.StatusServiceUnavailable, "uploads_off", "ยังไม่ได้ตั้งค่าที่เก็บรูป ใส่ลิงก์รูปแทน")
		return
	}
	var in struct {
		Data string `json:"data"`
	}
	if !readJSONMax(w, r, &in, int64(base64.StdEncoding.EncodedLen(images.MaxBytes)+1024)) {
		return
	}
	raw, err := base64.StdEncoding.DecodeString(in.Data)
	if err != nil || len(raw) == 0 {
		writeErr(w, http.StatusBadRequest, "bad_request", "ข้อมูลไม่ถูกต้อง")
		return
	}
	img, err := images.Process(raw)
	switch {
	case errors.Is(err, images.ErrTooLarge):
		writeErr(w, http.StatusRequestEntityTooLarge, "too_large", "รูปใหญ่เกินไป ลองย่อรูปแล้วอัปโหลดใหม่")
		return
	case errors.Is(err, images.ErrNotImage):
		writeErr(w, http.StatusBadRequest, "not_image", "รองรับเฉพาะไฟล์ JPG, PNG, GIF หรือ WebP")
		return
	case err != nil:
		s.internal(w, "process image", err)
		return
	}
	if err := s.Images.Put(r.Context(), img); err != nil {
		s.Log.Error("store image", "err", err)
		writeErr(w, http.StatusBadGateway, "store_failed", "อัปโหลดรูปไม่สำเร็จ ลองใหม่อีกครั้ง")
		return
	}
	u := s.Images.URL(img.Key)
	s.auditAs(r, "image_upload", img.Key, map[string]any{"bytes": len(img.Data), "width": img.Width, "height": img.Height})
	writeJSON(w, http.StatusOK, map[string]any{"url": u, "width": img.Width, "height": img.Height})
}

// imageURLMessage explains a rejected image link.
func (s *Server) imageURLMessage() string {
	if s.Images != nil {
		return "กรุณาอัปโหลดรูป (รับเฉพาะรูปที่อัปโหลดผ่านหน้านี้)"
	}
	return "ลิงก์รูปต้องขึ้นต้นด้วย https://"
}

// validImageURL: empty (no picture), or an https link. Once uploads are set
// up, only pictures from our own bucket, so every image the LIFF app shows
// has been cleaned and the CSP can allow just that one domain.
func (s *Server) validImageURL(u string) bool {
	if u == "" {
		return true
	}
	if s.Images != nil {
		return s.Images.Owns(u)
	}
	p, err := url.Parse(u)
	return err == nil && p.Scheme == "https" && p.Host != ""
}
