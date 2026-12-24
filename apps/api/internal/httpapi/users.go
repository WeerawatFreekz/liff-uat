package httpapi

// Signing in (the LINE app and app.sluxpop.com alike): the verified phone
// number owns the wallet. Without a session, the customer enters a number
// and the OTP sent to it; that opens the number's wallet, or a new one.
//
// In the LINE app the LINE account is also linked to the wallet: for
// messages later, and so a session only works with the LINE account it was
// opened from. A wallet has at most one LINE account. Verifying a number in
// a LINE account that belongs to another wallet moves the LINE account
// (at most lineMoveLimit times a day); the old wallet stays with its number.
//
// Before a session exists, the page names its sign-in with a random id
// (header X-Login): the bot check and the OTP are kept under it.

import (
	"context"
	"crypto/hmac"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/redis/go-redis/v9"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/auth"
	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/phone"
)

// termsVersion: the terms and privacy notice customers accept now. Raise it
// when either changes: everyone is asked again. "" (accepted before versions
// were kept) counts as "1".
const termsVersion = "1"

func termsAccepted(at *time.Time, version string) bool {
	return at != nil && (version == termsVersion || (version == "" && termsVersion == "1"))
}

type userView struct {
	Name          string `json:"name"`
	Picture       string `json:"picture"`
	PhoneVerified bool   `json:"phoneVerified"`
	Phone         string `json:"phone,omitempty"`      // masked
	Province      string `json:"province"`             // what they told us; "" = not yet
	Offers        bool   `json:"offers"`               // agreed to offers
	NeedProfile   bool   `json:"needProfile"`          // Your details never saved (not asked for: optional)
	Line          bool   `json:"line"`                 // a LINE account is linked
	OwnPicture    bool   `json:"ownPicture,omitempty"` // a picture they uploaded (not LINE's)
	// GET /v1/me only, for editing them.
	FirstName string `json:"firstName,omitempty"`
	LastName  string `json:"lastName,omitempty"`
	BirthDate string `json:"birthDate,omitempty"` // YYYY-MM-DD
	BirthEdit bool   `json:"birthEdit,omitempty"` // the birth date can still be changed
}

type sessionView struct {
	Token     string     `json:"token,omitempty"` // LINE app only; the web has the cookie
	ExpiresAt *time.Time `json:"expiresAt,omitempty"`
	User      *userView  `json:"user,omitempty"`
	// No session: sign in with a phone number. Consented: this LINE account
	// already accepted the terms, the box need not be shown.
	NeedLogin bool `json:"needLogin,omitempty"`
	Consented bool `json:"consented,omitempty"`
	// Cloudflare Turnstile site key ("" = no bot check); public by design.
	TurnstileSiteKey string `json:"turnstileSiteKey"`
}

func (s *Server) turnstileSiteKey() string {
	if !s.Turnstile.Enabled() {
		return ""
	}
	return s.Turnstile.SiteKey
}

// loadUser reads the wallet for the page. details: also the name and birth
// date (GET /v1/me).
func (s *Server) loadUser(ctx context.Context, userID string, details bool) (u userView, blocked bool, err error) {
	var first, last, birth, enc []byte
	var edits int
	var hasProfile bool
	var avatar, lineAvatar string
	err = s.DB.QueryRow(ctx, `
		SELECT display_name, picture_url, avatar_url, line_avatar_url, phone_verified_at IS NOT NULL, phone_enc, province, offers_consent_at IS NOT NULL,
		       profile_at IS NOT NULL, line_user_id IS NOT NULL, first_name_enc, last_name_enc, birth_date_enc, birth_date_edits,
		       blocked_at IS NOT NULL
		FROM users WHERE id = $1 AND deleted_at IS NULL`, userID,
	).Scan(&u.Name, &u.Picture, &avatar, &lineAvatar, &u.PhoneVerified, &enc, &u.Province, &u.Offers, &hasProfile, &u.Line, &first, &last, &birth, &edits, &blocked)
	if err != nil {
		return u, false, err
	}
	u.NeedProfile = !hasProfile
	if avatar != "" {
		u.Picture, u.OwnPicture = avatar, true
	} else if lineAvatar != "" {
		u.Picture = lineAvatar // our copy of the LINE picture: shown on the web too
	}
	if len(enc) > 0 {
		if e164, err := s.Phone.Decrypt(enc); err == nil {
			u.Phone = phone.Mask(e164)
		}
	}
	firstName := s.decrypt(first)
	if !u.Line || u.Name == "" {
		u.Name = firstName // no LINE name on the web
	}
	if details {
		u.FirstName, u.LastName, u.BirthDate = firstName, s.decrypt(last), s.decrypt(birth)
		u.BirthEdit = u.BirthDate == "" || edits < birthEditLimit
	}
	return u, blocked, nil
}

