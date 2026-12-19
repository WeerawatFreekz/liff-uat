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
