// Package config reads all runtime settings from environment variables,
// so the same image runs unchanged on a laptop, a single VPS or a cluster.
package config

import (
	"encoding/base64"
	"fmt"
	"os"
	"strconv"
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

	DataKey     []byte // 32 bytes: encrypts and hashes phone numbers
	AdminToken  string // optional: bearer token for scripts calling /v1/admin/*
	AdminURL    string // admin console address, used in setup links
	AdminIssuer string // name shown in authenticator apps

	// OTP delivery: console (logs the code, UAT only) |
	// thaibulksms-otp (OTP Manager App Key/Secret) | thaibulksms-sms (SMS API key) |
	// boostsms-otp (BoostSMS OTP API) | boostsms-sms (BoostSMS SMS API + sender name)
	OTPProvider  string
	OTPFixedCode string // test only, console provider: every OTP is this code
	OTPPerHour   int    // most codes sent in an hour, all customers together; 0 = no limit
	OTPPerDay    int    // the same for a day and a month, Thai time
	OTPPerMonth  int

	SMSKey, SMSSecret, SMSSender string // ThaiBulkSMS credentials (backend .env only)
	BoostKey, BoostSender        string // BoostSMS API key and sender name (backend .env only)

	// Cloudflare Turnstile bot check; off when the secret is empty.
	TurnstileSiteKey, TurnstileSecret, TurnstileHostname string

	// Image uploads to Cloudflare R2 (S3 API); off when R2_BUCKET is empty.
	// ImageURL is the bucket's custom domain, e.g. https://img.example.com.
	R2AccountID, R2AccessKey, R2SecretKey, R2Bucket, ImageURL string

	// Search by meaning: any OpenAI-style embeddings service on our network
	// (BGE-M3). Off when EMBED_URL is empty.
	EmbedURL, EmbedModel string
	// Long search texts are read by a language model first, through any
	// OpenAI-style chat API: Typhoon (default), another hosted API, or a model
	// on our own machines (LLM_URL without a key). Off when neither a key nor
	// LLM_URL is set. TYPHOON_* still work for older .env files.
	LLMURL, LLMKey, LLMModel string
	LLMEffort                string // reasoning models (gpt-5 nano): "" = minimal
	// More models behind the first, asked in order when it is down or slow:
	// LLM_2_URL / LLM_2_API_KEY / LLM_2_MODEL / LLM_2_REASONING_EFFORT, then
	// LLM_3_*. Each needs its URL and model.
	LLMMore []LLM

	// Email reports through the Resend API; off when RESEND_API_KEY is empty.
	// ReportFrom: the sender, on a domain verified at Resend,
	// e.g. "รายงาน <reports@example.com>".
	ResendKey, ResendURL, ReportFrom string

	// Test only: accept "dev:<lineUserId>" instead of a real LINE ID token.
	AuthDevBypass bool

	WebURL    string // the customers' app on the web
	LiffID    string // the app in LINE; "" = shops' links open the web app
	VendorURL string // the shops' back office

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
		WebURL:            strings.TrimRight(getenv("WEB_URL", "https://app.localhost"), "/"),
		LiffID:            os.Getenv("LIFF_ID"),
		VendorURL:         strings.TrimRight(getenv("VENDOR_URL", "https://vendor.localhost"), "/"),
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
		R2AccountID:       os.Getenv("R2_ACCOUNT_ID"),
		R2AccessKey:       os.Getenv("R2_ACCESS_KEY_ID"),
		R2SecretKey:       os.Getenv("R2_SECRET_ACCESS_KEY"),
		R2Bucket:          os.Getenv("R2_BUCKET"),
		ImageURL:          strings.TrimRight(os.Getenv("IMAGE_PUBLIC_URL"), "/"),
		EmbedURL:          strings.TrimRight(os.Getenv("EMBED_URL"), "/"),
		EmbedModel:        getenv("EMBED_MODEL", "BAAI/bge-m3"),
		LLMURL:            strings.TrimRight(getenv("LLM_URL", os.Getenv("TYPHOON_URL")), "/"),
		LLMKey:            getenv("LLM_API_KEY", os.Getenv("TYPHOON_API_KEY")),
		LLMModel:          getenv("LLM_MODEL", getenv("TYPHOON_MODEL", "typhoon-v2.5-30b-a3b-instruct")),
		LLMEffort:         os.Getenv("LLM_REASONING_EFFORT"),
		LLMMore:           moreLLMs(),
		ResendKey:         os.Getenv("RESEND_API_KEY"),
		ResendURL:         strings.TrimRight(getenv("RESEND_URL", "https://api.resend.com"), "/"),
		ReportFrom:        os.Getenv("REPORT_FROM"),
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
	// A name nobody knows must not switch the checks below off.
	switch c.Env {
	case "development", "uat", "production":
	default:
		return c, fmt.Errorf("APP_ENV must be development, uat or production, not %q", c.Env)
	}
	for _, v := range []struct {
		name, def string
		to        *int
	}{{"OTP_PER_HOUR", "2000", &c.OTPPerHour}, {"OTP_PER_DAY", "2000", &c.OTPPerDay}, {"OTP_PER_MONTH", "20000", &c.OTPPerMonth}} {
		n, err := strconv.Atoi(getenv(v.name, v.def))
		if err != nil || n < 0 {
			return c, fmt.Errorf("%s must be a number, 0 = no limit", v.name)
		}
		*v.to = n
	}
	key, err := base64.StdEncoding.DecodeString(os.Getenv("DATA_KEY"))
	if err != nil || len(key) != 32 {
		return c, fmt.Errorf("DATA_KEY must be 32 random bytes, base64 encoded (openssl rand -base64 32)")
	}
	c.DataKey = key

	// Test shortcuts are for a developer's own machine only.
	if c.Strict() && (c.AuthDevBypass || c.OTPFixedCode != "") {
		return c, fmt.Errorf("AUTH_DEV_BYPASS and OTP_FIXED_CODE are only allowed when APP_ENV=development")
	}
	if c.ResendKey != "" && c.ReportFrom == "" {
		return c, fmt.Errorf("RESEND_API_KEY is set: also set REPORT_FROM, an address on a domain verified at Resend")
	}
	if (c.TurnstileSecret == "") != (c.TurnstileSiteKey == "") {
		return c, fmt.Errorf("set both TURNSTILE_SITE_KEY and TURNSTILE_SECRET_KEY, or neither")
	}
	// Cloudflare's dummy test keys pass every request: development only.
	if c.Strict() && strings.Contains(c.TurnstileSecret, "0000000000000000000000000000000") {
		return c, fmt.Errorf("TURNSTILE_SECRET_KEY is a Cloudflare test key; it is only allowed when APP_ENV=development")
	}
	switch c.OTPProvider {
	case "console":
		if c.Strict() {
			return c, fmt.Errorf("OTP_PROVIDER=console only logs codes; it is only allowed when APP_ENV=development")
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
	if c.R2Bucket != "" {
		if c.R2AccountID == "" || c.R2AccessKey == "" || c.R2SecretKey == "" || !strings.HasPrefix(c.ImageURL, "https://") {
			return c, fmt.Errorf("R2_BUCKET needs R2_ACCOUNT_ID, R2_ACCESS_KEY_ID, R2_SECRET_ACCESS_KEY and IMAGE_PUBLIC_URL (https://)")
		}
	}
	if !c.AuthDevBypass && len(c.LineChannelIDs) == 0 {
		return c, fmt.Errorf("LINE_CHANNEL_IDS is required (comma separated channel IDs)")
	}
	return c, nil
}

// Strict: people from outside can reach it. UAT gets the same checks as
// production.
func (c Config) Strict() bool { return c.Env != "development" }

// ExamplePasswords names the settings that still hold a password from an old
// .env.example, which is public. Names only, never the values.
func (c Config) ExamplePasswords() []string {
	var out []string
	for _, v := range []struct{ name, value string }{
		{"APP_DB_PASSWORD", c.DatabaseURL}, {"REDIS_PASSWORD", c.RedisPass}, {"ADMIN_TOKEN", c.AdminToken},
	} {
		if strings.Contains(v.value, "change-me") {
			out = append(out, v.name)
		}
	}
	return out
}

// R2Endpoint is the bucket's S3 API address. R2_ENDPOINT overrides it (tests).
func (c Config) R2Endpoint() string {
	if v := os.Getenv("R2_ENDPOINT"); v != "" {
		return v
	}
	return "https://" + c.R2AccountID + ".r2.cloudflarestorage.com"
}

func getenv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

// LLM: one more language model for search, behind the first.
type LLM struct{ URL, Key, Model, Effort string }

func moreLLMs() []LLM {
	var out []LLM
	for _, n := range []string{"2", "3"} {
		m := LLM{
			URL:    strings.TrimRight(os.Getenv("LLM_"+n+"_URL"), "/"),
			Key:    os.Getenv("LLM_" + n + "_API_KEY"),
			Model:  os.Getenv("LLM_" + n + "_MODEL"),
			Effort: os.Getenv("LLM_" + n + "_REASONING_EFFORT"),
		}
		if m.URL != "" && m.Model != "" {
			out = append(out, m)
		}
	}
	return out
}
