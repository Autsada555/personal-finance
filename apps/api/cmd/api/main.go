package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/srkcp/personal-finance/apps/api/internal/calculators"
	"github.com/srkcp/personal-finance/apps/api/internal/catalog"
	"github.com/srkcp/personal-finance/apps/api/internal/config"
	"github.com/srkcp/personal-finance/apps/api/internal/dataexchange"
	"github.com/srkcp/personal-finance/apps/api/internal/identity"
	"github.com/srkcp/personal-finance/apps/api/internal/ledger"
	"github.com/srkcp/personal-finance/apps/api/internal/notifications"
	"github.com/srkcp/personal-finance/apps/api/internal/planning"
	"github.com/srkcp/personal-finance/apps/api/internal/platform/database"
	"github.com/srkcp/personal-finance/apps/api/internal/platform/health"
	"github.com/srkcp/personal-finance/apps/api/internal/platform/httpserver"
	"github.com/srkcp/personal-finance/apps/api/internal/platform/logging"
	"github.com/srkcp/personal-finance/apps/api/internal/platform/ratelimit"
	"github.com/srkcp/personal-finance/apps/api/internal/portfolio"
	"github.com/srkcp/personal-finance/apps/api/internal/reports"
	"github.com/srkcp/personal-finance/apps/api/internal/tax"
)

func main() {
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		slog.Error("invalid configuration", "error", err)
		os.Exit(1)
	}
	logger := logging.New(cfg.Environment)

	ctx := context.Background()
	db, err := database.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		logger.Error("database unavailable", "error", err)
		os.Exit(1)
	}
	defer db.Close()

	checks := map[string]health.Check{"postgres": db.Ping}
	if cfg.RedisURL != "" {
		redisOptions, parseErr := redis.ParseURL(cfg.RedisURL)
		if parseErr != nil {
			logger.Error("invalid Redis configuration", "error", parseErr)
			os.Exit(1)
		}
		redisClient := redis.NewClient(redisOptions)
		defer redisClient.Close()
		checks["redis"] = func(ctx context.Context) error { return redisClient.Ping(ctx).Err() }
	}

	tokenManager, err := identity.NewTokenManager(cfg.JWTSecret, cfg.AccessTokenTTL, cfg.RefreshTokenTTL)
	if err != nil {
		logger.Error("token configuration failed", "error", err)
		os.Exit(1)
	}
	identityRepository := identity.NewPostgresRepository(db)
	var emailSender identity.EmailSender = identity.DisabledEmailSender{}
	if cfg.SMTPHost != "" {
		emailSender, err = identity.NewSMTPEmailSender(identity.SMTPConfig{Host: cfg.SMTPHost, Port: cfg.SMTPPort, Username: cfg.SMTPUsername, Password: cfg.SMTPPassword, From: cfg.SMTPFrom, WebOrigin: cfg.WebOrigin})
		if err != nil {
			logger.Error("email configuration failed", "error", err)
			os.Exit(1)
		}
	}
	identityService := identity.NewServiceWithEmail(identityRepository, tokenManager, emailSender)
	identityHandler := identity.NewHTTPHandler(identityService, identity.CookieConfig{Secure: cfg.CookieSecure, Domain: cfg.CookieDomain})
	router := httpserver.New(logger, health.New(checks), cfg.WebOrigin)
	v1 := router.Group("/api/v1")
	v1.Use(ratelimit.New().Middleware())
	identity.RegisterRoutes(v1, identityHandler)
	ledgerStore := ledger.NewPostgresStore(db)
	ledgerHandler := ledger.NewHTTPHandler(ledger.NewService(ledgerStore))
	ledger.RegisterRoutes(v1, ledgerHandler, identityHandler.Authenticate(), identityHandler.CSRF())
	catalogHandler := catalog.NewHTTPHandler(catalog.NewService(catalog.NewPostgresStore(db)))
	catalog.RegisterRoutes(v1, catalogHandler, identityHandler.Authenticate(), identityHandler.CSRF())
	reportHandler := reports.NewHTTPHandler(reports.NewService(reports.NewPostgresStore(db)))
	reports.RegisterRoutes(v1, reportHandler, identityHandler.Authenticate())
	planningHandler := planning.NewHTTPHandler(planning.NewService(planning.NewPostgresStore(db)))
	planning.RegisterRoutes(v1, planningHandler, identityHandler.Authenticate(), identityHandler.CSRF())
	portfolioHandler := portfolio.NewHTTPHandler(portfolio.NewService(portfolio.NewPostgresStore(db)))
	portfolio.RegisterRoutes(v1, portfolioHandler, identityHandler.Authenticate(), identityHandler.CSRF())
	taxHandler := tax.NewHTTPHandler(tax.NewEstimateService(tax.NewPostgresRuleRepository(db)))
	tax.RegisterRoutes(v1, taxHandler, identityHandler.Authenticate(), identityHandler.CSRF())
	exchangeHandler := dataexchange.NewHTTPHandler(dataexchange.NewService(dataexchange.NewPostgresStore(db), ledgerStore))
	dataexchange.RegisterRoutes(v1, exchangeHandler, identityHandler.Authenticate(), identityHandler.CSRF())
	calculators.RegisterRoutes(v1, identityHandler.Authenticate(), identityHandler.CSRF())
	notifications.RegisterRoutes(v1, notifications.NewStore(db), identityHandler.Authenticate(), identityHandler.CSRF())

	server := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}

	shutdownCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		logger.Info("api listening", "address", cfg.HTTPAddr)
		if listenErr := server.ListenAndServe(); listenErr != nil && !errors.Is(listenErr, http.ErrServerClosed) {
			logger.Error("api server failed", "error", listenErr)
			stop()
		}
	}()

	<-shutdownCtx.Done()
	graceCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := server.Shutdown(graceCtx); err != nil {
		logger.Error("api shutdown failed", "error", err)
		os.Exit(1)
	}
	logger.Info("api stopped")
}
