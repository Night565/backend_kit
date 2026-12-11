package application

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/Night565/backend_kit/core/clock"
	"github.com/Night565/backend_kit/core/logger"
	"github.com/Night565/backend_kit/modules/forms/internal/application/ports"
	"github.com/Night565/backend_kit/modules/forms/internal/domain"
)

const (
	DefaultCleanupBatch     = 100
	MaxCleanupBatch         = 1_000
	DefaultSpamRetention    = 30 * 24 * time.Hour
	DefaultDeletedRetention = 7 * 24 * time.Hour
)

type CleanupConfig struct {
	Store            ports.Store
	Clock            clock.Clock
	Logger           *slog.Logger
	Retention        time.Duration
	SpamRetention    time.Duration
	DeletedRetention time.Duration
}

type CleanupOptions struct {
	Batch            int
	Retention        time.Duration
	SpamRetention    time.Duration
	DeletedRetention time.Duration
}

type CleanupResult struct {
	Submissions int
	Spam        int
	Deleted     int
}

type Cleaner struct {
	store            ports.Store
	clock            clock.Clock
	log              *slog.Logger
	retention        time.Duration
	spamRetention    time.Duration
	deletedRetention time.Duration
}

func NewCleaner(cfg CleanupConfig) (*Cleaner, error) {
	if cfg.Store == nil {
		return nil, fmt.Errorf("forms: cleanup store is required")
	}
	if cfg.Clock == nil {
		cfg.Clock = clock.New()
	}
	if cfg.Logger == nil {
		cfg.Logger = logger.Nop()
	}
	if cfg.Retention < 0 || cfg.SpamRetention < 0 || cfg.DeletedRetention < 0 {
		return nil, fmt.Errorf("forms: cleanup retention must not be negative")
	}
	if cfg.SpamRetention == 0 {
		cfg.SpamRetention = DefaultSpamRetention
	}
	if cfg.DeletedRetention == 0 {
		cfg.DeletedRetention = DefaultDeletedRetention
	}

	return &Cleaner{
		store:            cfg.Store,
		clock:            cfg.Clock,
		log:              cfg.Logger,
		retention:        cfg.Retention,
		spamRetention:    cfg.SpamRetention,
		deletedRetention: cfg.DeletedRetention,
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

	retention, err := pickDuration(opts.Retention, c.retention)
	if err != nil {
		return CleanupResult{}, err
	}
	spamRetention, err := pickDuration(opts.SpamRetention, c.spamRetention)
	if err != nil {
		return CleanupResult{}, err
	}
	deletedRetention, err := pickDuration(opts.DeletedRetention, c.deletedRetention)
	if err != nil {
		return CleanupResult{}, err
	}

	now := c.clock.Now()
	var result CleanupResult

	if spamRetention > 0 {
		deleted, err := c.store.Submissions().Purge(ctx, ports.PurgeFilter{
			OlderThan: now.Add(-spamRetention),
			Status:    domain.SubmissionStatusSpam,
			Limit:     batch,
		})
		if err != nil {
			return result, fmt.Errorf("forms: purge spam submissions: %w", err)
		}
		result.Spam = deleted
	}

	if deletedRetention > 0 {
		deleted, err := c.store.Submissions().Purge(ctx, ports.PurgeFilter{
			OlderThan:   now.Add(-deletedRetention),
			DeletedOnly: true,
			Limit:       batch,
		})
		if err != nil {
			return result, fmt.Errorf("forms: purge deleted submissions: %w", err)
		}
		result.Deleted = deleted
	}

	if retention > 0 {
		deleted, err := c.store.Submissions().Purge(ctx, ports.PurgeFilter{
			OlderThan: now.Add(-retention),
			Limit:     batch,
		})
		if err != nil {
			return result, fmt.Errorf("forms: purge expired submissions: %w", err)
		}
		result.Submissions = deleted
	}

	if result.Submissions > 0 || result.Spam > 0 || result.Deleted > 0 {
		log := c.log
		if current := logger.FromContext(ctx); current != nil && current != slog.Default() {
			log = current
		}
		log.Info("forms cleanup completed",
			"submissions", result.Submissions,
			"spam", result.Spam,
			"deleted", result.Deleted,
		)
	}

	return result, nil
}

func pickDuration(value, fallback time.Duration) (time.Duration, error) {
	if value < 0 {
		return 0, fmt.Errorf("forms: cleanup retention must not be negative")
	}
	if value > 0 {
		return value, nil
	}
	return fallback, nil
}
