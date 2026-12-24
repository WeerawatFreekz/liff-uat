package config

import (
	"slices"
	"testing"
)

func TestExamplePasswords(t *testing.T) {
	c := Config{DatabaseURL: "postgres://app_user:change-me-app@pgbouncer:5432/platform", RedisPass: "r4nd0m"}
	if got := c.ExamplePasswords(); !slices.Equal(got, []string{"APP_DB_PASSWORD"}) {
		t.Errorf("got %v", got)
	}
	if got := (Config{DatabaseURL: "postgres://app_user:x@pgbouncer:5432/platform"}).ExamplePasswords(); len(got) != 0 {
		t.Errorf("got %v", got)
	}
}

func TestEnvironments(t *testing.T) {
	base := map[string]string{
		"DATABASE_URL": "postgres://x", "DATA_KEY": "AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8=",
		"LINE_CHANNEL_IDS": "1", "OTP_PROVIDER": "boostsms-otp", "BOOSTSMS_API_KEY": "k",
		"AUTH_DEV_BYPASS": "", "OTP_FIXED_CODE": "", "TURNSTILE_SITE_KEY": "", "TURNSTILE_SECRET_KEY": "",
		"R2_BUCKET": "", "RESEND_API_KEY": "", "OTP_PER_HOUR": "", "OTP_PER_DAY": "", "OTP_PER_MONTH": "",
	}
	for _, c := range []struct {
		name  string
		set   map[string]string
		local bool // fine in development
		out   bool // fine in uat and production
	}{
		{"real settings", nil, true, true},
		{"dev login", map[string]string{"AUTH_DEV_BYPASS": "true"}, true, false},
		{"fixed code", map[string]string{"OTP_FIXED_CODE": "123456"}, true, false},
		{"console sms", map[string]string{"OTP_PROVIDER": "console"}, true, false},
		{"turnstile test key", map[string]string{"TURNSTILE_SITE_KEY": "s", "TURNSTILE_SECRET_KEY": "1x0000000000000000000000000000000AA"}, true, false},
		{"no ceiling", map[string]string{"OTP_PER_DAY": "0", "OTP_PER_MONTH": "0"}, true, true},
		{"bad day", map[string]string{"OTP_PER_DAY": "many"}, false, false},
		{"negative month", map[string]string{"OTP_PER_MONTH": "-1"}, false, false},
	} {
		for env, want := range map[string]bool{"development": c.local, "uat": c.out, "production": c.out, "UAT": false, "staging": false} {
			t.Run(c.name+"/"+env, func(t *testing.T) {
				for k, v := range base {
					t.Setenv(k, v)
				}
				for k, v := range c.set {
					t.Setenv(k, v)
				}
				t.Setenv("APP_ENV", env)
				got, err := Load()
				if (err == nil) != want {
					t.Errorf("ok=%v, want %v: %v", err == nil, want, err)
				}
				if c.set == nil && want && (got.OTPPerDay != 2000 || got.OTPPerMonth != 20000) {
					t.Errorf("ceilings %d %d", got.OTPPerDay, got.OTPPerMonth)
				}
			})
		}
	}
}
