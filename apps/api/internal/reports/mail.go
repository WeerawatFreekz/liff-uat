package reports

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// Resend sends email with the Resend API (resend.com). Off when Key is empty.
type Resend struct {
	Key, From string
	URL       string // https://api.resend.com
	Client    *http.Client
}

var ErrNoMail = errors.New("ยังไม่ได้ตั้งค่าการส่งอีเมล (RESEND_API_KEY และ REPORT_FROM ใน .env)")

func (m *Resend) Ready() bool { return m != nil && m.Key != "" && m.From != "" }

// Send sends one email to one address, so recipients don't see each other.
func (m *Resend) Send(ctx context.Context, to, subject, html, text string) error {
	if !m.Ready() {
		return ErrNoMail
	}
	body, _ := json.Marshal(map[string]any{"from": m.From, "to": []string{to}, "subject": subject, "html": html, "text": text})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(m.URL, "/")+"/emails", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+m.Key)
	req.Header.Set("Content-Type", "application/json")
	res, err := m.Client.Do(req)
	if err != nil {
		return fmt.Errorf("ส่งอีเมลไม่สำเร็จ: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode/100 != 2 {
		var e struct {
			Message string `json:"message"`
		}
		raw, _ := io.ReadAll(io.LimitReader(res.Body, 4096))
		_ = json.Unmarshal(raw, &e)
		return fmt.Errorf("Resend ตอบ %d: %s", res.StatusCode, e.Message)
	}
	return nil
}
