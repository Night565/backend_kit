package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/Night565/backend_kit/core/database"
	"github.com/Night565/backend_kit/core/logger"
	"github.com/Night565/backend_kit/modules/cart"

	"github.com/Night565/backend_kit/templates/company-site/internal/appconfig"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "cart-cleanup:", err)
		os.Exit(1)
	}
}

func run() error {
	batch := flag.Int("batch", 100, "number of carts processed per run")
	emptyRetention := flag.Duration("empty-retention", 0, "how long empty carts are kept")
	timeout := flag.Duration("timeout", time.Minute, "maximum duration of the cleanup")
	flag.Parse()

	if *batch <= 0 {
		return fmt.Errorf("-batch must be positive")
	}
	if *emptyRetention < 0 {
		return fmt.Errorf("-empty-retention must not be negative")
	}
	if *timeout <= 0 {
		return fmt.Errorf("-timeout must be positive")
	}

	cfg, err := appconfig.Load()
	if err != nil {
		return err
	}

	dsn, err := cfg.DSN()
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()

	pool, err := database.Open(ctx, database.Config{
		DSN:            dsn.Reveal(),
		MaxConns:       1,
		ConnectTimeout: cfg.Postgres.ConnectTimeout,
	})
	if err != nil {
		return err
	}
	defer pool.Close()

	log, err := logger.New(logger.Config{Level: cfg.Log.Level, Format: "text"})
	if err != nil {
		return err
	}

	result, err := cart.Cleanup(ctx, cart.CleanupConfig{
		DB:             pool,
		Logger:         log,
		EmptyRetention: cfg.Cart.EmptyRetention,
	}, cart.CleanupOptions{
		Batch:          *batch,
		EmptyRetention: *emptyRetention,
	})
	if err != nil {
		return err
	}

	fmt.Printf("removed %d carts\n", result.Carts)
	return nil
}
