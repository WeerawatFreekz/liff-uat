// Package auth verifies LINE ID tokens. The browser's claimed LINE userId is
// never trusted: identity always comes from an ID token signed by LINE,
// checked here against LINE's published keys (see idtoken.go).
package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

var ErrInvalidToken = errors.New("invalid token")

// LineIdentity is what LINE confirms about the user.
type LineIdentity struct {
	UserID  string `json:"sub"`
	Name    string `json:"name"`
	Picture string `json:"picture"`
}

type LineVerifier struct {
	ChannelIDs []string // each MINI App stage (Developing, Review, Published) has its own
	DevBypass  bool
	Client     *http.Client

	CertsURL  string           // tests only; default LINE's JWK set
	VerifyURL string           // tests only; default LINE's verify endpoint
	Now       func() time.Time // tests only

	keysOnce sync.Once
	keySet   *keySet
	// OnFallback, if set, is told when LINE's keys could not be loaded and
	// the token went to LINE's verify endpoint instead.
	OnFallback func(err error)
}

func (v *LineVerifier) keys() *keySet {
	v.keysOnce.Do(func() {
		url := v.CertsURL
		if url == "" {
			url = lineCertsURL
		}
		v.keySet = &keySet{url: url, client: v.Client}
	})
	return v.keySet
}

func (v *LineVerifier) now() time.Time {
	if v.Now != nil {
		return v.Now()
	}
	return time.Now()
}

// Verify checks a LIFF ID token locally (signature, issuer, channel, expiry).
// Only if LINE's keys cannot be loaded at all does it ask LINE's verify
// endpoint, so a LINE outage of the key URL does not stop logins.
func (v *LineVerifier) Verify(ctx context.Context, idToken string) (LineIdentity, error) {
	if v.DevBypass && strings.HasPrefix(idToken, "dev:") {
		id := strings.TrimPrefix(idToken, "dev:")
		return LineIdentity{UserID: id, Name: "Test " + id}, nil
	}
	if idToken == "" {
		return LineIdentity{}, ErrInvalidToken
	}
	id, err := v.verifyLocal(ctx, idToken)
	if !errors.Is(err, errNoKeys) {
		return id, err
	}
	if v.OnFallback != nil {
		v.OnFallback(err)
	}
	return v.verifyRemote(ctx, idToken)
}

// verifyRemote asks LINE's verify endpoint, trying each allowed channel ID.
func (v *LineVerifier) verifyRemote(ctx context.Context, idToken string) (LineIdentity, error) {
	for _, channelID := range v.ChannelIDs {
		form := url.Values{"id_token": {idToken}, "client_id": {channelID}}
		endpoint := v.VerifyURL
		if endpoint == "" {
			endpoint = "https://api.line.me/oauth2/v2.1/verify"
		}
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		resp, err := v.Client.Do(req)
		if err != nil {
			return LineIdentity{}, fmt.Errorf("call LINE verify: %w", err)
		}
		var id LineIdentity
		decodeErr := json.NewDecoder(resp.Body).Decode(&id)
		resp.Body.Close()
		if resp.StatusCode == http.StatusOK && decodeErr == nil && id.UserID != "" {
			return id, nil
		}
	}
	return LineIdentity{}, ErrInvalidToken
}

// Sessions ---------------------------------------------------------------------

// Session is what a valid sign-in proves. Sessions are kept in Redis by the
// API (httpapi/sessions.go), so they can be ended at once. A session exists
// only after the phone number was verified with an OTP.
type Session struct {
	ID            string // the token's hash: its key in Redis
	UserID        string // the wallet
	Line          string // the LINE account it was opened from; "" = on the web
	Web           bool   // app.sluxpop.com (cookie), not the LINE app
	Profile       bool   // name and birth date given
	PhoneVerified bool   // always true; kept for the claim check
}
