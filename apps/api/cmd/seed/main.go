package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/srkcp/personal-finance/apps/api/internal/config"
	"github.com/srkcp/personal-finance/apps/api/internal/identity"
	"github.com/srkcp/personal-finance/apps/api/internal/platform/database"
)

func main() {
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		fmt.Fprintln(os.Stderr, "invalid configuration:", err)
		os.Exit(1)
	}
	if cfg.Environment == "production" {
		fmt.Fprintln(os.Stderr, "development seed is disabled in production")
		os.Exit(1)
	}
	email := envDefault("DEMO_USER_EMAIL", "demo@example.com")
	password := envDefault("DEMO_USER_PASSWORD", "demo-password-change-me")
	ctx := context.Background()
	pool, err := database.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		fmt.Fprintln(os.Stderr, "database unavailable:", err)
		os.Exit(1)
	}
	defer pool.Close()
	tokens, _ := identity.NewTokenManager(cfg.JWTSecret, cfg.AccessTokenTTL, cfg.RefreshTokenTTL)
	service := identity.NewService(identity.NewPostgresRepository(pool), tokens)
	_, err = service.Register(ctx, identity.RegisterInput{Email: email, Password: password, DisplayName: "Demo User", UserAgent: "seed", IPAddress: "127.0.0.1"})
	if errors.Is(err, identity.ErrEmailExists) {
		fmt.Println("demo user already exists:", email)
		return
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "seed failed:", err)
		os.Exit(1)
	}
	fmt.Println("created development-only demo user:", email)
}

func envDefault(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}
