package media

import (
	"context"
	"fmt"
	"strings"

	"github.com/Night565/backend_kit/core/clock"
	"github.com/Night565/backend_kit/core/logger"
	"github.com/Night565/backend_kit/modules/media/internal/adapters/localstore"
	"github.com/Night565/backend_kit/modules/media/internal/adapters/postgres"
	"github.com/Night565/backend_kit/modules/media/internal/application"
	"github.com/Night565/backend_kit/modules/media/internal/application/ports"
)

func Cleanup(ctx context.Context, cfg CleanupConfig, opts CleanupOptions) (CleanupResult, error) {
	if cfg.DB == nil {
		return CleanupResult{}, fmt.Errorf("media: database pool is required")
	}
	if cfg.Logger == nil {
		cfg.Logger = logger.Nop()
	}
	if cfg.Clock == nil {
		cfg.Clock = clock.New()
	}
	if cfg.Retention < 0 {
		return CleanupResult{}, fmt.Errorf("media: retention must not be negative")
	}
	if cfg.Retention == 0 {
		cfg.Retention = DefaultRetention
	}

	blobs, err := cleanupBlobStore(cfg)
	if err != nil {
		return CleanupResult{}, err
	}
	store, err := postgres.NewStore(cfg.DB)
	if err != nil {
		return CleanupResult{}, fmt.Errorf("media: %w", err)
	}
	cleaner, err := application.NewCleaner(application.CleanupConfig{
		Store:     store,
		Blobs:     blobs,
		Clock:     cfg.Clock,
		Logger:    cfg.Logger,
		Retention: cfg.Retention,
	})
	if err != nil {
		return CleanupResult{}, fmt.Errorf("media: %w", err)
	}

	result, err := cleaner.Run(ctx, application.CleanupOptions{
		Batch:     opts.Batch,
		Retention: opts.Retention,
	})
	if err != nil {
		return CleanupResult{}, err
	}
	return CleanupResult{
		Intents: result.Intents,
		Assets:  result.Assets,
		Blobs:   result.Blobs,
	}, nil
}

func cleanupBlobStore(cfg CleanupConfig) (ports.BlobStore, error) {
	if cfg.Storage != nil {
		return cfg.Storage, nil
	}
	if strings.TrimSpace(cfg.StorageDir) == "" {
		return nil, fmt.Errorf("media: storage directory or blob store is required")
	}
	store, err := localstore.New(cfg.StorageDir)
	if err != nil {
		return nil, fmt.Errorf("media: %w", err)
	}
	return store, nil
}
