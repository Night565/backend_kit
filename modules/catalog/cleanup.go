package catalog

import (
	"context"
	"fmt"

	"github.com/Night565/backend_kit/core/clock"
	"github.com/Night565/backend_kit/core/logger"
	"github.com/Night565/backend_kit/modules/catalog/internal/adapters/postgres"
	"github.com/Night565/backend_kit/modules/catalog/internal/application"
)

func Cleanup(ctx context.Context, cfg CleanupConfig, opts CleanupOptions) (CleanupResult, error) {
	if cfg.DB == nil {
		return CleanupResult{}, fmt.Errorf("catalog: database pool is required")
	}
	if cfg.Logger == nil {
		cfg.Logger = logger.Nop()
	}
	if cfg.Clock == nil {
		cfg.Clock = clock.New()
	}
	if cfg.ArchivedRetention < 0 {
		return CleanupResult{}, fmt.Errorf("catalog: archived retention must not be negative")
	}

	store, err := postgres.NewStore(cfg.DB)
	if err != nil {
		return CleanupResult{}, fmt.Errorf("catalog: %w", err)
	}
	cleaner, err := application.NewCleaner(application.CleanupConfig{
		Store:             store,
		Clock:             cfg.Clock,
		Logger:            cfg.Logger,
		ArchivedRetention: cfg.ArchivedRetention,
	})
	if err != nil {
		return CleanupResult{}, fmt.Errorf("catalog: %w", err)
	}

	result, err := cleaner.Run(ctx, application.CleanupOptions{
		Batch:             opts.Batch,
		ArchivedRetention: opts.ArchivedRetention,
	})
	if err != nil {
		return CleanupResult{}, err
	}
	return CleanupResult{
		Products:   result.Products,
		Categories: result.Categories,
	}, nil
}
