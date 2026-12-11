package application

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/Night565/backend_kit/core/clock"
	"github.com/Night565/backend_kit/core/logger"
	"github.com/Night565/backend_kit/modules/media/internal/application/ports"
)

const (
	DefaultCleanupBatch = 100
	MaxCleanupBatch     = 1000
	intentGrace         = time.Hour
)

type CleanupConfig struct {
	Store     ports.Store
	Blobs     ports.BlobStore
	Clock     clock.Clock
	Logger    *slog.Logger
	Retention time.Duration
}

type CleanupOptions struct {
	Batch     int
	Retention time.Duration
}

type CleanupResult struct {
	Intents int
	Assets  int
	Blobs   int
}

type Cleaner struct {
	store     ports.Store
	blobs     ports.BlobStore
	clock     clock.Clock
	log       *slog.Logger
	retention time.Duration
}

func NewCleaner(cfg CleanupConfig) (*Cleaner, error) {
	if cfg.Store == nil {
		return nil, fmt.Errorf("media: cleanup store is required")
	}
	if cfg.Blobs == nil {
		return nil, fmt.Errorf("media: cleanup blob store is required")
	}
	if cfg.Clock == nil {
		cfg.Clock = clock.New()
	}
	if cfg.Logger == nil {
		cfg.Logger = logger.Nop()
	}
	if cfg.Retention < 0 {
		return nil, fmt.Errorf("media: cleanup retention must not be negative")
	}
	if cfg.Retention == 0 {
		cfg.Retention = DefaultRetention
	}
	return &Cleaner{
		store:     cfg.Store,
		blobs:     cfg.Blobs,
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
		return CleanupResult{}, fmt.Errorf("media: cleanup retention must not be negative")
	}
	if retention == 0 {
		retention = c.retention
	}

	now := c.clock.Now()
	var result CleanupResult

	keys, err := c.store.Assets().ExpiredIntents(ctx, now.Add(-intentGrace), batch)
	if err != nil {
		return result, fmt.Errorf("media: list expired blob intents: %w", err)
	}
	for _, key := range keys {
		if err := c.blobs.Delete(ctx, key); err != nil {
			return result, fmt.Errorf("media: delete expired blob: %w", err)
		}
	}
	if len(keys) > 0 {
		if err := c.store.Assets().DeleteIntents(ctx, keys); err != nil {
			return result, fmt.Errorf("media: delete expired blob intents: %w", err)
		}
		result.Intents = len(keys)
	}

	assets, err := c.store.Assets().DeletedBefore(ctx, now.Add(-retention), batch)
	if err != nil {
		return result, fmt.Errorf("media: list deleted assets: %w", err)
	}
	for _, asset := range assets {
		for _, variant := range asset.Variants {
			if err := c.blobs.Delete(ctx, variant.StorageKey); err != nil {
				return result, fmt.Errorf("media: delete asset blob: %w", err)
			}
			result.Blobs++
		}
		if err := c.store.Assets().HardDelete(ctx, asset.ID); err != nil {
			return result, fmt.Errorf("media: hard delete asset: %w", err)
		}
		result.Assets++
	}

	if result.Intents > 0 || result.Assets > 0 {
		log := c.log
		if current := logger.FromContext(ctx); current != nil && current != slog.Default() {
			log = current
		}
		log.Info("media cleanup completed",
			"intents", result.Intents,
			"assets", result.Assets,
			"blobs", result.Blobs,
		)
	}
	return result, nil
}
