package phone

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

// fakeBoost mimics the documented BoostSMS REST API v1 responses.
func fakeBoost(t *testing.T, seen *map[string]string, auth *string) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*auth = r.Header.Get("Authorization")
		got := map[string]string{}
		_ = json.NewDecoder(r.Body).Decode(&got)
		*seen = got
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/otp/send":
			if got["phone"] == "0899999999" {
				w.WriteHeader(400)
				_, _ = w.Write([]byte(`{"error":"ส่ง OTP บ่อยเกินไป","errorCode":"RATE_LIMITED"}`))
				return
			}
			_, _ = w.Write([]byte(`{"id":"cm9otp","ref":"ABC123EF","phone":"+66812345678","purpose":"verify","expiresIn":300}`))
		case "/otp/verify":
			switch {
			case got["ref"] == "GONE":
				w.WriteHeader(410)
				_, _ = w.Write([]byte(`{"error":"OTP หมดอายุ"}`))
			case got["code"] == "123456":
				_, _ = w.Write([]byte(`{"valid":true,"verified":true,"ref":"ABC123EF"}`))
			default:
				w.WriteHeader(400)
				_, _ = w.Write([]byte(`{"error":"รหัส OTP ไม่ถูกต้อง"}`))
			}
		case "/sms/send":
			if got["sender"] == "" {
				w.WriteHeader(400)
				_, _ = w.Write([]byte(`{"error":"sender required"}`))
				return
			}
			_, _ = w.Write([]byte(`{"id":"cm9abc","status":"pending","sms_used":1,"sms_remaining":10}`))
		default:
			w.WriteHeader(500)
		}
	}))
}

func TestBoostOTP(t *testing.T) {
	var seen map[string]string
	var auth string
	srv := fakeBoost(t, &seen, &auth)
	defer srv.Close()
	b := BoostOTP{boostClient{Key: "sk_test", Base: srv.URL}}
	ctx := context.Background()

	token, ref, err := b.Request(ctx, "+66812345678")
	if err != nil || token != "ABC123EF" || ref != "ABC123EF" {
		t.Fatalf("Request = %q %q %v", token, ref, err)
	}
	if auth != "Bearer sk_test" || seen["phone"] != "0812345678" || seen["purpose"] != "verify" {
		t.Fatalf("request sent auth=%q body=%v", auth, seen)
	}
	if _, _, err := b.Request(ctx, "+66899999999"); !errors.Is(err, ErrRateLimited) {
		t.Fatalf("rate limit: %v", err)
	}

	if err := b.Verify(ctx, "ABC123EF", "123456"); err != nil {
		t.Fatalf("right code: %v", err)
	}
	if seen["ref"] != "ABC123EF" || seen["code"] != "123456" {
		t.Fatalf("verify body %v", seen)
	}
	if err := b.Verify(ctx, "ABC123EF", "000000"); !errors.Is(err, ErrWrongCode) {
		t.Fatalf("wrong code: %v", err)
	}
	if err := b.Verify(ctx, "GONE", "123456"); !errors.Is(err, ErrWrongCode) {
		t.Fatalf("expired: %v", err)
	}
}

func TestBoostSMS(t *testing.T) {
	var seen map[string]string
	var auth string
	srv := fakeBoost(t, &seen, &auth)
	defer srv.Close()
	ctx := context.Background()

	b := BoostSMS{boostClient{Key: "sk_test", Base: srv.URL}, "MyShop"}
	if err := b.Send(ctx, "+66812345678", "hello"); err != nil {
		t.Fatal(err)
	}
	if auth != "Bearer sk_test" || seen["to"] != "0812345678" || seen["sender"] != "MyShop" || seen["message"] != "hello" {
		t.Fatalf("sent auth=%q body=%v", auth, seen)
	}
	b.Sender = ""
	if err := b.Send(ctx, "+66812345678", "hello"); err == nil {
		t.Fatal("a 400 must be an error")
	}
}
