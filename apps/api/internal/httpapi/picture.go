package httpapi

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/images"
)

// picturesPerDay: uploads of their own picture per customer per day, so
// the bucket is not a free store.
const picturesPerDay = 10

// POST /v1/me/picture {"data": "<base64 of the picture>"}
//
// Their own picture, shown instead of the LINE one (or the default). It is
// decoded and encoded again like the console's pictures, at most 512 px.
func (s *Server) savePicture(w http.ResponseWriter, r *http.Request) {
	if s.Images == nil {
		writeErr(w, http.StatusServiceUnavailable, "uploads_off", "ยังเปลี่ยนรูปไม่ได้ในตอนนี้")
		return
	}
	sess, _ := sessionFrom(r)
	var in struct {
		Data string `json:"data"`
	}
	if !readJSONMax(w, r, &in, int64(base64.StdEncoding.EncodedLen(images.MaxBytes)+1024)) {
		return
	}
	ctx := r.Context()
	if !s.allow(ctx, "rl:pic:"+sess.UserID, picturesPerDay, 24*time.Hour) {
		writeErr(w, http.StatusTooManyRequests, "rate_limited", "เปลี่ยนรูปบ่อยเกินไป ลองใหม่พรุ่งนี้")
		return
	}
	raw, err := base64.StdEncoding.DecodeString(in.Data)
	if err != nil || len(raw) == 0 {
		writeErr(w, http.StatusBadRequest, "bad_request", "ข้อมูลไม่ถูกต้อง")
		return
	}
	img, err := images.ProcessAvatar(raw)
	switch {
	case errors.Is(err, images.ErrTooLarge):
		writeErr(w, http.StatusRequestEntityTooLarge, "too_large", "รูปใหญ่เกินไป")
		return
	case errors.Is(err, images.ErrNotImage):
		writeErr(w, http.StatusBadRequest, "not_image", "รองรับเฉพาะไฟล์ JPG, PNG, GIF หรือ WebP")
		return
	case err != nil:
		s.internal(w, "process picture", err)
		return
	}
	if err := s.Images.Put(ctx, img); err != nil {
		s.Log.Error("store picture", "err", err)
		writeErr(w, http.StatusBadGateway, "store_failed", "อัปโหลดรูปไม่สำเร็จ ลองใหม่อีกครั้ง")
		return
	}
	s.setAvatar(w, r, sess.UserID, s.Images.URL(img.Key))
}

// DELETE /v1/me/picture: back to the LINE picture, or the default.
func (s *Server) removePicture(w http.ResponseWriter, r *http.Request) {
	sess, _ := sessionFrom(r)
	s.setAvatar(w, r, sess.UserID, "")
}

func (s *Server) setAvatar(w http.ResponseWriter, r *http.Request, userID, url string) {
	ctx := r.Context()
	var old string
	err := s.DB.QueryRow(ctx, `
		WITH o AS (SELECT avatar_url FROM users WHERE id = $1)
		UPDATE users SET avatar_url = $2 WHERE id = $1 RETURNING (SELECT avatar_url FROM o)`, userID, url).Scan(&old)
	if err != nil {
		s.internal(w, "save picture", err)
		return
	}
	if old != url {
		s.dropAvatar(ctx, old)
	}
	u, _, err := s.loadUser(ctx, userID, true)
	if err != nil {
		s.internal(w, "load user", err)
		return
	}
	writeJSON(w, http.StatusOK, u)
}

// dropAvatar deletes a customer picture from the bucket once no wallet uses
// it (keys are content addresses: two people may upload the same picture).
func (s *Server) dropAvatar(ctx context.Context, url string) {
	if url == "" || !s.Images.OwnsAvatar(url) {
		return
	}
	var used bool
	if err := s.DB.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM users WHERE avatar_url = $1 OR line_avatar_url = $1)`, url).Scan(&used); err != nil || used {
		return
	}
	key := strings.TrimPrefix(url, strings.TrimRight(s.Images.PublicURL, "/")+"/")
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
	defer cancel()
	if err := s.Images.Delete(ctx, key); err != nil {
		s.Log.Warn("delete picture", "err", err)
	}
}
