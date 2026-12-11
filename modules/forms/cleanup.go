package forms

import (
	"context"
	"fmt"

	"github.com/Night565/backend_kit/core/clock"
	"github.com/Night565/backend_kit/core/logger"
	"github.com/Night565/backend_kit/modules/forms/internal/adapters/postgres"
	"github.com/Night565/backend_kit/modules/forms/internal/application"
)

func Cleanup(ctx context.Context, cfg CleanupConfig, opts CleanupOptions) (CleanupResult, error) {
	if cfg.DB == nil {
		return CleanupResult{}, fmt.Errorf("forms: database pool is required")
	}
	if cfg.Logger == nil {
		cfg.Logger = logger.Nop()
	}
	if cfg.Clock == nil {
		cfg.Clock = clock.New()
	}
	if cfg.Retention < 0 || cfg.SpamRetention < 0 || cfg.DeletedRetention < 0 {
		return CleanupResult{}, fmt.Errorf("forms: retention must not be negative")
	}
	if cfg.SpamRetention == 0 {
		cfg.SpamRetention = DefaultSpamRetention
	}
	if cfg.DeletedRetention == 0 {
		cfg.DeletedRetention = DefaultDeletedRetention
	}

	store, err := postgres.NewStore(cfg.DB)
	if err != nil {
		return CleanupResult{}, fmt.Errorf("forms: %w", err)
	}
	cleaner, err := application.NewCleaner(application.CleanupConfig{
		Store:            store,
		Clock:            cfg.Clock,
		Logger:           cfg.Logger,
		Retention:        cfg.Retention,
		SpamRetention:    cfg.SpamRetention,
		DeletedRetention: cfg.DeletedRetention,
	})
	if err != nil {
		return CleanupResult{}, fmt.Errorf("forms: %w", err)
	}

	result, err := cleaner.Run(ctx, application.CleanupOptions{
		Batch:            opts.Batch,
		Retention:        opts.Retention,
		SpamRetention:    opts.SpamRetention,
		DeletedRetention: opts.DeletedRetention,
	})
	if err != nil {
		return CleanupResult{}, err
	}
	return CleanupResult{
		Submissions: result.Submissions,
		Spam:        result.Spam,
		Deleted:     result.Deleted,
	}, nil
}
