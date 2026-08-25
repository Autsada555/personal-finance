package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/srkcp/personal-finance/apps/api/internal/config"
	"github.com/srkcp/personal-finance/apps/api/internal/ledger"
	"github.com/srkcp/personal-finance/apps/api/internal/platform/database"
	"github.com/srkcp/personal-finance/apps/api/internal/platform/logging"
	"github.com/srkcp/personal-finance/apps/api/internal/worker"
)

func main() {
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		slog.Error("invalid configuration", "error", err)
		os.Exit(1)
	}
	logger := logging.New(cfg.Environment).With("service", "worker")
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	pool, err := database.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		logger.Error("database unavailable", "error", err)
		os.Exit(1)
	}
	defer pool.Close()
	ledgerService := ledger.NewService(ledger.NewPostgresStore(pool))
	recurring := worker.NewRecurringHandler(pool, ledgerService)
	billReminder := worker.NewBillReminderHandler(pool)
	runner := worker.NewRunner(worker.NewPostgresQueue(pool), map[string]worker.Handler{"recurring_transaction": recurring.Handle, "bill_reminder": billReminder.Handle}, logger)
	logger.Info("worker started")
	if err := runner.Run(ctx, 2*time.Second); err != nil {
		logger.Error("worker stopped unexpectedly", "error", err)
		os.Exit(1)
	}
	logger.Info("worker stopped")
}
