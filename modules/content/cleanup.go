package content

import (
	"context"
	"fmt"

	"github.com/Night565/backend_kit/core/clock"
	"github.com/Night565/backend_kit/core/logger"
	"github.com/Night565/backend_kit/modules/content/internal/adapters/postgres"
	"github.com/Night565/backend_kit/modules/content/internal/application"
)

func Cleanup(ctx context.Context, cfg CleanupConfig, opts CleanupOptions) (CleanupResult, error) {
	if cfg.DB == nil {
		return CleanupResult{}, fmt.Errorf("content: database pool is required")
	}
	if cfg.Logger == nil {
		cfg.Logger = logger.Nop()
	}
	if cfg.Clock == nil {
		cfg.Clock = clock.New()
	}
	if cfg.RevisionsPerEntry < 0 {
		return CleanupResult{}, fmt.Errorf("content: revisions per entry must not be negative")
	}
	if cfg.RevisionsPerEntry == 0 {
		cfg.RevisionsPerEntry = DefaultRevisionsPerEntry
	}
	if cfg.ArchivedRetention < 0 {
		return CleanupResult{}, fmt.Errorf("content: archived retention must not be negative")
	}

	store, err := postgres.NewStore(cfg.DB)
	if err != nil {
		return CleanupResult{}, fmt.Errorf("content: %w", err)
	}
	cleaner, err := application.NewCleaner(application.CleanupConfig{
		Store:             store,
		Clock:             cfg.Clock,
		Logger:            cfg.Logger,
		RevisionsPerEntry: cfg.RevisionsPerEntry,
		ArchivedRetention: cfg.ArchivedRetention,
	})
	if err != nil {
		return CleanupResult{}, fmt.Errorf("content: %w", err)
	}

	result, err := cleaner.Run(ctx, application.CleanupOptions{
		Batch:             opts.Batch,
		RevisionsPerEntry: opts.RevisionsPerEntry,
		ArchivedRetention: opts.ArchivedRetention,
	})
	if err != nil {
		return CleanupResult{}, err
	}
	return CleanupResult{
		Revisions: result.Revisions,
		Archived:  result.Archived,
	}, nil
}
