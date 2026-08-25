package config

import (
	"errors"
	"fmt"
	"net/mail"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const insecureExampleSecret = "replace-this-development-secret-with-at-least-32-characters"

type LookupFunc func(string) string

type Config struct {
	Environment     string
	HTTPAddr        string
	WebOrigin       string
	DatabaseURL     string
	RedisURL        string
	JWTSecret       string
	AccessTokenTTL  time.Duration
	RefreshTokenTTL time.Duration
	CookieSecure    bool
	CookieDomain    string
	StorageDriver   string
	StoragePath     string
	AIEnabled       bool
	AIServiceURL    string
	SMTPHost        string
	SMTPPort        int
	SMTPUsername    string
	SMTPPassword    string
	SMTPFrom        string
}

func Load(lookup LookupFunc) (Config, error) {
	cfg := Config{
		Environment:   defaultValue(lookup("APP_ENV"), "development"),
		HTTPAddr:      defaultValue(lookup("HTTP_ADDR"), ":8080"),
		WebOrigin:     defaultValue(lookup("WEB_ORIGIN"), "http://localhost:5173"),
		DatabaseURL:   strings.TrimSpace(lookup("DATABASE_URL")),
		RedisURL:      strings.TrimSpace(lookup("REDIS_URL")),
		JWTSecret:     lookup("JWT_SECRET"),
		CookieDomain:  strings.TrimSpace(lookup("COOKIE_DOMAIN")),
		StorageDriver: defaultValue(lookup("STORAGE_DRIVER"), "local"),
		StoragePath:   defaultValue(lookup("STORAGE_LOCAL_PATH"), "./data/storage"),
		AIServiceURL:  defaultValue(lookup("AI_SERVICE_URL"), "http://localhost:8000"),
		SMTPHost:      strings.TrimSpace(lookup("SMTP_HOST")),
		SMTPUsername:  strings.TrimSpace(lookup("SMTP_USERNAME")),
		SMTPPassword:  lookup("SMTP_PASSWORD"),
		SMTPFrom:      strings.TrimSpace(lookup("SMTP_FROM")),
	}

	var err error
	if cfg.AccessTokenTTL, err = durationValue(lookup("ACCESS_TOKEN_TTL"), 15*time.Minute); err != nil {
		return Config{}, fmt.Errorf("ACCESS_TOKEN_TTL: %w", err)
	}
	if cfg.RefreshTokenTTL, err = durationValue(lookup("REFRESH_TOKEN_TTL"), 30*24*time.Hour); err != nil {
		return Config{}, fmt.Errorf("REFRESH_TOKEN_TTL: %w", err)
	}
	if cfg.CookieSecure, err = boolValue(lookup("COOKIE_SECURE"), cfg.Environment == "production"); err != nil {
		return Config{}, fmt.Errorf("COOKIE_SECURE: %w", err)
	}
	if cfg.AIEnabled, err = boolValue(lookup("AI_ENABLED"), false); err != nil {
		return Config{}, fmt.Errorf("AI_ENABLED: %w", err)
	}
	if cfg.SMTPPort, err = intValue(lookup("SMTP_PORT"), 587); err != nil {
		return Config{}, fmt.Errorf("SMTP_PORT: %w", err)
	}

	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func (c Config) Validate() error {
	if c.Environment != "development" && c.Environment != "test" && c.Environment != "production" {
		return fmt.Errorf("APP_ENV must be development, test, or production")
	}
	if strings.TrimSpace(c.DatabaseURL) == "" {
		return errors.New("DATABASE_URL is required")
	}
	if err := validateURL(c.DatabaseURL, "postgres", "postgresql"); err != nil {
		return fmt.Errorf("DATABASE_URL: %w", err)
	}
	if c.RedisURL != "" {
		if err := validateURL(c.RedisURL, "redis", "rediss"); err != nil {
			return fmt.Errorf("REDIS_URL: %w", err)
		}
	}
	if len(c.JWTSecret) < 32 {
		return errors.New("JWT_SECRET must contain at least 32 characters")
	}
	if c.AccessTokenTTL <= 0 || c.AccessTokenTTL > time.Hour {
		return errors.New("ACCESS_TOKEN_TTL must be greater than zero and at most 1h")
	}
	if c.RefreshTokenTTL < time.Hour || c.RefreshTokenTTL > 365*24*time.Hour {
		return errors.New("REFRESH_TOKEN_TTL must be between 1h and 8760h")
	}
	if c.StorageDriver != "local" && c.StorageDriver != "s3" {
		return errors.New("STORAGE_DRIVER must be local or s3")
	}
	if c.StorageDriver == "local" && strings.TrimSpace(c.StoragePath) == "" {
		return errors.New("STORAGE_LOCAL_PATH is required for local storage")
	}
	if c.AIEnabled {
		if err := validateURL(c.AIServiceURL, "http", "https"); err != nil {
			return fmt.Errorf("AI_SERVICE_URL: %w", err)
		}
	}
	if c.SMTPHost != "" {
		if c.SMTPPort < 1 || c.SMTPPort > 65535 {
			return errors.New("SMTP_PORT must be between 1 and 65535")
		}
		if _, err := mail.ParseAddress(c.SMTPFrom); err != nil {
			return errors.New("SMTP_FROM must be a valid email address")
		}
		if (c.SMTPUsername == "") != (c.SMTPPassword == "") {
			return errors.New("SMTP_USERNAME and SMTP_PASSWORD must be configured together")
		}
	}
	if c.Environment == "production" {
		if c.JWTSecret == insecureExampleSecret {
			return errors.New("JWT_SECRET must not use the example value in production")
		}
		if !c.CookieSecure {
			return errors.New("COOKIE_SECURE must be true in production")
		}
		if !strings.HasPrefix(c.WebOrigin, "https://") {
			return errors.New("WEB_ORIGIN must use https in production")
		}
	}
	return nil
}

func defaultValue(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return strings.TrimSpace(value)
}

func durationValue(value string, fallback time.Duration) (time.Duration, error) {
	if strings.TrimSpace(value) == "" {
		return fallback, nil
	}
	return time.ParseDuration(value)
}

func boolValue(value string, fallback bool) (bool, error) {
	if strings.TrimSpace(value) == "" {
		return fallback, nil
	}
	return strconv.ParseBool(value)
}

func intValue(value string, fallback int) (int, error) {
	if strings.TrimSpace(value) == "" {
		return fallback, nil
	}
	return strconv.Atoi(value)
}

func validateURL(raw string, schemes ...string) error {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" {
		return errors.New("must be an absolute URL")
	}
	for _, scheme := range schemes {
		if parsed.Scheme == scheme {
			return nil
		}
	}
	return fmt.Errorf("unsupported scheme %q", parsed.Scheme)
}
