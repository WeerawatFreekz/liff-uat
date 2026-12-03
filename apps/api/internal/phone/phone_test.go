package phone

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNormalize(t *testing.T) {
	ok := map[string]string{
		"0812345678":      "+66812345678",
		"081-234-5678":    "+66812345678",
		"+66 81 234 5678": "+66812345678",
		"66912345678":     "+66912345678",
		"0612345678":      "+66612345678",
	}
	for in, want := range ok {
		got, err := Normalize(in)
		if err != nil || got != want {
			t.Errorf("Normalize(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"", "021234567", "0712345678", "08123", "abc"} {
		if _, err := Normalize(in); err == nil {
			t.Errorf("Normalize(%q) should fail", in)
		}
	}
}

func TestEncryptDecrypt(t *testing.T) {
	c, err := NewCrypto(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	blob, _ := c.Encrypt("+66812345678")
	if got, err := c.Decrypt(blob); err != nil || got != "+66812345678" {
		t.Fatalf("Decrypt = %q, %v", got, err)
	}
	blob[len(blob)-1] ^= 1
	if _, err := c.Decrypt(blob); err == nil {
		t.Fatal("tampered ciphertext must not decrypt")
	}
}

func TestMask(t *testing.T) {
	if got := Mask("+66812345678"); got != "081-XXX-5678" {
		t.Errorf("Mask = %q", got)
	}
}

func TestThaiBulkOTP(t *testing.T) {
	var got map[string]string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = map[string]string{}
		_ = json.NewDecoder(r.Body).Decode(&got)
		switch r.URL.Path {
		case "/request":
			json.NewEncoder(w).Encode(map[string]string{"status": "success", "token": "tok-1", "refno": "AB12"})
		case "/verify":
			switch got["pin"] {
			case "1234":
				json.NewEncoder(w).Encode(map[string]string{"status": "success", "message": "Code is correct."})
				return
			case "5678":
				json.NewEncoder(w).Encode(map[string]string{"status": "verified"})
				return
			}
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "Invalid PIN"})
		}
	}))
	defer srv.Close()

	c := ThaiBulkOTP{Key: "k", Secret: "s", Base: srv.URL}
	ctx := context.Background()
	tok, ref, err := c.Request(ctx, "+66812345678")
	if err != nil || tok != "tok-1" || ref != "AB12" {
		t.Fatalf("request: %q %q %v", tok, ref, err)
	}
	if got["key"] != "k" || got["secret"] != "s" || got["msisdn"] != "+66812345678" {
		t.Fatalf("request body: %v", got)
	}
	if err := c.Verify(ctx, tok, "0000"); !errors.Is(err, ErrWrongCode) {
		t.Fatalf("wrong pin: %v", err)
	}
	for _, pin := range []string{"1234", "5678"} {
		if err := c.Verify(ctx, tok, pin); err != nil {
			t.Fatalf("right pin %s: %v", pin, err)
		}
	}
}
