package phone

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// ThaiBulkSMS has two products, each with its own key and secret:
//
//   - OTP Manager (otp-manager.thaibulksms.com, "App Key / App Secret"):
//     ThaiBulkSMS creates the PIN, sends the SMS and checks the PIN.
//     The platform keeps only the token it hands back.
//   - SMS API (Basic auth, "API Key / API Secret"): the platform creates
//     the code and ThaiBulkSMS only delivers the text.
//
// Request shapes follow ThaiBulkSMS's own client, github.com/thaibulksms/tbs.

var ErrWrongCode = errors.New("wrong otp code")

// Remote is an OTP service that creates and checks the code itself.
type Remote interface {
	// ref is the short reference printed in the SMS (shown in the app so the
	// user can match the message); it may be empty.
	Request(ctx context.Context, e164 string) (token, ref string, err error)
	Verify(ctx context.Context, token, code string) error // ErrWrongCode when it does not match
}

const (
	tbsOTPBase = "https://otp.thaibulksms.com/v2/otp"
	tbsSMSURL  = "https://api-v2.thaibulksms.com/sms"
)

var tbsClient = &http.Client{Timeout: 10 * time.Second}

type ThaiBulkOTP struct {
	Key, Secret string
	Base        string // tests only; default tbsOTPBase
}

func (t ThaiBulkOTP) base() string {
	if t.Base != "" {
		return t.Base
	}
	return tbsOTPBase
}

func (t ThaiBulkOTP) post(ctx context.Context, path string, body map[string]string) (int, map[string]any, error) {
	body["key"], body["secret"] = t.Key, t.Secret
	raw, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, t.base()+path, bytes.NewReader(raw))
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := tbsClient.Do(req)
	if err != nil {
		return 0, nil, fmt.Errorf("thaibulksms otp: %w", err)
	}
	defer resp.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&out)
	return resp.StatusCode, out, nil
}

func (t ThaiBulkOTP) Request(ctx context.Context, e164 string) (string, string, error) {
	code, out, err := t.post(ctx, "/request", map[string]string{"msisdn": e164})
	if err != nil {
		return "", "", err
	}
	token, _ := out["token"].(string)
	if code/100 != 2 || token == "" {
		return "", "", fmt.Errorf("thaibulksms otp request: HTTP %d %s", code, summarize(out))
	}
	var ref string
	for _, k := range []string{"refno", "ref_no", "ref"} {
		if v, ok := out[k].(string); ok && v != "" {
			ref = v
			break
		}
	}
	return token, ref, nil
}

// Verify accepts the PIN when ThaiBulkSMS answers 2xx with a success status.
// Their docs and their own client disagree on the word ("success" vs
// "verified"), so both count. Anything else is a wrong code, and the error
// carries the provider's answer (never the PIN or token) for the log.
func (t ThaiBulkOTP) Verify(ctx context.Context, token, pin string) error {
	code, out, err := t.post(ctx, "/verify", map[string]string{"token": token, "pin": pin})
	if err != nil {
		return err
	}
	st, _ := out["status"].(string)
	if code/100 == 2 && (strings.EqualFold(st, "success") || strings.EqualFold(st, "verified")) {
		return nil
	}
	if code/100 == 2 || code/100 == 4 {
		return fmt.Errorf("%w: HTTP %d %s", ErrWrongCode, code, summarize(out))
	}
	return fmt.Errorf("thaibulksms otp verify: HTTP %d %s", code, summarize(out))
}

// ThaiBulkSMS sends a plain SMS through the SMS API.
type ThaiBulkSMS struct {
	Key, Secret, Sender string
}

func (t ThaiBulkSMS) Send(ctx context.Context, e164, message string) error {
	form := url.Values{"msisdn": {e164}, "message": {message}, "sender": {t.Sender}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, tbsSMSURL, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.SetBasicAuth(t.Key, t.Secret)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	resp, err := tbsClient.Do(req)
	if err != nil {
		return fmt.Errorf("thaibulksms sms: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		var out map[string]any
		_ = json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&out)
		return fmt.Errorf("thaibulksms sms: HTTP %d %s", resp.StatusCode, summarize(out))
	}
	return nil
}

// summarize keeps provider error text for the log without echoing anything
// that could be a token.
func summarize(m map[string]any) string {
	var parts []string
	for _, k := range []string{"status", "code", "error", "message", "errors"} {
		if v, ok := m[k]; ok {
			parts = append(parts, fmt.Sprintf("%s=%v", k, v))
		}
	}
	return strings.Join(parts, " ")
}
