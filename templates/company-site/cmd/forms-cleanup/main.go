package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/Night565/backend_kit/core/database"
	"github.com/Night565/backend_kit/core/logger"
	"github.com/Night565/backend_kit/modules/forms"

	"github.com/Night565/backend_kit/templates/company-site/internal/appconfig"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "forms-cleanup:", err)
		os.Exit(1)
	}
}

func run() error {
	batch := flag.Int("batch", 100, "number of records processed per run")
	retention := flag.Duration("retention", 0, "how long submissions are kept before purge")
	spamRetention := flag.Duration("spam-retention", 0, "how long spam submissions are kept before purge")
	deletedRetention := flag.Duration("deleted-retention", 0, "how long soft-deleted submissions are kept before purge")
	timeout := flag.Duration("timeout", time.Minute, "maximum duration of the cleanup")
	flag.Parse()

	if *batch <= 0 {
		return fmt.Errorf("-batch must be positive")
	}
	if *retention < 0 || *spamRetention < 0 || *deletedRetention < 0 {
		return fmt.Errorf("retention flags must not be negative")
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

	result, err := forms.Cleanup(ctx, forms.CleanupConfig{
		DB:               pool,
		Logger:           log,
		Retention:        cfg.Forms.Retention,
		SpamRetention:    cfg.Forms.SpamRetention,
		DeletedRetention: cfg.Forms.DeletedRetention,
	}, forms.CleanupOptions{
		Batch:            *batch,
		Retention:        *retention,
		SpamRetention:    *spamRetention,
		DeletedRetention: *deletedRetention,
	})
	if err != nil {
		return err
	}

	fmt.Printf("removed %d expired submissions, %d spam and %d deleted\n",
		result.Submissions, result.Spam, result.Deleted)
	return nil
}
