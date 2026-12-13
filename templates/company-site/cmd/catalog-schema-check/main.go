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
	"github.com/Night565/backend_kit/templates/company-site/internal/catalogmodel"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "catalog-schema-check:", err)
		os.Exit(1)
	}
}

func run() error {
	batch := flag.Int("batch", 100, "number of products checked per batch")
	timeout := flag.Duration("timeout", time.Minute, "maximum duration of the check")
	flag.Parse()

	if *batch <= 0 {
		return fmt.Errorf("-batch must be positive")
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

	result, err := catalog.CheckSchema(ctx, catalog.SchemaCheckConfig{
		DB:                    pool,
		Logger:                log,
		Schema:                catalogmodel.Schema(),
		Currency:              cfg.Catalog.Currency,
		MaxVariantsPerProduct: cfg.Catalog.MaxVariantsPerProduct,
		MaxImagesPerProduct:   cfg.Catalog.MaxImagesPerProduct,
		MaxAttributesBytes:    cfg.Catalog.MaxAttributesBytes,
	}, catalog.SchemaCheckOptions{Batch: *batch})
	if err != nil {
		return err
	}

	fmt.Printf("checked %d products, found %d issues\n", result.Checked, len(result.Issues))
	for _, issue := range result.Issues {
		fmt.Printf("%s %s: %s (%s)\n", issue.ProductID, issue.Slug, issue.Field, issue.Code)
	}
	if len(result.Issues) > 0 {
		return fmt.Errorf("schema check found %d issues", len(result.Issues))
	}
	return nil
}
