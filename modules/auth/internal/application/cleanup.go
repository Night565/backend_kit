package application

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/Night565/backend_kit/core/clock"
	"github.com/Night565/backend_kit/core/logger"
	"github.com/Night565/backend_kit/modules/auth/internal/application/ports"
)

const (
	DefaultCleanupBatch = 100
	MaxCleanupBatch     = 1_000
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
	PasswordResets int
	Sessions       int
}

type Cleaner struct {
	store     ports.Store
	clock     clock.Clock
	log       *slog.Logger
	retention time.Duration
}

func NewCleaner(cfg CleanupConfig) (*Cleaner, error) {
	if cfg.Store == nil {
		return nil, fmt.Errorf("auth: cleanup store is required")
	}
	if cfg.Clock == nil {
		cfg.Clock = clock.New()
	}
	if cfg.Logger == nil {
		cfg.Logger = logger.Nop()
	}
	if cfg.Retention < 0 {
		return nil, fmt.Errorf("auth: cleanup retention must not be negative")
	}
	if cfg.Retention == 0 {
		cfg.Retention = DefaultPasswordResetRetention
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
		return CleanupResult{}, fmt.Errorf("auth: cleanup retention must not be negative")
	}
	if retention == 0 {
		retention = c.retention
	}

	now := c.clock.Now()
	resets, err := c.store.PasswordResets().Purge(ctx, now.Add(-retention), batch)
	if err != nil {
		return CleanupResult{}, fmt.Errorf("auth: purge password resets: %w", err)
	}
	sessions, err := c.store.Sessions().PurgeExpired(ctx, now, batch)
	if err != nil {
		return CleanupResult{}, fmt.Errorf("auth: purge expired sessions: %w", err)
	}

	if resets > 0 || sessions > 0 {
		log := c.log
		if current := logger.FromContext(ctx); current != nil && current != slog.Default() {
			log = current
		}
		log.Info("auth cleanup completed", "password_resets", resets, "sessions", sessions)
	}
	return CleanupResult{PasswordResets: resets, Sessions: sessions}, nil
}
