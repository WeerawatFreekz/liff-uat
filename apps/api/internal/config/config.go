// Package config reads all runtime settings from environment variables,
// so the same image runs unchanged on a laptop, a single VPS or a cluster.
package config

import (
	"encoding/base64"
	"fmt"
	"os"
	"strings"
	"time"
)

type Config struct {
	Env         string // development | production
	HTTPAddr    string
	DatabaseURL string
	RedisAddr   string
	RedisPass   string

	// LINE channel IDs whose ID tokens are accepted (LINE MINI App has one
	// per stage: Developing, Review, Published). Comma separated.
	LineChannelIDs []string

	SessionSecret []byte // signs session tokens
	DataKey       []byte // 32 bytes: encrypts and hashes phone numbers
	AdminToken    string // optional: bearer token for scripts calling /v1/admin/*
	AdminURL      string // admin console address, used in setup links
	AdminIssuer   string // name shown in authenticator apps

	// OTP delivery: console (logs the code, UAT only) |
	// thaibulksms-otp (OTP Manager App Key/Secret) | thaibulksms-sms (SMS API key) |
	// boostsms-otp (BoostSMS OTP API) | boostsms-sms (BoostSMS SMS API + sender name)
	OTPProvider  string
	OTPFixedCode string // test only, console provider: every OTP is this code

	SMSKey, SMSSecret, SMSSender string // ThaiBulkSMS credentials (backend .env only)
	BoostKey, BoostSender        string // BoostSMS API key and sender name (backend .env only)

	// Cloudflare Turnstile bot check; off when the secret is empty.
	TurnstileSiteKey, TurnstileSecret, TurnstileHostname string

	// Test only: accept "dev:<lineUserId>" instead of a real LINE ID token.
	AuthDevBypass bool

	ShutdownTimeout time.Duration
}

func Load() (Config, error) {
	c := Config{
		Env:               getenv("APP_ENV", "development"),
		HTTPAddr:          getenv("HTTP_ADDR", ":8080"),
		DatabaseURL:       os.Getenv("DATABASE_URL"),
		RedisAddr:         getenv("REDIS_ADDR", "redis:6379"),
		RedisPass:         os.Getenv("REDIS_PASSWORD"),
		AdminToken:        os.Getenv("ADMIN_TOKEN"),
		AdminURL:          strings.TrimRight(getenv("ADMIN_URL", "https://admin.localhost"), "/"),
		AdminIssuer:       getenv("ADMIN_TOTP_ISSUER", "Platform Admin"),
		OTPProvider:       getenv("OTP_PROVIDER", "console"),
		OTPFixedCode:      os.Getenv("OTP_FIXED_CODE"),
		AuthDevBypass:     os.Getenv("AUTH_DEV_BYPASS") == "true",
		SMSKey:            os.Getenv("THAIBULKSMS_KEY"),
		SMSSecret:         os.Getenv("THAIBULKSMS_SECRET"),
		SMSSender:         os.Getenv("THAIBULKSMS_SENDER"),
		BoostKey:          os.Getenv("BOOSTSMS_API_KEY"),
		BoostSender:       os.Getenv("BOOSTSMS_SENDER"),
		TurnstileSiteKey:  os.Getenv("TURNSTILE_SITE_KEY"),
		TurnstileSecret:   os.Getenv("TURNSTILE_SECRET_KEY"),
		TurnstileHostname: os.Getenv("TURNSTILE_HOSTNAME"),
		ShutdownTimeout:   15 * time.Second,
	}
	for _, id := range strings.Split(os.Getenv("LINE_CHANNEL_IDS"), ",") {
		if id = strings.TrimSpace(id); id != "" {
			c.LineChannelIDs = append(c.LineChannelIDs, id)
		}
	}

	if c.DatabaseURL == "" {
		return c, fmt.Errorf("DATABASE_URL is required")
	}
	c.SessionSecret = []byte(os.Getenv("SESSION_SECRET"))
	if len(c.SessionSecret) < 32 {
		return c, fmt.Errorf("SESSION_SECRET must be at least 32 characters")
	}
	key, err := base64.StdEncoding.DecodeString(os.Getenv("DATA_KEY"))
	if err != nil || len(key) != 32 {
		return c, fmt.Errorf("DATA_KEY must be 32 random bytes, base64 encoded (openssl rand -base64 32)")
	}
	c.DataKey = key

	// Test shortcuts must never reach production.
	if c.Env == "production" && (c.AuthDevBypass || c.OTPFixedCode != "") {
		return c, fmt.Errorf("AUTH_DEV_BYPASS and OTP_FIXED_CODE are not allowed when APP_ENV=production")
	}
	if (c.TurnstileSecret == "") != (c.TurnstileSiteKey == "") {
		return c, fmt.Errorf("set both TURNSTILE_SITE_KEY and TURNSTILE_SECRET_KEY, or neither")
	}
	// Cloudflare's dummy test keys pass every request: never in production.
	if c.Env == "production" && strings.Contains(c.TurnstileSecret, "0000000000000000000000000000000") {
		return c, fmt.Errorf("TURNSTILE_SECRET_KEY is a Cloudflare test key; use the widget's real secret in production")
	}
	switch c.OTPProvider {
	case "console":
		if c.Env == "production" {
			return c, fmt.Errorf("OTP_PROVIDER=console only logs codes; pick a real provider for production")
		}
	case "thaibulksms-otp", "thaibulksms-sms":
		if c.SMSKey == "" || c.SMSSecret == "" {
			return c, fmt.Errorf("OTP_PROVIDER=%s needs THAIBULKSMS_KEY and THAIBULKSMS_SECRET", c.OTPProvider)
		}
		if c.OTPProvider == "thaibulksms-sms" && c.SMSSender == "" {
			return c, fmt.Errorf("OTP_PROVIDER=thaibulksms-sms needs THAIBULKSMS_SENDER (an approved sender name)")
		}
	case "boostsms-otp", "boostsms-sms":
		if c.BoostKey == "" {
			return c, fmt.Errorf("OTP_PROVIDER=%s needs BOOSTSMS_API_KEY", c.OTPProvider)
		}
		if c.OTPProvider == "boostsms-sms" && c.BoostSender == "" {
			return c, fmt.Errorf("OTP_PROVIDER=boostsms-sms needs BOOSTSMS_SENDER (an approved sender name)")
		}
	default:
		return c, fmt.Errorf("unknown OTP_PROVIDER %q", c.OTPProvider)
	}
	if !c.AuthDevBypass && len(c.LineChannelIDs) == 0 {
		return c, fmt.Errorf("LINE_CHANNEL_IDS is required (comma separated channel IDs)")
	}
	return c, nil
}

func getenv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