func (s *Server) decrypt(blob []byte) string {
	if len(blob) == 0 {
		return ""
	}
	v, err := s.Phone.Decrypt(blob)
	if err != nil {
		s.Log.Warn("decrypt profile", "err", err)
		return ""
	}
	return v
}

// GET /v1/me
func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	sess, _ := sessionFrom(r)
	u, _, err := s.loadUser(r.Context(), sess.UserID, true)
	if err != nil {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "กรุณาเข้าสู่ระบบใหม่")
		return
	}
	writeJSON(w, http.StatusOK, u)
}

// GET /v1/auth/config — what the sign-in page needs before a session.
func (s *Server) authConfig(w http.ResponseWriter, r *http.Request) {
	rules := s.loginRules(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{
		"turnstileSiteKey": s.turnstileSiteKey(),
		"termsUrl":         rules.TermsURL,
		"privacyUrl":       rules.PrivacyURL,
		"minAge":           rules.MinAge,
		"pictureUpload":    s.Images != nil, // customers may upload their own picture
	})
}

// POST /v1/auth/line {idToken, friend} with the page's bearer token, if it
// has one: the session goes on only for the LINE account it was opened
// from. Otherwise: needLogin.
func (s *Server) authLine(w http.ResponseWriter, r *http.Request) {
	var in struct {
		IDToken string `json:"idToken"`
		Friend  *bool  `json:"friend"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	id, ok := s.verifyLine(ctx, w, in.IDToken)
	if !ok {
		return
	}

	if token, cookie := sessionToken(r); token != "" && !cookie {
		sess, err := s.loadSession(ctx, token)
		if err != nil && !errors.Is(err, errNoSession) {
			s.Log.Error("load session", "err", err)
			writeErr(w, http.StatusServiceUnavailable, "internal", "ระบบขัดข้อง ลองใหม่อีกครั้ง")
			return
		}
		if err == nil && !sess.Web && sess.Line == id.UserID {
			tag, err := s.DB.Exec(ctx, `
				UPDATE users SET display_name = $3, picture_url = $4, line_friend = COALESCE($5, line_friend), line_seen_at = now()
				WHERE id = $1 AND line_user_id = $2`, sess.UserID, id.UserID, id.Name, id.Picture, in.Friend)
			if err != nil {
				s.internal(w, "update line profile", err)
				return
			}
			if tag.RowsAffected() == 1 { // still this wallet's LINE account
				u, blocked, err := s.loadUser(ctx, sess.UserID, false)
				if err != nil {
					s.internal(w, "load user", err)
					return
				}
				if blocked {
					s.endSessions(ctx, sess.UserID)
					writeBlocked(w)
					return
				}
				writeJSON(w, http.StatusOK, sessionView{Token: token, User: &u, TurnstileSiteKey: s.turnstileSiteKey()})
				s.copyLinePicture(sess.UserID)
				return
			}
			s.closeGroup(ctx, sess.UserID, sess.ID) //nolint:errcheck // the LINE account moved to another wallet
		}
	}

	var at *time.Time
	var version string
	var blocked bool
	err := s.DB.QueryRow(ctx, `SELECT pdpa_consent_at, terms_version, blocked_at IS NOT NULL FROM users WHERE line_user_id = $1`,
		id.UserID).Scan(&at, &version, &blocked)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		s.internal(w, "load line user", err)
		return
	}
	if blocked {
		writeBlocked(w)
		return
	}
	writeJSON(w, http.StatusOK, sessionView{NeedLogin: true, Consented: termsAccepted(at, version), TurnstileSiteKey: s.turnstileSiteKey()})
}

func writeBlocked(w http.ResponseWriter) {
	writeErr(w, http.StatusForbidden, "account_blocked", "บัญชีนี้ถูกระงับการใช้งาน กรุณาติดต่อเจ้าหน้าที่")
}

// verifyLine checks a LIFF ID token; ok=false: the reply is written.
func (s *Server) verifyLine(ctx context.Context, w http.ResponseWriter, idToken string) (auth.LineIdentity, bool) {
	id, err := s.Line.Verify(ctx, idToken)
	if errors.Is(err, auth.ErrInvalidToken) {
		writeErr(w, http.StatusUnauthorized, "invalid_id_token", "ยืนยันตัวตนกับ LINE ไม่สำเร็จ กรุณาเปิดลิงก์ใหม่")
		return id, false
	}
	if err != nil {
		s.Log.Error("line verify", "err", err)
		writeErr(w, http.StatusBadGateway, "line_unavailable", "เชื่อมต่อ LINE ไม่ได้ชั่วคราว ลองใหม่อีกครั้ง")
		return id, false
	}
	return id, true
}

const (
	otpTTL        = 5 * time.Minute
	otpCooldown   = 60 * time.Second
	otpMaxTries   = 5
	otpDailyLimit = 5      // per phone number
	otpSent       = "sent" // the cooldown's value once a code really went out
	otpPerIPHour  = 30     // per IP address: mobile networks share addresses, so not too few
	otpPerPass    = 5      // per bot check; more codes need a new one (the page does it by itself)

	// A LINE account may move to another number's wallet, but not over and
	// over: at most this many times in 24 hours.
	lineMoveLimit = 2
	lineMoveKey   = "line:mv:"

	otpPassKey = "rl:otp:pass:" // + X-Login
)

var loginIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{16,64}$`)

// loginID: the page's name for this sign-in (X-Login). ok=false: the reply is written.
func loginID(w http.ResponseWriter, r *http.Request) (string, bool) {
	id := r.Header.Get("X-Login")
	if !loginIDPattern.MatchString(id) {
		writeErr(w, http.StatusBadRequest, "bad_request", "ข้อมูลไม่ถูกต้อง")
		return "", false
	}
	return id, true
}

func otpPhoneKey(kind string, hash []byte) string { return fmt.Sprintf("otp:%s:p:%x", kind, hash) }

// POST /v1/auth/otp {phone, terms, offers} (X-Login) — send a code.
func (s *Server) loginOTP(w http.ResponseWriter, r *http.Request) {
	login, ok := loginID(w, r)
	if !ok {
		return
	}
	var in struct {
		Phone  string `json:"phone"`
		Terms  bool   `json:"terms"`
		Offers bool   `json:"offers"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	ctx := r.Context()
	// Bots must not be able to spend our SMS credit.
	if human, err := s.isHuman(ctx, "l:"+login); err != nil {
		s.checkUnavailable(w, "otp human check", err)
		return
	} else if !human {
		writeHumanRequired(w)
		return
	}
	// Per address too; not with the fixed test code (no SMS is spent, and the
	// load test signs everyone in from one address).
	if s.OTPFixedCode == "" {
		if ok, err := s.within(ctx, "rl:otp:ip:"+clientIP(r), otpPerIPHour, time.Hour); err != nil {
			s.checkUnavailable(w, "otp address limit", err)
			return
		} else if !ok {
			writeErr(w, http.StatusTooManyRequests, "rate_limited", "ลองบ่อยเกินไป กรุณารอสักครู่")
			return
		}
	}
	// One solved check must not pay for codes to any number of phones.
	if s.Turnstile.Enabled() {
		if ok, err := s.within(ctx, otpPassKey+login, otpPerPass, humanPassTTL); err != nil {
			s.checkUnavailable(w, "otp per check", err)
			return
		} else if !ok {
			s.Redis.Del(ctx, humanKey+"l:"+login, otpPassKey+login)
			writeHumanRequired(w)
			return
		}
	}
	e164, err := phone.Normalize(in.Phone)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid_phone", "กรุณากรอกเบอร์มือถือไทย 10 หลัก เช่น 0812345678")
		return
	}
	hash := s.Phone.Hash(e164)
	var blocked bool
	err = s.DB.QueryRow(ctx, `SELECT blocked_at IS NOT NULL FROM users WHERE phone_hash = $1`, hash).Scan(&blocked)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		s.internal(w, "check phone", err)
		return
	}
	if blocked {
		writeBlocked(w)
		return
	}

	// One SMS a minute and a few a day per number, whoever asks.
	cdKey := otpPhoneKey("cd", hash)
	ok, err = s.Redis.SetNX(ctx, cdKey, "1", otpCooldown).Result()
	if err != nil {
		s.internal(w, "otp cooldown", err)
		return
	}
	if !ok {
		// The pages take "otp_cooldown" to the code box, so it is said only
		// when a code really went out.
		if v, err := s.Redis.Get(ctx, cdKey).Result(); err != nil || v != otpSent {
			writeErr(w, http.StatusTooManyRequests, "otp_pending", "กรุณารอสักครู่แล้วลองใหม่")
			return
		}
		ttl, _ := s.Redis.TTL(ctx, cdKey).Result()
		writeJSON(w, http.StatusTooManyRequests, apiError{
			Error: "otp_cooldown", Message: "กรุณารอสักครู่ก่อนขอรหัสใหม่",
			Extra: map[string]int{"retryAfter": int(ttl.Seconds())},
		})
		return
	}
	// From here, whoever leaves without sending gives the minute back. A
	// customer who has gone away must not stop it.
	undo := context.WithoutCancel(ctx)
	noCooldown := func() { s.Redis.Del(undo, cdKey) }
	dayKey := otpPhoneKey("day", hash)
	n, err := s.countIn(ctx, dayKey, 24*time.Hour)
	if err != nil {
		noCooldown()
		s.internal(w, "otp daily", err)
		return
	}
	noPhoneCount := func() { countDown.Run(undo, s.Redis, []string{dayKey}) }
	if n > otpDailyLimit {
		noCooldown()
		writeErr(w, http.StatusTooManyRequests, "otp_daily_limit", "ขอรหัสเกินจำนวนที่กำหนดวันนี้ ลองใหม่พรุ่งนี้")
		return
	}
	// The last stop for the SMS bill, whatever got past the limits above.
	// Not with the fixed test code: no SMS is spent.
	giveBack := func() {}
	if s.OTPFixedCode == "" {
		budget, err := s.otpBudget(ctx)
		var back func()
		if err == nil {
			ok, back, err = s.takeOTP(ctx, time.Now(), budget.otpLimits)
		}
		if err != nil {
			noCooldown()
			noPhoneCount()
			s.checkUnavailable(w, "otp budget", err)
			return
		}
		if !ok {
			noCooldown()
			noPhoneCount()
			writeErr(w, http.StatusTooManyRequests, "rate_limited", "ขณะนี้มีผู้ขอรหัสจำนวนมาก กรุณาลองใหม่ภายหลัง")
			return
		}
		giveBack = back
	}

	// Either ThaiBulkSMS OTP Manager makes and checks the PIN (we keep its
	// token), or we make the code, keep only its hash and send it by SMS.
	fields := []any{"phone", e164, "tries", 0, "terms", flag(in.Terms), "offers", flag(in.Offers)}
	var ref string
	if s.OTP.Remote != nil {
		token, r, err := s.OTP.Remote.Request(ctx, e164)
		s.smsResult(ctx, err)
		ref = r
		if errors.Is(err, phone.ErrRateLimited) {
			giveBack()
			noCooldown()
			s.Log.Warn("request otp", "err", err, "to", phone.Mask(e164))
			writeErr(w, http.StatusTooManyRequests, "otp_rate_limited", "ขอรหัสบ่อยเกินไป กรุณารอ 10 นาทีแล้วลองใหม่")
			return
		}
		if err != nil {
			noCooldown() // may have gone out: its place stays taken
			s.Log.Error("request otp", "err", err, "to", phone.Mask(e164))
			writeErr(w, http.StatusBadGateway, "sms_failed", "ส่ง SMS ไม่สำเร็จ ลองใหม่อีกครั้ง")
			return
		}
		fields = append(fields, "token", token)
	} else {
		code, err := phone.NewCode(s.OTPFixedCode)
		if err != nil {
			giveBack()
			noCooldown()
			noPhoneCount()
			s.internal(w, "otp code", err)
			return
		}
		// Short on purpose: a Thai SMS holds 70 characters; longer costs 2 credits.
		text := "รหัส OTP: %s ใช้ได้ 5 นาที ห้ามบอกผู้อื่น"
		if langOf(r) != "" {
			text = "OTP: %s (valid 5 minutes). Do not share this code."
		}
		err = s.OTP.SMS.Send(ctx, e164, fmt.Sprintf(text, code))
		s.smsResult(ctx, err)
		if err != nil {
			noCooldown()
			s.Log.Error("send sms", "err", err, "to", phone.Mask(e164))
			writeErr(w, http.StatusBadGateway, "sms_failed", "ส่ง SMS ไม่สำเร็จ ลองใหม่อีกครั้ง")
			return
		}
		fields = append(fields, "h", s.Phone.HashCode(login, code))
	}

	otpKey := "otp:l:" + login
	pipe := s.Redis.TxPipeline()
	pipe.Del(ctx, otpKey)
	pipe.HSet(ctx, otpKey, fields...)
	pipe.Expire(ctx, otpKey, otpTTL)
	pipe.SetXX(ctx, cdKey, otpSent, redis.KeepTTL)
	if _, err := pipe.Exec(ctx); err != nil {
		noCooldown()
		s.internal(w, "otp store", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"sentTo":    phone.Mask(e164),
		"expiresIn": int(otpTTL.Seconds()),
		"resendIn":  int(otpCooldown.Seconds()),
		"ref":       ref,
	})
}

var (
	errConsent   = errors.New("terms not accepted")
	errBlocked   = errors.New("blocked")
	errLineMoves = errors.New("line moved too often")
)

type walletLink struct {
	Hash, Enc []byte
	Line      *auth.LineIdentity // nil = on the web
	Friend    *bool
	Terms     bool // accepted the terms on this sign-in
	Offers    bool // agreed to offers on this sign-in (false changes nothing)
}

type walletLinked struct {
	UserID    string
	Created   bool
	MovedFrom string // the wallet the LINE account was linked to before
	Replaced  string // the LINE account this wallet had before
}

// linkWallet opens the number's wallet (or makes it) and links the LINE account.
func (s *Server) linkWallet(ctx context.Context, in walletLink) (out walletLinked, err error) {
	line, name, picture := "", "", ""
	if in.Line != nil {
		line, name, picture = in.Line.UserID, in.Line.Name, in.Line.Picture
	}
	err = pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		var walletLine *string
		var blocked bool
		err := tx.QueryRow(ctx, `SELECT id::text, line_user_id, blocked_at IS NOT NULL FROM users WHERE phone_hash = $1 FOR UPDATE`,
			in.Hash).Scan(&out.UserID, &walletLine, &blocked)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if blocked {
			return errBlocked
		}

		if line != "" && (walletLine == nil || *walletLine != line) {
			// Where the LINE account is now: a wallet of another number, or
			// a LINE sign-in from before that never verified a number.
			var otherID string
			var otherPhone, otherBlocked bool
			err := tx.QueryRow(ctx, `SELECT id::text, phone_hash IS NOT NULL, blocked_at IS NOT NULL FROM users WHERE line_user_id = $1 FOR UPDATE`,
				line).Scan(&otherID, &otherPhone, &otherBlocked)
			switch {
			case errors.Is(err, pgx.ErrNoRows):
			case err != nil:
				return err
			case otherBlocked:
				return errBlocked
			case out.UserID == "" && !otherPhone:
				out.UserID = otherID // that sign-in becomes this number's wallet
			default:
				if otherPhone {
					n, err := s.Redis.Get(ctx, lineMoveKey+line).Int()
					if err != nil && !errors.Is(err, redis.Nil) {
						return err
					}
					if n >= lineMoveLimit {
						// A count without an end would refuse for good.
						s.Redis.ExpireNX(ctx, lineMoveKey+line, 24*time.Hour)
						return errLineMoves
					}
					out.MovedFrom = otherID
				}
				if _, err := tx.Exec(ctx, `UPDATE users SET line_user_id = NULL, line_avatar_url = '' WHERE id = $1`, otherID); err != nil {
					return err
				}
			}
			if walletLine != nil {
				out.Replaced = *walletLine
			}
		}

		if out.UserID == "" {
			if !in.Terms {
				return errConsent
			}
			out.Created = true
			return tx.QueryRow(ctx, `
				INSERT INTO users (line_user_id, display_name, picture_url, line_friend, phone_hash, phone_enc, phone_verified_at,
				                   pdpa_consent_at, terms_version, offers_consent_at, last_login_at, joined_via, line_seen_at, web_seen_at)
				VALUES (NULLIF($1, ''), $2, $3, $4, $5, $6, now(), now(), $7, CASE WHEN $8 THEN now() END, now(),
				        CASE WHEN $1 <> '' THEN 'line' ELSE 'web' END,
				        CASE WHEN $1 <> '' THEN now() END, CASE WHEN $1 = '' THEN now() END)
				RETURNING id::text`, line, name, picture, in.Friend, in.Hash, in.Enc, termsVersion, in.Offers).Scan(&out.UserID)
		}

		var at *time.Time
		var version string
		if err := tx.QueryRow(ctx, `SELECT pdpa_consent_at, terms_version FROM users WHERE id = $1`, out.UserID).Scan(&at, &version); err != nil {
			return err
		}
		if !in.Terms && !termsAccepted(at, version) {
			return errConsent
		}
		_, err = tx.Exec(ctx, `
			UPDATE users SET
			  phone_hash = $2, phone_enc = $3, phone_verified_at = COALESCE(phone_verified_at, now()),
			  line_user_id = COALESCE(NULLIF($4, ''), line_user_id),
			  display_name = CASE WHEN $4 <> '' THEN $5 ELSE display_name END,
			  picture_url  = CASE WHEN $4 <> '' THEN $6 ELSE picture_url END,
			  line_friend  = CASE WHEN $4 <> '' THEN COALESCE($7, line_friend) ELSE line_friend END,
			  pdpa_consent_at = CASE WHEN $8 THEN now() ELSE pdpa_consent_at END,
			  terms_version   = CASE WHEN $8 THEN $9 ELSE terms_version END,
			  offers_consent_at = CASE WHEN $10 THEN COALESCE(offers_consent_at, now()) ELSE offers_consent_at END,
			  last_login_at = now(),
			  line_seen_at = CASE WHEN $4 <> '' THEN now() ELSE line_seen_at END,
			  web_seen_at  = CASE WHEN $4 = '' THEN now() ELSE web_seen_at END,
			  joined_via   = CASE WHEN joined_via = '' THEN CASE WHEN $4 <> '' THEN 'line' ELSE 'web' END ELSE joined_via END
			WHERE id = $1`, out.UserID, in.Hash, in.Enc, line, name, picture, in.Friend, in.Terms, termsVersion, in.Offers)
		return err
	})
	if err == nil && out.MovedFrom != "" {
		s.countIn(ctx, lineMoveKey+line, 24*time.Hour) //nolint:errcheck // the move is done
	}
	return out, err
}

// POST /v1/auth/verify {code, idToken, remember, friend} (X-Login) — the
// code opens a session: a bearer token in the LINE app (idToken given), a
// cookie on the web.
func (s *Server) loginVerify(w http.ResponseWriter, r *http.Request) {
	login, ok := loginID(w, r)
	if !ok {
		return
	}
	var in struct {
		Code     string `json:"code"`
		IDToken  string `json:"idToken"`
		Remember bool   `json:"remember"`
		Friend   *bool  `json:"friend"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	ctx := r.Context()
	otpKey := "otp:l:" + login
	data, err := s.Redis.HGetAll(ctx, otpKey).Result()
	if err != nil && !errors.Is(err, redis.Nil) {
		s.internal(w, "otp load", err)
		return
	}
	if len(data) == 0 {
		writeErr(w, http.StatusBadRequest, "otp_expired", "รหัสหมดอายุ กรุณาขอรหัสใหม่")
		return
	}
	tries, err := countTry.Run(ctx, s.Redis, []string{otpKey}).Int64()
	if err != nil { // a guess that is not counted is not checked either
		s.checkUnavailable(w, "otp tries", err)
		return
	}
	if tries < 0 {
		writeErr(w, http.StatusBadRequest, "otp_expired", "รหัสหมดอายุ กรุณาขอรหัสใหม่")
		return
	}
	if tries > otpMaxTries {
		s.Redis.Del(ctx, otpKey)
		writeErr(w, http.StatusTooManyRequests, "otp_too_many_tries", "กรอกผิดหลายครั้งเกินไป กรุณาขอรหัสใหม่")
		return
	}
	var match bool
	if token := data["token"]; token != "" && s.OTP.Remote != nil {
		err := s.OTP.Remote.Verify(ctx, token, in.Code)
		if errors.Is(err, phone.ErrWrongCode) {
			s.Log.Info("otp rejected by provider", "detail", err.Error(), "codeLen", len(in.Code))
		} else if err != nil {
			s.Log.Error("verify otp", "err", err)
			writeErr(w, http.StatusBadGateway, "sms_failed", "ตรวจรหัสไม่สำเร็จชั่วคราว ลองใหม่อีกครั้ง")
			return
		}
		match = err == nil
	} else {
		match = data["h"] != "" && hmac.Equal([]byte(data["h"]), []byte(s.Phone.HashCode(login, in.Code)))
	}
	if !match {
		writeJSON(w, http.StatusBadRequest, apiError{
			Error: "otp_wrong", Message: "รหัสไม่ถูกต้อง",
			Extra: map[string]int64{"triesLeft": otpMaxTries - tries},
		})
		return
	}

	var line *auth.LineIdentity
	if in.IDToken != "" {
		id, ok := s.verifyLine(ctx, w, in.IDToken)
		if !ok {
			return
		}
		line = &id
	}
	e164 := data["phone"]
	enc, err := s.Phone.Encrypt(e164)
	if err != nil {
		s.internal(w, "encrypt phone", err)
		return
	}
	res, err := s.linkWallet(ctx, walletLink{
		Hash: s.Phone.Hash(e164), Enc: enc, Line: line, Friend: in.Friend,
		Terms: data["terms"] == "1", Offers: data["offers"] == "1",
	})
	switch {
	case errors.Is(err, errBlocked):
		s.Redis.Del(ctx, otpKey)
		writeBlocked(w)
		return
	case errors.Is(err, errConsent):
		writeErr(w, http.StatusBadRequest, "consent_required", "กรุณายอมรับข้อกำหนดการใช้งานและนโยบายความเป็นส่วนตัว")
		return
	case errors.Is(err, errLineMoves):
		s.Redis.Del(ctx, otpKey)
		writeErr(w, http.StatusTooManyRequests, "phone_change_limit",
			fmt.Sprintf("เปลี่ยนเบอร์ได้วันละ %d ครั้ง กรุณาลองใหม่พรุ่งนี้", lineMoveLimit))
		return
	case err != nil:
		s.internal(w, "link wallet", err)
		return
	}
	s.Redis.Del(ctx, otpKey)
	noteActor(w, res.UserID)
	if res.MovedFrom != "" || res.Replaced != "" {
		s.Log.Info("line moved", "user", res.UserID, "from", res.MovedFrom)
		s.audit(ctx, r, "", "customer", "customer_line_moved", res.UserID,
			map[string]any{"fromWallet": res.MovedFrom, "replacedLine": maskLineID(res.Replaced)})
	}
	// The bot check passed for this sign-in also counts for the wallet.
	if ttl, err := s.Redis.TTL(ctx, humanKey+"l:"+login).Result(); err == nil && ttl > 0 {
		s.Redis.Set(ctx, humanKey+res.UserID, "1", ttl)
	}

	u, _, err := s.loadUser(ctx, res.UserID, false)
	if err != nil {
		s.internal(w, "load user", err)
		return
	}
	web := line == nil
	lineID := ""
	if line != nil {
		lineID = line.UserID
	}
	token, until, err := s.openSession(ctx, newSession{
		UserID: res.UserID, Line: lineID, Web: web, Remember: in.Remember, Profile: !u.NeedProfile,
	})
	if err != nil {
		s.internal(w, "open session", err)
		return
	}
	out := sessionView{User: &u, ExpiresAt: &until, TurnstileSiteKey: s.turnstileSiteKey()}
	if web {
		setSessionCookie(w, token, in.Remember, s.loginRules(ctx).WebMax)
	} else {
		out.Token = token
	}
	writeJSON(w, http.StatusOK, out)
	if !web {
		s.copyLinePicture(res.UserID)
	}
}

// POST /v1/auth/logout — this browser only (both shop websites, see sessionpass.go).
func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	sess, _ := sessionFrom(r)
	if err := s.closeGroup(r.Context(), sess.UserID, sess.ID); err != nil {
		s.internal(w, "logout", err)
		return
	}
	if sess.Web {
		setSessionCookie(w, "", false, 0)
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

const birthEditLimit = 0 // the birth date is set once; a mistake goes to customer care

var ict = time.FixedZone("ICT", 7*3600)

// age in whole years on day now.
func age(birth, now time.Time) int {
	y := now.Year() - birth.Year()
	if now.Month() < birth.Month() || (now.Month() == birth.Month() && now.Day() < birth.Day()) {
		y--
	}
	return y
}

// cleanName trims a name and says whether it is one: letters (any
// language), up to max characters, no control characters.
func cleanName(s string, max int, required bool) (string, bool) {
	s = strings.Join(strings.Fields(s), " ")
	if s == "" {
		return "", !required
	}
	if utf8.RuneCountInString(s) > max {
		return "", false
	}
	letter := false
	for _, r := range s {
		if unicode.IsControl(r) || strings.ContainsRune("<>{}[]\\|@#$%^*=+~`\"", r) {
			return "", false
		}
		letter = letter || unicode.IsLetter(r)
	}
	if !letter {
		return "", false
	}
	return s, true
}

// parseBirth reads YYYY-MM-DD: a real day, not after today, at most 120 years ago.
func parseBirth(s string, now time.Time) (time.Time, bool) {
	d, err := time.ParseInLocation("2006-01-02", s, ict)
	if err != nil {
		return d, false
	}
	today := now.In(ict)
	if d.After(today) || age(d, today) > 120 {
		return d, false
	}
	return d, true
}

// PUT /v1/me/profile {firstName, lastName, birthDate?, province?}
// birthDate: optional; "" = not given (one already saved stays).
// province: optional; left out = unchanged, "" = not saying.
func (s *Server) saveProfile(w http.ResponseWriter, r *http.Request) {
	sess, _ := sessionFrom(r)
	var in struct {
		FirstName string  `json:"firstName"`
		LastName  string  `json:"lastName"`
		BirthDate string  `json:"birthDate"`
		Province  *string `json:"province"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if in.Province != nil && *in.Province != "" && !isProvince(*in.Province) {
		writeErr(w, http.StatusBadRequest, "bad_request", badProvince)
		return
	}
	first, ok1 := cleanName(in.FirstName, 60, true)
	last, ok2 := cleanName(in.LastName, 60, false)
	if !ok1 || !ok2 {
		writeErr(w, http.StatusBadRequest, "bad_name", "กรุณากรอกชื่อเป็นตัวอักษร ไม่เกิน 60 ตัว")
		return
	}
	now := time.Now()
	ctx := r.Context()
	var birth time.Time
	if in.BirthDate != "" {
		var ok bool
		if birth, ok = parseBirth(in.BirthDate, now); !ok {
			writeErr(w, http.StatusBadRequest, "bad_birth_date", "กรุณาเลือกวันเกิดให้ถูกต้อง")
			return
		}
	}
	// The minimum age is checked when a birth date is given.
	if min := s.loginRules(ctx).MinAge; min > 0 && in.BirthDate != "" && age(birth, now.In(ict)) < min {
		writeJSON(w, http.StatusForbidden, apiError{
			Error: "too_young", Message: "อายุยังไม่ถึงเกณฑ์ที่กำหนด จึงยังใช้งานไม่ได้",
			Extra: map[string]int{"minAge": min},
		})
		return
	}
	var oldBirth []byte
	var edits int
	if err := s.DB.QueryRow(ctx, `SELECT birth_date_enc, birth_date_edits FROM users WHERE id = $1`, sess.UserID).Scan(&oldBirth, &edits); err != nil {
		s.internal(w, "load profile", err)
		return
	}
	date := ""
	if in.BirthDate != "" {
		date = birth.Format("2006-01-02")
	}
	changed := date != "" && len(oldBirth) > 0 && s.decrypt(oldBirth) != date
	if changed && edits >= birthEditLimit {
		writeErr(w, http.StatusConflict, "birth_locked", "วันเกิดแก้ไขเองไม่ได้ หากไม่ถูกต้อง กรุณาติดต่อเจ้าหน้าที่")
		return
	}
	encs := make([][]byte, 3)
	for i, v := range []string{first, last, date} {
		if v == "" {
			continue
		}
		e, err := s.Phone.Encrypt(v)
		if err != nil {
			s.internal(w, "encrypt profile", err)
			return
		}
		encs[i] = e
	}
	if _, err := s.DB.Exec(ctx, `
		UPDATE users SET first_name_enc = $2, last_name_enc = $3, birth_date_enc = COALESCE($4, birth_date_enc),
		       birth_date_edits = birth_date_edits + CASE WHEN $5 THEN 1 ELSE 0 END,
		       profile_at = COALESCE(profile_at, now()),
		       province = COALESCE($6, province)
		WHERE id = $1`, sess.UserID, encs[0], encs[1], encs[2], changed, in.Province); err != nil {
		s.internal(w, "save profile", err)
		return
	}
	if err := s.profileGiven(ctx, sess.UserID); err != nil {
		s.Log.Warn("profile sessions", "err", err)
	}
	u, _, err := s.loadUser(ctx, sess.UserID, true)
	if err != nil {
		s.internal(w, "load user", err)
		return
	}
	writeJSON(w, http.StatusOK, u)
}

func (s *Server) internal(w http.ResponseWriter, what string, err error) {
	s.Log.Error(what, "err", err, "request_id", w.Header().Get("X-Request-Id"))
	writeErr(w, http.StatusInternalServerError, "internal", "ระบบขัดข้อง ลองใหม่อีกครั้ง")
}
