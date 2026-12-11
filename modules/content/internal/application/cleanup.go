package application

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/Night565/backend_kit/core/clock"
	"github.com/Night565/backend_kit/core/logger"
	"github.com/Night565/backend_kit/modules/content/internal/application/ports"
)

const (
	DefaultCleanupBatch      = 100
	MaxCleanupBatch          = 1_000
	DefaultRevisionsPerEntry = 50
)

type CleanupConfig struct {
	Store             ports.Store
	Clock             clock.Clock
	Logger            *slog.Logger
	RevisionsPerEntry int
	ArchivedRetention time.Duration
}

type CleanupOptions struct {
	Batch             int
	RevisionsPerEntry int
	ArchivedRetention time.Duration
}

type CleanupResult struct {
	Revisions int
	Archived  int
}

type Cleaner struct {
	store             ports.Store
	clock             clock.Clock
	log               *slog.Logger
	revisionsPerEntry int
	archivedRetention time.Duration
}

func NewCleaner(cfg CleanupConfig) (*Cleaner, error) {
	if cfg.Store == nil {
		return nil, fmt.Errorf("content: cleanup store is required")
	}
	if cfg.Clock == nil {
		cfg.Clock = clock.New()
	}
	if cfg.Logger == nil {
		cfg.Logger = logger.Nop()
	}
	if cfg.RevisionsPerEntry < 0 {
		return nil, fmt.Errorf("content: revisions per entry must not be negative")
	}
	if cfg.RevisionsPerEntry == 0 {
		cfg.RevisionsPerEntry = DefaultRevisionsPerEntry
	}
	if cfg.ArchivedRetention < 0 {
		return nil, fmt.Errorf("content: archived retention must not be negative")
	}

	return &Cleaner{
		store:             cfg.Store,
		clock:             cfg.Clock,
		log:               cfg.Logger,
		revisionsPerEntry: cfg.RevisionsPerEntry,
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

	keep := opts.RevisionsPerEntry
	if keep < 0 {
		return CleanupResult{}, fmt.Errorf("content: revisions per entry must not be negative")
	}
	if keep == 0 {
		keep = c.revisionsPerEntry
	}

	retention := opts.ArchivedRetention
	if retention < 0 {
		return CleanupResult{}, fmt.Errorf("content: archived retention must not be negative")
	}
	if retention == 0 {
		retention = c.archivedRetention
	}

	var result CleanupResult
	trimmed, err := c.store.Revisions().Trim(ctx, keep, batch)
	if err != nil {
		return result, fmt.Errorf("content: trim revisions: %w", err)
	}
	result.Revisions = trimmed

	if retention > 0 {
		purged, err := c.store.Entries().PurgeArchived(ctx, c.clock.Now().UTC().Add(-retention), batch)
		if err != nil {
			return result, fmt.Errorf("content: purge archived entries: %w", err)
		}
		result.Archived = purged
	}

	if result.Revisions > 0 || result.Archived > 0 {
		log := c.log
		if current := logger.FromContext(ctx); current != nil && current != slog.Default() {
			log = current
		}
		log.Info("content cleanup completed",
			"revisions", result.Revisions,
			"archived", result.Archived,
		)
	}

	return result, nil
}
