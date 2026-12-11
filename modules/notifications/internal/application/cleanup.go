package application

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/Night565/backend_kit/core/clock"
	"github.com/Night565/backend_kit/core/logger"
	"github.com/Night565/backend_kit/modules/notifications/internal/application/ports"
)

const (
	DefaultCleanupBatch = 100
	MaxCleanupBatch     = 1_000
	DefaultRetention    = 30 * 24 * time.Hour
)

type CleanupConfig struct {
	Store     ports.Store
	Clock     clock.Clock
	Logger    *slog.Logger
	Retention time.Duration
}

type CleanupOptions struct {
	Batch     int
	Retention time.Duration
}

type CleanupResult struct {
	Deliveries int
}

type Cleaner struct {
	store     ports.Store
	clock     clock.Clock
	log       *slog.Logger
	retention time.Duration
}

func NewCleaner(cfg CleanupConfig) (*Cleaner, error) {
	if cfg.Store == nil {
		return nil, fmt.Errorf("notifications: cleanup store is required")
	}
	if cfg.Clock == nil {
		cfg.Clock = clock.New()
	}
	if cfg.Logger == nil {
		cfg.Logger = logger.Nop()
	}
	if cfg.Retention < 0 {
		return nil, fmt.Errorf("notifications: cleanup retention must not be negative")
	}
	if cfg.Retention == 0 {
		cfg.Retention = DefaultRetention
	}

	return &Cleaner{
		store:     cfg.Store,
		clock:     cfg.Clock,
		log:       cfg.Logger,
		retention: cfg.Retention,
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

	retention := opts.Retention
	if retention < 0 {
		return CleanupResult{}, fmt.Errorf("notifications: cleanup retention must not be negative")
	}
	if retention == 0 {
		retention = c.retention
	}

	cutoff := c.clock.Now().Add(-retention)
	deleted, err := c.store.Deliveries().Purge(ctx, cutoff, batch)
	if err != nil {
		return CleanupResult{}, fmt.Errorf("notifications: purge deliveries: %w", err)
	}

	if deleted > 0 {
		log := c.log
		if current := logger.FromContext(ctx); current != nil && current != slog.Default() {
			log = current
		}
		log.Info("notifications cleanup completed", "deliveries", deleted)
	}
	return CleanupResult{Deliveries: deleted}, nil
}
