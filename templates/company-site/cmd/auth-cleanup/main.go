package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/Night565/backend_kit/core/database"
	"github.com/Night565/backend_kit/core/logger"
	"github.com/Night565/backend_kit/modules/auth"

	"github.com/Night565/backend_kit/templates/company-site/internal/appconfig"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "auth-cleanup:", err)
		os.Exit(1)
	}
}

func run() error {
	batch := flag.Int("batch", 100, "number of records processed per run")
	retention := flag.Duration("retention", 0, "how long used or expired password resets are kept")
	timeout := flag.Duration("timeout", time.Minute, "maximum duration of the cleanup")
	flag.Parse()

	if *batch <= 0 {
		return fmt.Errorf("-batch must be positive")
	}
	if *retention < 0 {
		return fmt.Errorf("-retention must not be negative")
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

	result, err := auth.Cleanup(ctx, auth.CleanupConfig{
		DB:        pool,
		Logger:    log,
		Retention: cfg.Auth.PasswordReset.Retention,
	}, auth.CleanupOptions{
		Batch:     *batch,
		Retention: *retention,
	})
	if err != nil {
		return err
	}

	fmt.Printf("removed %d password resets and %d expired sessions\n", result.PasswordResets, result.Sessions)
	return nil
}
