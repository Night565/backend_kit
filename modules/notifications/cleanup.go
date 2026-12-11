package notifications

import (
	"context"
	"fmt"

	"github.com/Night565/backend_kit/core/clock"
	"github.com/Night565/backend_kit/core/logger"
	"github.com/Night565/backend_kit/modules/notifications/internal/adapters/postgres"
	"github.com/Night565/backend_kit/modules/notifications/internal/application"
)

func Cleanup(ctx context.Context, cfg CleanupConfig, opts CleanupOptions) (CleanupResult, error) {
	if cfg.DB == nil {
		return CleanupResult{}, fmt.Errorf("notifications: database pool is required")
	}
	if cfg.Logger == nil {
		cfg.Logger = logger.Nop()
	}
	if cfg.Clock == nil {
		cfg.Clock = clock.New()
	}

	store, err := postgres.NewStore(cfg.DB)
	if err != nil {
		return CleanupResult{}, fmt.Errorf("notifications: %w", err)
	}

	cleaner, err := application.NewCleaner(application.CleanupConfig{
		Store:     store,
		Clock:     cfg.Clock,
		Logger:    cfg.Logger,
		Retention: cfg.Retention,
	})
	if err != nil {
		return CleanupResult{}, fmt.Errorf("notifications: %w", err)
	}

	result, err := cleaner.Run(ctx, application.CleanupOptions{
		Batch:     opts.Batch,
		Retention: opts.Retention,
	})
	if err != nil {
		return CleanupResult{}, err
	}
	return CleanupResult{Deliveries: result.Deliveries}, nil
}
