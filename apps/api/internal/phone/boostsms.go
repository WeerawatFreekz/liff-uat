package phone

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

// BoostSMS (boost-sms.com), REST API v1. One API key, sent as a Bearer token.
//
//   - OTP API (/api/v1/otp/send, /api/v1/otp/verify): BoostSMS makes the
//     6-digit code (valid 5 minutes), sends it and checks it. The platform
//     keeps only the "ref" it hands back, which is also printed in the SMS.
//   - SMS API (/api/v1/sms/send): the platform makes the code and BoostSMS
//     only delivers the text, from an approved sender name.
//
// Numbers go out in the local form (0812345678), as in BoostSMS's examples.

const boostBase = "https://app.boost-sms.com/api/v1"

// ErrRateLimited: the provider refused because this number asked too often
// (BoostSMS: 3 codes per 10 minutes per number).
var ErrRateLimited = errors.New("otp rate limited by provider")

type boostClient struct {
	Key  string
	Base string // tests only; default boostBase
}

func (b boostClient) post(ctx context.Context, path string, body any) (int, map[string]any, error) {
	base := b.Base
	if base == "" {
		base = boostBase
	}
	raw, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+path, bytes.NewReader(raw))
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Authorization", "Bearer "+b.Key)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := tbsClient.Do(req)
	if err != nil {
		return 0, nil, fmt.Errorf("boostsms: %w", err)
	}
	defer resp.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&out)
	return resp.StatusCode, out, nil
}

// localTH turns +66812345678 into 0812345678.
func localTH(e164 string) string {
	if strings.HasPrefix(e164, "+66") {
		return "0" + e164[3:]
	}
	return e164
}

// BoostOTP lets BoostSMS make, send and check the code.
type BoostOTP struct{ boostClient }

func NewBoostOTP(key string) BoostOTP { return BoostOTP{boostClient{Key: key}} }

func (b BoostOTP) Request(ctx context.Context, e164 string) (string, string, error) {
	code, out, err := b.post(ctx, "/otp/send", map[string]string{"phone": localTH(e164), "purpose": "verify"})
	if err != nil {
		return "", "", err
	}
	ref, _ := out["ref"].(string)
	if code/100 == 2 && ref != "" {
		// The ref is both the token for verify and the reference shown to the user.
		return ref, ref, nil
	}
	if ec, _ := out["errorCode"].(string); ec == "RATE_LIMITED" {
		return "", "", fmt.Errorf("%w: %s", ErrRateLimited, boostSummary(out))
	}
	return "", "", fmt.Errorf("boostsms otp send: HTTP %d %s", code, boostSummary(out))
}

// Verify: 200 with valid and verified true is a match. 400 (wrong code),
// 404 (unknown ref) and 410 (expired or locked) all mean "not accepted";
// anything else is a provider problem.
func (b BoostOTP) Verify(ctx context.Context, ref, pin string) error {
	code, out, err := b.post(ctx, "/otp/verify", map[string]string{"ref": ref, "code": pin})
	if err != nil {
		return err
	}
	valid, _ := out["valid"].(bool)
	verified, _ := out["verified"].(bool)
	switch {
	case code/100 == 2 && valid && verified:
		return nil
	case code/100 == 2, code == 400, code == 404, code == 410:
		return fmt.Errorf("%w: HTTP %d %s", ErrWrongCode, code, boostSummary(out))
	default:
		return fmt.Errorf("boostsms otp verify: HTTP %d %s", code, boostSummary(out))
	}
}

// BoostSMS sends a plain SMS (the platform makes the code).
type BoostSMS struct {
	boostClient
	Sender string
}

func NewBoostSMS(key, sender string) BoostSMS { return BoostSMS{boostClient{Key: key}, sender} }

func (b BoostSMS) Send(ctx context.Context, e164, message string) error {
	code, out, err := b.post(ctx, "/sms/send", map[string]string{
		"sender": b.Sender, "to": localTH(e164), "message": message,
	})
	if err != nil {
		return err
	}
	if code/100 != 2 {
		return fmt.Errorf("boostsms sms: HTTP %d %s", code, boostSummary(out))
	}
	return nil
}

// boostSummary keeps the provider's error text for the log (never a code).
func boostSummary(m map[string]any) string {
	var parts []string
	for _, k := range []string{"errorCode", "error", "message", "status"} {
		if v, ok := m[k]; ok {
			parts = append(parts, fmt.Sprintf("%s=%v", k, v))
		}
	}
	return strings.Join(parts, " ")
}
