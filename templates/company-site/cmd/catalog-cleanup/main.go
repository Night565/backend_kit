package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/Night565/backend_kit/core/database"
	"github.com/Night565/backend_kit/core/logger"
	"github.com/Night565/backend_kit/modules/catalog"

	"github.com/Night565/backend_kit/templates/company-site/internal/appconfig"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "catalog-cleanup:", err)
		os.Exit(1)
	}
}

func run() error {
	batch := flag.Int("batch", 100, "number of records processed per run")
	archivedRetention := flag.Duration("archived-retention", 0, "how long archived records are kept before purge")
	timeout := flag.Duration("timeout", time.Minute, "maximum duration of the cleanup")
	flag.Parse()

	if *batch <= 0 {
		return fmt.Errorf("-batch must be positive")
	}
	if *archivedRetention < 0 {
		return fmt.Errorf("-archived-retention must not be negative")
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

	result, err := catalog.Cleanup(ctx, catalog.CleanupConfig{
		DB:                pool,
		Logger:            log,
		ArchivedRetention: cfg.Catalog.ArchivedRetention,
	}, catalog.CleanupOptions{
		Batch:             *batch,
		ArchivedRetention: *archivedRetention,
	})
	if err != nil {
		return err
	}

	fmt.Printf("removed %d products and %d categories\n", result.Products, result.Categories)
	return nil
}
