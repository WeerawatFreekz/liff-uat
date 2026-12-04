package adminauth

import (
	"strings"
	"testing"
	"time"
)

func TestPassword(t *testing.T) {
	h, err := HashPassword("correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(h, "$argon2id$v=19$m=19456,t=2,p=1$") {
		t.Fatalf("unexpected format %q", h)
	}
	if !VerifyPassword("correct horse battery", h) {
		t.Fatal("right password rejected")
	}
	if VerifyPassword("correct horse batterY", h) || VerifyPassword("", h) || VerifyPassword("x", "garbage") {
		t.Fatal("wrong password accepted")
	}
	if CheckPasswordPolicy("short") == nil || CheckPasswordPolicy("รหัสผ่านยาวพอแล้ว") != nil {
		t.Fatal("password policy")
	}
}

// RFC 6238 appendix B, SHA-1 vectors (last 6 of the 8 digits).
func TestTOTPVectors(t *testing.T) {
	secret := []byte("12345678901234567890")
	for unix, want := range map[int64]string{59: "287082", 1111111109: "081804", 1234567890: "005924", 2000000000: "279037"} {
		if got := TOTPCode(secret, unix/30); got != want {
			t.Errorf("t=%d: got %s want %s", unix, got, want)
		}
	}
}

func TestVerifyTOTP(t *testing.T) {
	secret, _, _ := NewTOTPSecret()
	now := time.Unix(1_800_000_000, 0)
	step := now.Unix() / 30
	code := TOTPCode(secret, step)

	got, ok := VerifyTOTP(secret, code, now, 0)
	if !ok || got != step {
		t.Fatal("current code rejected")
	}
	if _, ok := VerifyTOTP(secret, code, now, step); ok {
		t.Fatal("replayed code accepted")
	}
	if _, ok := VerifyTOTP(secret, TOTPCode(secret, step-1), now, 0); !ok {
		t.Fatal("previous step should be accepted (clock drift)")
	}
	if _, ok := VerifyTOTP(secret, TOTPCode(secret, step-3), now, 0); ok {
		t.Fatal("old code accepted")
	}
}

func TestRecoveryCodes(t *testing.T) {
	codes, err := NewRecoveryCodes(10)
	if err != nil || len(codes) != 10 {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, c := range codes {
		if len(c) != 11 || c[5] != '-' || seen[c] {
			t.Fatalf("bad code %q", c)
		}
		seen[c] = true
		if !LooksLikeRecovery(strings.ToLower(c)) || string(HashRecovery(strings.ToLower(strings.ReplaceAll(c, "-", "")))) != string(HashRecovery(c)) {
			t.Fatalf("normalisation failed for %q", c)
		}
	}
	if LooksLikeRecovery("123456") {
		t.Fatal("TOTP code taken for a recovery code")
	}
}

func TestSealer(t *testing.T) {
	s, _ := NewSealer(make([]byte, 32))
	blob, _ := s.Seal([]byte("secret"))
	if got, err := s.Open(blob); err != nil || string(got) != "secret" {
		t.Fatal(got, err)
	}
	blob[len(blob)-1] ^= 1
	if _, err := s.Open(blob); err == nil {
		t.Fatal("tampered blob opened")
	}
}

func TestTOTPURI(t *testing.T) {
	u := TOTPURI("Platform Admin", "a@b.co", "ABC")
	if !strings.HasPrefix(u, "otpauth://totp/Platform%20Admin:a@b.co?") || !strings.Contains(u, "secret=ABC") {
		t.Fatal(u)
	}
}
