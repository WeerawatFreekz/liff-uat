// Package phone handles Thai mobile numbers: normalizing, hashing for
// uniqueness, encrypting for storage, and one-time codes sent by SMS.
package phone

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"strings"
)

var ErrInvalidNumber = errors.New("invalid Thai mobile number")

// Normalize accepts 0812345678, 081-234-5678, +66812345678 or 66812345678
// and returns E.164 (+66812345678). Only Thai mobiles (06, 08, 09) pass,
// which also blocks costly international SMS abuse.
func Normalize(in string) (string, error) {
	var d strings.Builder
	for _, r := range in {
		if r >= '0' && r <= '9' {
			d.WriteRune(r)
		}
	}
	n := d.String()
	switch {
	case strings.HasPrefix(n, "66") && len(n) == 11:
		n = "0" + n[2:]
	case strings.HasPrefix(n, "0") && len(n) == 10:
	default:
		return "", ErrInvalidNumber
	}
	if n[1] != '6' && n[1] != '8' && n[1] != '9' {
		return "", ErrInvalidNumber
	}
	return "+66" + n[1:], nil
}

// Mask shows a Thai mobile the way people write it, hiding the middle:
// +66812345678 -> 081-XXX-5678.
func Mask(e164 string) string {
	if len(e164) != 12 || !strings.HasPrefix(e164, "+66") {
		return "XXX-XXX-XXXX"
	}
	return "0" + e164[3:5] + "-XXX-" + e164[8:]
}

// Crypto derives separate keys for hashing and encryption from DATA_KEY.
type Crypto struct {
	hashKey []byte
	aead    cipher.AEAD
}

func NewCrypto(dataKey []byte) (*Crypto, error) {
	derive := func(label string) []byte {
		m := hmac.New(sha256.New, dataKey)
		m.Write([]byte(label))
		return m.Sum(nil)
	}
	block, err := aes.NewCipher(derive("phone-enc-v1"))
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Crypto{hashKey: derive("phone-hash-v1"), aead: aead}, nil
}

// Hash is deterministic (same number, same hash), for UNIQUE lookups.
func (c *Crypto) Hash(e164 string) []byte {
	m := hmac.New(sha256.New, c.hashKey)
	m.Write([]byte(e164))
	return m.Sum(nil)
}

// Encrypt returns nonce || ciphertext.
func (c *Crypto) Encrypt(e164 string) ([]byte, error) {
	nonce := make([]byte, c.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return c.aead.Seal(nonce, nonce, []byte(e164), nil), nil
}

// Decrypt reverses Encrypt.
func (c *Crypto) Decrypt(blob []byte) (string, error) {
	n := c.aead.NonceSize()
	if len(blob) < n {
		return "", fmt.Errorf("phone ciphertext too short")
	}
	plain, err := c.aead.Open(nil, blob[:n], blob[n:], nil)
	return string(plain), err
}

// HashCode hashes an OTP code so Redis never holds it in plain text.
func (c *Crypto) HashCode(userID, code string) string {
	m := hmac.New(sha256.New, c.hashKey)
	m.Write([]byte("otp|" + userID + "|" + code))
	return fmt.Sprintf("%x", m.Sum(nil))
}

// NewCode returns a random 6-digit code, or the fixed test code if set.
func NewCode(fixed string) (string, error) {
	if fixed != "" {
		return fixed, nil
	}
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%06d", n.Int64()), nil
}

// SMS providers --------------------------------------------------------------

type Sender interface {
	Send(ctx context.Context, e164, message string) error
}

// ConsoleSender writes the message to the log instead of sending an SMS.
// For UAT and local testing only; a real provider replaces it for launch.
type ConsoleSender struct{ Log *slog.Logger }

func (s ConsoleSender) Send(_ context.Context, e164, message string) error {
	s.Log.Warn("SMS not sent (OTP_PROVIDER=console)", "to", Mask(e164), "message", message)
	return nil
}

// Provider is how OTPs are delivered. Exactly one of SMS and Remote is set:
// SMS when the platform makes the code, Remote when the provider does.
type Provider struct {
	SMS    Sender
	Remote Remote
}

// Credentials holds every provider's settings; only the chosen one's are used.
type Credentials struct {
	TBSKey, TBSSecret, TBSSender string
	BoostKey, BoostSender        string
}

func NewProvider(name string, c Credentials, log *slog.Logger) (Provider, error) {
	switch name {
	case "", "console":
		return Provider{SMS: ConsoleSender{Log: log}}, nil
	case "thaibulksms-otp":
		return Provider{Remote: ThaiBulkOTP{Key: c.TBSKey, Secret: c.TBSSecret}}, nil
	case "thaibulksms-sms":
		return Provider{SMS: ThaiBulkSMS{Key: c.TBSKey, Secret: c.TBSSecret, Sender: c.TBSSender}}, nil
	case "boostsms-otp":
		return Provider{Remote: NewBoostOTP(c.BoostKey)}, nil
	case "boostsms-sms":
		return Provider{SMS: NewBoostSMS(c.BoostKey, c.BoostSender)}, nil
	default:
		return Provider{}, fmt.Errorf("unknown OTP_PROVIDER %q", name)
	}
}
