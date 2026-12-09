package httpapi

import (
	"bytes"
	"context"
	"crypto/hmac"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/redis/go-redis/v9"

	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/auth"
	"github.com/WeerawatFreekz/liff-uat/apps/api/internal/phone"
)

type userView struct {
	Name          string `json:"name"`
	Picture       string `json:"picture"`
	PhoneVerified bool   `json:"phoneVerified"`
	Phone         string `json:"phone,omitempty"` // masked, GET /v1/me only
	Province      string `json:"province"`        // what they told us; "" = not yet
	Offers        bool   `json:"offers"`          // agreed to offers for it over LINE
}

type sessionView struct {
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expiresAt"`
	User      userView  `json:"user"`
	// Cloudflare Turnstile site key ("" = no bot check); public by design.
	TurnstileSiteKey string `json:"turnstileSiteKey"`
}

// POST /v1/auth/line {idToken} -> session. Creates the user on first visit.
func (s *Server) authLine(w http.ResponseWriter, r *http.Request) {
	var in struct {
		IDToken string `json:"idToken"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()

	id, err := s.Line.Verify(ctx, in.IDToken)
	if errors.Is(err, auth.ErrInvalidToken) {
		writeErr(w, http.StatusUnauthorized, "invalid_id_token", "ยืนยันตัวตนกับ LINE ไม่สำเร็จ กรุณาเปิดลิงก์ใหม่")
		return
	}
	if err != nil {
		s.Log.Error("line verify", "err", err)
		writeErr(w, http.StatusBadGateway, "line_unavailable", "เชื่อมต่อ LINE ไม่ได้ชั่วคราว ลองใหม่อีกครั้ง")
		return
	}

	var u userView
	var userID string
	var blocked bool
	err = s.DB.QueryRow(ctx, `
		INSERT INTO users (line_user_id, display_name, picture_url)
		VALUES ($1, $2, $3)
		ON CONFLICT (line_user_id) DO UPDATE
		  SET display_name = EXCLUDED.display_name, picture_url = EXCLUDED.picture_url
		RETURNING id::text, display_name, picture_url, phone_verified_at IS NOT NULL, province, offers_consent_at IS NOT NULL, blocked_at IS NOT NULL`,
		id.UserID, id.Name, id.Picture,
	).Scan(&userID, &u.Name, &u.Picture, &u.PhoneVerified, &u.Province, &u.Offers, &blocked)
	if err != nil {
		s.Log.Error("upsert user", "err", err)
		writeErr(w, http.StatusInternalServerError, "internal", "ระบบขัดข้อง ลองใหม่อีกครั้ง")
		return
	}
	if blocked {
		writeErr(w, http.StatusForbidden, "account_blocked", "บัญชีนี้ถูกระงับการใช้งาน กรุณาติดต่อเจ้าหน้าที่")
		return
	}
	token, exp := s.Sessions.Issue(userID, u.PhoneVerified)
	writeJSON(w, http.StatusOK, sessionView{Token: token, ExpiresAt: exp, User: u, TurnstileSiteKey: s.turnstileSiteKey()})
}

func (s *Server) turnstileSiteKey() string {
	if !s.Turnstile.Enabled() {
		return ""
	}
	return s.Turnstile.SiteKey
}

// GET /v1/me
func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	sess, _ := sessionFrom(r)
	var u userView
	var enc []byte
	err := s.DB.QueryRow(r.Context(),
		`SELECT display_name, picture_url, phone_verified_at IS NOT NULL, phone_enc, province, offers_consent_at IS NOT NULL FROM users WHERE id = $1`,
		sess.UserID).Scan(&u.Name, &u.Picture, &u.PhoneVerified, &enc, &u.Province, &u.Offers)
	if err != nil {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "กรุณาเข้าสู่ระบบใหม่")
		return
	}
	if len(enc) > 0 {
		if e164, err := s.Phone.Decrypt(enc); err == nil {
			u.Phone = phone.Mask(e164)
		}
	}
	writeJSON(w, http.StatusOK, u)
}

const (
	otpTTL        = 5 * time.Minute
	otpCooldown   = 60 * time.Second
	otpMaxTries   = 5
	otpDailyLimit = 5 // per user and per phone number

	// A verified person may move to another number, but not over and over:
	// at most this many changes in 24 hours.
	phoneChangeLimit = 2
	phoneChangeKey   = "phone:chg:"
)

// phoneChange says whether verifying hash would replace the person's current
// number, and refuses (writes the reply, returns ok=false) when it is the
// same number or the daily change limit is used up.
func (s *Server) phoneChange(ctx context.Context, w http.ResponseWriter, userID string, hash []byte) (change, ok bool) {
	var current []byte
	if err := s.DB.QueryRow(ctx, `SELECT phone_hash FROM users WHERE id = $1`, userID).Scan(&current); err != nil {
		s.internal(w, "load phone", err)
		return false, false
	}
	if len(current) == 0 {
		return false, true // first verification
	}
	if bytes.Equal(current, hash) {
		writeErr(w, http.StatusConflict, "same_phone", "เบอร์นี้ยืนยันไว้แล้ว")
		return false, false
	}
	n, err := s.Redis.Get(ctx, phoneChangeKey+userID).Int()
	if err != nil && !errors.Is(err, redis.Nil) {
		s.internal(w, "phone change count", err)
		return false, false
	}
	if n >= phoneChangeLimit {
		writeErr(w, http.StatusTooManyRequests, "phone_change_limit",
			fmt.Sprintf("เปลี่ยนเบอร์ได้วันละ %d ครั้ง กรุณาลองใหม่พรุ่งนี้", phoneChangeLimit))
		return false, false
	}
	return true, true
}

// POST /v1/phone/otp {phone, consent}
func (s *Server) requestOTP(w http.ResponseWriter, r *http.Request) {
	sess, _ := sessionFrom(r)
	var in struct {
		Phone   string `json:"phone"`
		Consent bool   `json:"consent"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if !in.Consent {
		writeErr(w, http.StatusBadRequest, "consent_required", "กรุณายอมรับการเก็บข้อมูลเบอร์โทรศัพท์")
		return
	}
	// Bots must not be able to spend our SMS credit.
	if !s.isHuman(r.Context(), sess.UserID) {
		writeHumanRequired(w)
		return
	}
	e164, err := phone.Normalize(in.Phone)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid_phone", "กรุณากรอกเบอร์มือถือไทย 10 หลัก เช่น 0812345678")
		return
	}
	ctx := r.Context()
	hash := s.Phone.Hash(e164)

	// Refuse before spending an SMS if another account owns this number.
	var taken bool
	if err := s.DB.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM users WHERE phone_hash = $1 AND id <> $2)`, hash, sess.UserID,
	).Scan(&taken); err != nil {
		s.internal(w, "check phone", err)
		return
	}
	if taken {
		writeErr(w, http.StatusConflict, "phone_taken", "เบอร์นี้ถูกใช้ยืนยันกับบัญชี LINE อื่นแล้ว")
		return
	}
	// Changing number: refuse before spending an SMS when over the limit.
	if _, ok := s.phoneChange(ctx, w, sess.UserID, hash); !ok {
		return
	}

	// Abuse limits: one SMS per minute, a few per day per user and per number.
	cdKey := "otp:cd:" + sess.UserID
	ok, err := s.Redis.SetNX(ctx, cdKey, "1", otpCooldown).Result()
	if err != nil {
		s.internal(w, "otp cooldown", err)
		return
	}
	if !ok {
		ttl, _ := s.Redis.TTL(ctx, cdKey).Result()
		writeJSON(w, http.StatusTooManyRequests, apiError{
			Error: "otp_cooldown", Message: "กรุณารอสักครู่ก่อนขอรหัสใหม่",
			Extra: map[string]int{"retryAfter": int(ttl.Seconds())},
		})
		return
	}
	for _, key := range []string{"otp:day:u:" + sess.UserID, fmt.Sprintf("otp:day:p:%x", hash)} {
		n, err := s.Redis.Incr(ctx, key).Result()
		if err != nil {
			s.internal(w, "otp daily", err)
			return
		}
		if n == 1 {
			s.Redis.Expire(ctx, key, 24*time.Hour)
		}
		if n > otpDailyLimit {
			writeErr(w, http.StatusTooManyRequests, "otp_daily_limit", "ขอรหัสเกินจำนวนที่กำหนดวันนี้ ลองใหม่พรุ่งนี้")
			return
		}
	}

	// Either ThaiBulkSMS OTP Manager makes and checks the PIN (we keep its
	// token), or we make the code, keep only its hash and send it by SMS.
	fields := []any{"phone", e164, "tries", 0}
	var ref string
	if s.OTP.Remote != nil {
		token, r, err := s.OTP.Remote.Request(ctx, e164)
		s.smsResult(ctx, err)
		ref = r
		if errors.Is(err, phone.ErrRateLimited) {
			s.Log.Warn("request otp", "err", err, "to", phone.Mask(e164))
			writeErr(w, http.StatusTooManyRequests, "otp_rate_limited", "ขอรหัสบ่อยเกินไป กรุณารอ 10 นาทีแล้วลองใหม่")
			return
		}
		if err != nil {
			s.Redis.Del(ctx, cdKey)
			s.Log.Error("request otp", "err", err, "to", phone.Mask(e164))
			writeErr(w, http.StatusBadGateway, "sms_failed", "ส่ง SMS ไม่สำเร็จ ลองใหม่อีกครั้ง")
			return
		}
		fields = append(fields, "token", token)
	} else {
		code, err := phone.NewCode(s.OTPFixedCode)
		if err != nil {
			s.internal(w, "otp code", err)
			return
		}
		// Short on purpose: a Thai SMS holds 70 characters; longer costs 2 credits.
		text := "รหัส OTP: %s ใช้ได้ 5 นาที ห้ามบอกผู้อื่น"
		if langOf(r) != "" {
			text = "OTP: %s (valid 5 minutes). Do not share this code."
		}
		msg := fmt.Sprintf(text, code)
		err = s.OTP.SMS.Send(ctx, e164, msg)
		s.smsResult(ctx, err)
		if err != nil {
			s.Redis.Del(ctx, cdKey)
			s.Log.Error("send sms", "err", err, "to", phone.Mask(e164))
			writeErr(w, http.StatusBadGateway, "sms_failed", "ส่ง SMS ไม่สำเร็จ ลองใหม่อีกครั้ง")
			return
		}
		fields = append(fields, "h", s.Phone.HashCode(sess.UserID, code))
	}

	otpKey := "otp:" + sess.UserID
	pipe := s.Redis.TxPipeline()
	pipe.Del(ctx, otpKey)
	pipe.HSet(ctx, otpKey, fields...)
	pipe.Expire(ctx, otpKey, otpTTL)
	if _, err := pipe.Exec(ctx); err != nil {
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

// POST /v1/phone/verify {code} -> new session with phoneVerified=true
func (s *Server) verifyOTP(w http.ResponseWriter, r *http.Request) {
	sess, _ := sessionFrom(r)
	var in struct {
		Code string `json:"code"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	ctx := r.Context()
	otpKey := "otp:" + sess.UserID

	data, err := s.Redis.HGetAll(ctx, otpKey).Result()
	if err != nil && !errors.Is(err, redis.Nil) {
		s.internal(w, "otp load", err)
		return
	}
	if len(data) == 0 {
		writeErr(w, http.StatusBadRequest, "otp_expired", "รหัสหมดอายุ กรุณาขอรหัสใหม่")
		return
	}
	tries, _ := s.Redis.HIncrBy(ctx, otpKey, "tries", 1).Result()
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
		match = data["h"] != "" && hmac.Equal([]byte(data["h"]), []byte(s.Phone.HashCode(sess.UserID, in.Code)))
	}
	if !match {
		writeJSON(w, http.StatusBadRequest, apiError{
			Error: "otp_wrong", Message: "รหัสไม่ถูกต้อง",
			Extra: map[string]int64{"triesLeft": otpMaxTries - tries},
		})
		return
	}

	e164 := data["phone"]
	change, ok := s.phoneChange(ctx, w, sess.UserID, s.Phone.Hash(e164))
	if !ok {
		s.Redis.Del(ctx, otpKey)
		return
	}
	enc, err := s.Phone.Encrypt(e164)
	if err != nil {
		s.internal(w, "encrypt phone", err)
		return
	}
	var u userView
	err = s.DB.QueryRow(ctx, `
		UPDATE users SET phone_hash = $2, phone_enc = $3,
		       phone_verified_at = now(), pdpa_consent_at = COALESCE(pdpa_consent_at, now())
		WHERE id = $1
		RETURNING display_name, picture_url, province, offers_consent_at IS NOT NULL`, sess.UserID, s.Phone.Hash(e164), enc,
	).Scan(&u.Name, &u.Picture, &u.Province, &u.Offers)
	if isUniqueViolation(err) {
		writeErr(w, http.StatusConflict, "phone_taken", "เบอร์นี้ถูกใช้ยืนยันกับบัญชี LINE อื่นแล้ว")
		return
	}
	if errors.Is(err, pgx.ErrNoRows) {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "กรุณาเข้าสู่ระบบใหม่")
		return
	}
	if err != nil {
		s.internal(w, "save phone", err)
		return
	}
	s.Redis.Del(ctx, otpKey)
	if change {
		key := phoneChangeKey + sess.UserID
		if n, err := s.Redis.Incr(ctx, key).Result(); err == nil && n == 1 {
			s.Redis.Expire(ctx, key, 24*time.Hour)
		}
		s.Log.Info("phone changed", "user", sess.UserID, "to", phone.Mask(e164))
	}

	u.PhoneVerified = true
	token, exp := s.Sessions.Issue(sess.UserID, true)
	writeJSON(w, http.StatusOK, sessionView{Token: token, ExpiresAt: exp, User: u})
}

func (s *Server) internal(w http.ResponseWriter, what string, err error) {
	s.Log.Error(what, "err", err)
	writeErr(w, http.StatusInternalServerError, "internal", "ระบบขัดข้อง ลองใหม่อีกครั้ง")
}
