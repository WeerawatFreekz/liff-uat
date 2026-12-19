package images

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Store writes images to an R2 bucket through the S3 API (AWS Signature V4)
// and knows the public address they are served from.
type Store struct {
	Endpoint  string // https://<account id>.r2.cloudflarestorage.com
	Bucket    string
	AccessKey string
	SecretKey string
	PublicURL string // https://img.example.com (custom domain of the bucket)
	Client    *http.Client
	now       func() time.Time
}

// URL is where a stored key is served from.
func (s *Store) URL(key string) string { return strings.TrimRight(s.PublicURL, "/") + "/" + key }

// Owns reports whether u points at an image served from our bucket.
func (s *Store) Owns(u string) bool {
	return s != nil && strings.HasPrefix(u, strings.TrimRight(s.PublicURL, "/")+"/"+Prefix)
}

// Put uploads one processed image. Keys are content addresses, so the file
// never changes and browsers and Cloudflare may keep it for a year.
//
// The small copy goes first: a picture that is there has one.
func (s *Store) Put(ctx context.Context, img Image) error {
	if img.Small != nil {
		if err := s.Put(ctx, *img.Small); err != nil {
			return err
		}
	}
	u, err := url.Parse(strings.TrimRight(s.Endpoint, "/") + "/" + s.Bucket + "/" + img.Key)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, u.String(), bytes.NewReader(img.Data))
	if err != nil {
		return err
	}
	req.ContentLength = int64(len(img.Data))
	req.Header.Set("Content-Type", img.ContentType)
	req.Header.Set("Cache-Control", "public, max-age=31536000, immutable")
	s.sign(req, img.Data)

	client := s.Client
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("r2 put: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("r2 put: %s: %s", resp.Status, strings.TrimSpace(string(msg)))
	}
	return nil
}

// Get fetches one of our pictures by its public address.
func (s *Store) Get(ctx context.Context, u string) ([]byte, error) {
	if !s.Owns(u) {
		return nil, fmt.Errorf("not our picture: %s", u)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	client := s.Client
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("get picture: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("get picture: %s", resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, MaxBytes+1))
	if err == nil && len(data) > MaxBytes {
		err = ErrTooLarge
	}
	return data, err
}

// Prefix holds the pictures of coupons, banners and shops.
const Prefix = "i/"

// List returns the keys in the bucket that start with prefix.
func (s *Store) List(ctx context.Context, prefix string) ([]string, error) {
	client := s.Client
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	var keys []string
	next := ""
	for {
		q := url.Values{"list-type": {"2"}, "prefix": {prefix}}
		if next != "" {
			q.Set("continuation-token", next)
		}
		// The signature wants spaces as %20, not "+".
		u := strings.TrimRight(s.Endpoint, "/") + "/" + s.Bucket + "?" + strings.ReplaceAll(q.Encode(), "+", "%20")
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return nil, err
		}
		// Signed like Put: the same headers, an empty body.
		req.Header.Set("Content-Type", "application/octet-stream")
		req.Header.Set("Cache-Control", "no-store")
		s.sign(req, nil)
		resp, err := client.Do(req)
		if err != nil {
			return nil, fmt.Errorf("r2 list: %w", err)
		}
		body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		resp.Body.Close()
		if err != nil {
			return nil, fmt.Errorf("r2 list: %w", err)
		}
		if resp.StatusCode/100 != 2 {
			return nil, fmt.Errorf("r2 list: %s: %s", resp.Status, strings.TrimSpace(string(body[:min(len(body), 512)])))
		}
		var page struct {
			Keys []string `xml:"Contents>Key"`
			Next string   `xml:"NextContinuationToken"`
		}
		if err := xml.Unmarshal(body, &page); err != nil {
			return nil, fmt.Errorf("r2 list: %w", err)
		}
		keys = append(keys, page.Keys...)
		if page.Next == "" {
			return keys, nil
		}
		next = page.Next
	}
}

// AvatarPrefix holds customers' own pictures, apart from the console's
// pictures (i/), so they can be deleted without touching a coupon's.
const AvatarPrefix = "a/"

// OwnsAvatar reports whether u is a customer picture in our bucket.
func (s *Store) OwnsAvatar(u string) bool {
	return s != nil && strings.HasPrefix(u, strings.TrimRight(s.PublicURL, "/")+"/"+AvatarPrefix)
}

// Delete removes one stored key. A key that is not there is not an error.
func (s *Store) Delete(ctx context.Context, key string) error {
	u, err := url.Parse(strings.TrimRight(s.Endpoint, "/") + "/" + s.Bucket + "/" + key)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, u.String(), nil)
	if err != nil {
		return err
	}
	// Signed like Put: the same headers, an empty body.
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("Cache-Control", "no-store")
	s.sign(req, nil)
	client := s.Client
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("r2 delete: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 && resp.StatusCode != http.StatusNotFound {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("r2 delete: %s: %s", resp.Status, strings.TrimSpace(string(msg)))
	}
	return nil
}

// sign adds an AWS Signature Version 4 header (region "auto", service "s3"),
// which R2 requires for its S3 API.
func (s *Store) sign(req *http.Request, body []byte) {
	now := time.Now
	if s.now != nil {
		now = s.now
	}
	t := now().UTC()
	amzDate := t.Format("20060102T150405Z")
	day := t.Format("20060102")
	payload := sha256Hex(body)
	req.Header.Set("X-Amz-Date", amzDate)
	req.Header.Set("X-Amz-Content-Sha256", payload)

	names := []string{"cache-control", "content-type", "host", "x-amz-content-sha256", "x-amz-date"}
	var canonHeaders strings.Builder
	for _, n := range names {
		v := req.Header.Get(n)
		if n == "host" {
			v = req.URL.Host
		}
		canonHeaders.WriteString(n + ":" + strings.TrimSpace(v) + "\n")
	}
	signed := strings.Join(names, ";")
	canonical := strings.Join([]string{
		req.Method, req.URL.EscapedPath(), req.URL.RawQuery,
		canonHeaders.String(), signed, payload,
	}, "\n")
	scope := day + "/auto/s3/aws4_request"
	toSign := "AWS4-HMAC-SHA256\n" + amzDate + "\n" + scope + "\n" + sha256Hex([]byte(canonical))

	key := hmacSHA256([]byte("AWS4"+s.SecretKey), day)
	key = hmacSHA256(key, "auto")
	key = hmacSHA256(key, "s3")
	key = hmacSHA256(key, "aws4_request")
	sig := hex.EncodeToString(hmacSHA256(key, toSign))
	req.Header.Set("Authorization", "AWS4-HMAC-SHA256 Credential="+s.AccessKey+"/"+scope+
		", SignedHeaders="+signed+", Signature="+sig)
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func hmacSHA256(key []byte, data string) []byte {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(data))
	return m.Sum(nil)
}
