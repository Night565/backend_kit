package application

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/Night565/backend_kit/core/clock"
	"github.com/Night565/backend_kit/core/logger"
	"github.com/Night565/backend_kit/modules/catalog/internal/application/ports"
)

const (
	DefaultCleanupBatch = 100
	MaxCleanupBatch     = 1_000
)

type CleanupConfig struct {
	Store             ports.Store
	Clock             clock.Clock
	Logger            *slog.Logger
	ArchivedRetention time.Duration
}

type CleanupOptions struct {
	Batch             int
	ArchivedRetention time.Duration
}

type CleanupResult struct {
	Products   int
	Categories int
}

type Cleaner struct {
	store             ports.Store
	clock             clock.Clock
	log               *slog.Logger
	archivedRetention time.Duration
}

func NewCleaner(cfg CleanupConfig) (*Cleaner, error) {
	if cfg.Store == nil {
		return nil, fmt.Errorf("catalog: cleanup store is required")
	}
	if cfg.Clock == nil {
		cfg.Clock = clock.New()
	}
	if cfg.Logger == nil {
		cfg.Logger = logger.Nop()
	}
	if cfg.ArchivedRetention < 0 {
		return nil, fmt.Errorf("catalog: archived retention must not be negative")
	}
	return &Cleaner{
		store:             cfg.Store,
		clock:             cfg.Clock,
		log:               cfg.Logger,
		archivedRetention: cfg.ArchivedRetention,
	}, nil
}

func (c *Cleaner) Run(ctx context.Context, opts CleanupOptions) (CleanupResult, error) {
	batch := opts.Batch
	if batch <= 0 {
		batch = DefaultCleanupBatch
	}
	if batch > MaxCleanupBatch {
		batch = MaxCleanupBatch
	}
	retention := opts.ArchivedRetention
	if retention < 0 {
		return CleanupResult{}, fmt.Errorf("catalog: archived retention must not be negative")
	}
	if retention == 0 {
		retention = c.archivedRetention
	}

	var result CleanupResult
	if retention <= 0 {
		return result, nil
	}
	olderThan := c.clock.Now().UTC().Add(-retention)

	products, err := c.store.Products().PurgeArchived(ctx, olderThan, batch)
	if err != nil {
		return result, fmt.Errorf("catalog: purge archived products: %w", err)
	}
	result.Products = products

	categories, err := c.store.Categories().PurgeArchived(ctx, olderThan, batch)
	if err != nil {
		return result, fmt.Errorf("catalog: purge archived categories: %w", err)
	}
	result.Categories = categories

	if result.Products > 0 || result.Categories > 0 {
		log := c.log
		if current := logger.FromContext(ctx); current != nil && current != slog.Default() {
			log = current
		}
		log.Info("catalog cleanup completed",
			"products", result.Products,
			"categories", result.Categories,
		)
	}
	return result, nil
}
