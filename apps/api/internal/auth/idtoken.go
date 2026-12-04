package auth

// Local ID token verification (LINE docs: line-login/verify-id-token).
//
// LIFF ID tokens are JWTs signed with ES256. The public keys are published
// at https://api.line.me/oauth2/v2.1/certs and picked by the header's "kid".
// Checking the signature here, with the keys cached, means a login does not
// call LINE at all: LINE does not disclose the LINE Login API rate limits,
// and thousands of people opening a campaign at once must not hit them.

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	lineIssuer   = "https://access.line.me"
	lineCertsURL = "https://api.line.me/oauth2/v2.1/certs"

	keysMaxAge     = 12 * time.Hour  // refresh the key set at least this often
	keysRetryAfter = 1 * time.Minute // at most one fetch per minute for an unknown kid
	clockLeeway    = 60 * time.Second
)

// errNoKeys means the key set could not be loaded; the caller may fall back
// to LINE's verify endpoint.
var errNoKeys = errors.New("line signing keys unavailable")

type keySet struct {
	url    string
	client *http.Client

	mu        sync.Mutex
	keys      map[string]*ecdsa.PublicKey
	fetchedAt time.Time
	triedAt   time.Time
}

func (k *keySet) get(ctx context.Context, kid string) (*ecdsa.PublicKey, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	now := time.Now()
	if key, ok := k.keys[kid]; ok && now.Sub(k.fetchedAt) < keysMaxAge {
		return key, nil
	}
	// Unknown kid (LINE rotated keys) or stale set: refetch, but not more
	// than once a minute, so forged kids cannot make us hammer LINE.
	if now.Sub(k.triedAt) >= keysRetryAfter || k.keys == nil {
		k.triedAt = now
		if keys, err := k.fetch(ctx); err == nil {
			k.keys, k.fetchedAt = keys, now
		} else if k.keys == nil {
			return nil, fmt.Errorf("%w: %v", errNoKeys, err)
		}
	}
	if key, ok := k.keys[kid]; ok {
		return key, nil // possibly from a stale set when LINE was unreachable; still LINE's key
	}
	return nil, ErrInvalidToken
}

func (k *keySet) fetch(ctx context.Context) (map[string]*ecdsa.PublicKey, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, k.url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := k.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("certs: HTTP %d", resp.StatusCode)
	}
	var doc struct {
		Keys []struct {
			Kty, Crv, Kid, X, Y string
		} `json:"keys"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 256<<10)).Decode(&doc); err != nil {
		return nil, err
	}
	keys := map[string]*ecdsa.PublicKey{}
	for _, j := range doc.Keys {
		if j.Kty != "EC" || j.Crv != "P-256" || j.Kid == "" {
			continue
		}
		x, errX := base64.RawURLEncoding.DecodeString(j.X)
		y, errY := base64.RawURLEncoding.DecodeString(j.Y)
		if errX != nil || errY != nil {
			continue
		}
		pub := &ecdsa.PublicKey{Curve: elliptic.P256(), X: new(big.Int).SetBytes(x), Y: new(big.Int).SetBytes(y)}
		if !pub.Curve.IsOnCurve(pub.X, pub.Y) {
			continue
		}
		keys[j.Kid] = pub
	}
	if len(keys) == 0 {
		return nil, errors.New("certs: no usable P-256 keys")
	}
	return keys, nil
}

type idClaims struct {
	Iss     string `json:"iss"`
	Sub     string `json:"sub"`
	Aud     string `json:"aud"`
	Exp     int64  `json:"exp"`
	Iat     int64  `json:"iat"`
	Name    string `json:"name"`
	Picture string `json:"picture"`
}

// verifyLocal checks an ES256 ID token's signature and claims. It returns
// errNoKeys when the keys cannot be loaded, and ErrInvalidToken otherwise.
func (v *LineVerifier) verifyLocal(ctx context.Context, idToken string) (LineIdentity, error) {
	parts := strings.Split(idToken, ".")
	if len(parts) != 3 {
		return LineIdentity{}, ErrInvalidToken
	}
	var hdr struct{ Alg, Kid string }
	if err := decodeSegment(parts[0], &hdr); err != nil || hdr.Alg != "ES256" || hdr.Kid == "" {
		return LineIdentity{}, ErrInvalidToken
	}
	key, err := v.keys().get(ctx, hdr.Kid)
	if err != nil {
		return LineIdentity{}, err
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || len(sig) != 64 {
		return LineIdentity{}, ErrInvalidToken
	}
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	r, s := new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:])
	if !ecdsa.Verify(key, digest[:], r, s) {
		return LineIdentity{}, ErrInvalidToken
	}

	var c idClaims
	if err := decodeSegment(parts[1], &c); err != nil {
		return LineIdentity{}, ErrInvalidToken
	}
	now := v.now()
	switch {
	case c.Iss != lineIssuer,
		c.Sub == "",
		!slices.Contains(v.ChannelIDs, c.Aud),
		now.After(time.Unix(c.Exp, 0).Add(clockLeeway)),
		time.Unix(c.Iat, 0).After(now.Add(clockLeeway)):
		return LineIdentity{}, ErrInvalidToken
	}
	return LineIdentity{UserID: c.Sub, Name: c.Name, Picture: c.Picture}, nil
}

func decodeSegment(seg string, v any) error {
	raw, err := base64.RawURLEncoding.DecodeString(seg)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, v)
}
