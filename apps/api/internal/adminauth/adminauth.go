// Package adminauth holds the building blocks of admin console sign-in:
// Argon2id password hashes, TOTP (RFC 6238) for authenticator apps,
// one-time tokens and recovery codes, and encryption of TOTP secrets.
package adminauth

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1" //nolint:gosec // TOTP is defined over HMAC-SHA1; authenticator apps expect it
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
)

// Passwords ---------------------------------------------------------------------

// Argon2id parameters: OWASP's 19 MiB / 2 passes / 1 lane. hashSlots caps how
// many hashes run at once so a burst of logins cannot exhaust memory.
const (
	argonMemory  = 19 * 1024
	argonTime    = 2
	argonThreads = 1
	argonKeyLen  = 32
	MinPassword  = 12
)

var hashSlots = make(chan struct{}, 2)

var ErrWeakPassword = fmt.Errorf("password must be at least %d characters", MinPassword)

func CheckPasswordPolicy(pw string) error {
	if utf8.RuneCountInString(pw) < MinPassword || len(pw) > 256 {
		return ErrWeakPassword
	}
	return nil
}

func derive(pw string, salt []byte) []byte {
	hashSlots <- struct{}{}
	defer func() { <-hashSlots }()
	return argon2.IDKey([]byte(pw), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
}

// HashPassword returns a PHC string: $argon2id$v=19$m=...,t=...,p=...$salt$hash
func HashPassword(pw string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	b := base64.RawStdEncoding
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, argonMemory, argonTime, argonThreads, b.EncodeToString(salt), b.EncodeToString(derive(pw, salt))), nil
}

// VerifyPassword checks pw against a PHC string made by HashPassword, using the
// parameters stored in it (so they can be raised later without breaking logins).
func VerifyPassword(pw, encoded string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false
	}
	var m, t uint32
	var p uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &m, &t, &p); err != nil || m > 256*1024 || t > 10 {
		return false
	}
	b := base64.RawStdEncoding
	salt, err1 := b.DecodeString(parts[4])
	want, err2 := b.DecodeString(parts[5])
	if err1 != nil || err2 != nil {
		return false
	}
	hashSlots <- struct{}{}
	got := argon2.IDKey([]byte(pw), salt, t, m, p, uint32(len(want)))
	<-hashSlots
	return subtle.ConstantTimeCompare(got, want) == 1
}

// dummyHash is verified against when the email is unknown, so a wrong email
// takes as long as a wrong password and does not reveal which accounts exist.
var dummyHash, _ = HashPassword("not-a-real-password-placeholder")

func BurnTime(pw string) { VerifyPassword(pw, dummyHash) }

// TOTP --------------------------------------------------------------------------

const (
	totpPeriod = 30
	totpDigits = 6
	totpSkew   = 1 // accept one step either side, for phone clocks that drift
)

var b32 = base32.StdEncoding.WithPadding(base32.NoPadding)

// NewTOTPSecret returns 20 random bytes and their base32 form for manual entry.
func NewTOTPSecret() ([]byte, string, error) {
	s := make([]byte, 20)
	if _, err := rand.Read(s); err != nil {
		return nil, "", err
	}
	return s, b32.EncodeToString(s), nil
}

func TOTPCode(secret []byte, step int64) string {
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], uint64(step))
	m := hmac.New(sha1.New, secret)
	m.Write(msg[:])
	sum := m.Sum(nil)
	off := sum[len(sum)-1] & 0x0f
	v := binary.BigEndian.Uint32(sum[off:off+4]) & 0x7fffffff
	return fmt.Sprintf("%06d", v%1_000_000)
}

// VerifyTOTP returns the matching step when code is valid at now and newer
// than lastStep (so an observed code cannot be replayed).
func VerifyTOTP(secret []byte, code string, now time.Time, lastStep int64) (int64, bool) {
	code = strings.TrimSpace(code)
	if len(code) != totpDigits {
		return 0, false
	}
	cur := now.Unix() / totpPeriod
	for d := int64(-totpSkew); d <= totpSkew; d++ {
		step := cur + d
		if step <= lastStep {
			continue
		}
		if subtle.ConstantTimeCompare([]byte(TOTPCode(secret, step)), []byte(code)) == 1 {
			return step, true
		}
	}
	return 0, false
}

func DecodeSecret(b32s string) ([]byte, error) { return b32.DecodeString(b32s) }

// TOTPURI is what the setup QR code encodes.
func TOTPURI(issuer, account, secretB32 string) string {
	label := url.PathEscape(issuer + ":" + account)
	q := url.Values{"secret": {secretB32}, "issuer": {issuer}, "algorithm": {"SHA1"}, "digits": {"6"}, "period": {"30"}}
	return "otpauth://totp/" + label + "?" + q.Encode()
}

// Tokens and recovery codes -------------------------------------------------------

// NewToken returns a random URL-safe token and the hash to store for it.
func NewToken() (string, []byte, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", nil, err
	}
	t := base64.RawURLEncoding.EncodeToString(b)
	return t, HashToken(t), nil
}

func HashToken(t string) []byte {
	h := sha256.Sum256([]byte(t))
	return h[:]
}

// Recovery codes look like "K7QH2-M9XRT": 10 characters from an alphabet
// without look-alikes (no 0/O, 1/I/L), about 49 bits each.
const recoveryAlphabet = "23456789ABCDEFGHJKMNPQRSTUVWXYZ"

func NewRecoveryCodes(n int) ([]string, error) {
	out := make([]string, n)
	buf := make([]byte, 10)
	for i := range out {
		if _, err := rand.Read(buf); err != nil {
			return nil, err
		}
		var sb strings.Builder
		for j, b := range buf {
			if j == 5 {
				sb.WriteByte('-')
			}
			sb.WriteByte(recoveryAlphabet[int(b)%len(recoveryAlphabet)])
		}
		out[i] = sb.String()
	}
	return out, nil
}

// NormalizeRecovery accepts what people type: any case, with or without the dash.
func NormalizeRecovery(code string) string {
	code = strings.ToUpper(strings.NewReplacer("-", "", " ", "").Replace(code))
	return code
}

func HashRecovery(code string) []byte {
	h := sha256.Sum256([]byte("recovery|" + NormalizeRecovery(code)))
	return h[:]
}

// LooksLikeRecovery tells a recovery code from a 6-digit TOTP code.
func LooksLikeRecovery(code string) bool { return len(NormalizeRecovery(code)) == 10 }

// Secret encryption -------------------------------------------------------------

// Sealer encrypts TOTP secrets with AES-GCM under a key derived from DATA_KEY,
// separate from the key used for phone numbers.
type Sealer struct{ aead cipher.AEAD }

func NewSealer(dataKey []byte) (*Sealer, error) {
	m := hmac.New(sha256.New, dataKey)
	m.Write([]byte("admin-totp-v1"))
	block, err := aes.NewCipher(m.Sum(nil))
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Sealer{aead: aead}, nil
}

func (s *Sealer) Seal(plain []byte) ([]byte, error) {
	nonce := make([]byte, s.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return s.aead.Seal(nonce, nonce, plain, nil), nil
}

func (s *Sealer) Open(blob []byte) ([]byte, error) {
	n := s.aead.NonceSize()
	if len(blob) < n {
		return nil, errors.New("ciphertext too short")
	}
	return s.aead.Open(nil, blob[:n], blob[n:], nil)
}
