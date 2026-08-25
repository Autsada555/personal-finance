package config

import (
	"strings"
	"testing"
)

func TestLoadUsesSafeDevelopmentDefaults(t *testing.T) {
	values := map[string]string{
		"DATABASE_URL": "postgres://user:pass@localhost:5432/finance?sslmode=disable",
		"JWT_SECRET":   strings.Repeat("x", 32),
	}
	cfg, err := Load(func(key string) string { return values[key] })
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.Environment != "development" || cfg.CookieSecure {
		t.Fatalf("unexpected development defaults: %+v", cfg)
	}
	if cfg.AccessTokenTTL.String() != "15m0s" {
		t.Fatalf("unexpected access token TTL: %s", cfg.AccessTokenTTL)
	}
}

func TestLoadRejectsUnsafeProductionConfiguration(t *testing.T) {
	values := map[string]string{
		"APP_ENV":       "production",
		"DATABASE_URL":  "postgres://user:pass@db:5432/finance",
		"JWT_SECRET":    insecureExampleSecret,
		"WEB_ORIGIN":    "http://finance.example.com",
		"COOKIE_SECURE": "false",
	}
	_, err := Load(func(key string) string { return values[key] })
	if err == nil {
		t.Fatal("Load() expected production validation error")
	}
}

func TestLoadRejectsInvalidURLsAndTTLs(t *testing.T) {
	tests := []map[string]string{
		{"DATABASE_URL": "not-a-url", "JWT_SECRET": strings.Repeat("x", 32)},
		{"DATABASE_URL": "postgres://u:p@db/x", "JWT_SECRET": strings.Repeat("x", 32), "REDIS_URL": "http://redis"},
		{"DATABASE_URL": "postgres://u:p@db/x", "JWT_SECRET": strings.Repeat("x", 32), "ACCESS_TOKEN_TTL": "2h"},
	}
	for _, values := range tests {
		if _, err := Load(func(key string) string { return values[key] }); err == nil {
			t.Fatalf("Load() expected error for values %#v", values)
		}
	}
}
