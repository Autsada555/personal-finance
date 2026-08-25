package main

import (
	"context"
	"fmt"
	"os"

	"github.com/srkcp/personal-finance/apps/api/internal/config"
	"github.com/srkcp/personal-finance/apps/api/internal/platform/database"
	"github.com/srkcp/personal-finance/apps/api/internal/platform/migrate"
)

func main() {
	if len(os.Args) != 2 || (os.Args[1] != "up" && os.Args[1] != "down") {
		fmt.Fprintln(os.Stderr, "usage: migrate up|down")
		os.Exit(2)
	}
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		fmt.Fprintln(os.Stderr, "invalid configuration:", err)
		os.Exit(1)
	}
	ctx := context.Background()
	pool, err := database.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		fmt.Fprintln(os.Stderr, "database unavailable:", err)
		os.Exit(1)
	}
	defer pool.Close()
	if os.Args[1] == "up" {
		err = migrate.Up(ctx, pool)
	} else {
		err = migrate.Down(ctx, pool)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "migration failed:", err)
		os.Exit(1)
	}
	fmt.Println("migration", os.Args[1], "completed")
}
