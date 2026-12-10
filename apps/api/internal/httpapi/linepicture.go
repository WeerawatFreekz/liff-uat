package httpapi

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/images"
)

// copyLinePicture keeps a copy of the customer's LINE picture in our bucket,
// once: the first time they come in through LINE (or the next time, if that
// copy failed). The web app shows the copy; LINE's own address works only
// inside the LINE app. Runs in the background: sign-in does not wait.
func (s *Server) copyLinePicture(userID string) {
	if s.Images == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		// One try per customer a day, however often they open the app.
		if ok, err := s.Redis.SetNX(ctx, "linepic:"+userID, 1, 24*time.Hour).Result(); err != nil || !ok {
			return
		}
		var src, have string
		if err := s.DB.QueryRow(ctx, `SELECT picture_url, line_avatar_url FROM users WHERE id = $1 AND deleted_at IS NULL`, userID).Scan(&src, &have); err != nil {
			return
		}
		if have != "" || !linePictureURL(src) {
			return
		}
		img, err := s.fetchLinePicture(ctx, src)
		if err != nil {
			s.Log.Warn("copy line picture", "err", err)
			return
		}
		if err := s.Images.Put(ctx, img); err != nil {
			s.Log.Warn("store line picture", "err", err)
			return
		}
		if _, err := s.DB.Exec(ctx, `UPDATE users SET line_avatar_url = $2 WHERE id = $1 AND line_avatar_url = ''`,
			userID, s.Images.URL(img.Key)); err != nil {
			s.Log.Warn("save line picture", "err", err)
		}
	}()
}

// linePictureURL: only LINE's picture servers are fetched, over https.
func linePictureURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || (u.Port() != "" && u.Port() != "443") {
		return false
	}
	h := strings.ToLower(u.Hostname())
	return h == "line-scdn.net" || strings.HasSuffix(h, ".line-scdn.net")
}

var linePictureClient = &http.Client{
	Timeout: 10 * time.Second,
	// A redirect could lead anywhere: not followed.
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func (s *Server) fetchLinePicture(ctx context.Context, src string) (images.Image, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, src, nil)
	if err != nil {
		return images.Image{}, err
	}
	resp, err := linePictureClient.Do(req)
	if err != nil {
		return images.Image{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return images.Image{}, fmt.Errorf("line picture: %s", resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, images.MaxBytes+1))
	if err != nil {
		return images.Image{}, err
	}
	return images.ProcessAvatar(data)
}
