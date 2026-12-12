package application

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/Night565/backend_kit/core/clock"
	"github.com/Night565/backend_kit/core/logger"
	"github.com/Night565/backend_kit/modules/cart/internal/application/ports"
)

const (
	DefaultCleanupBatch = 100
	MaxCleanupBatch     = 1_000
)

type CleanupConfig struct {
	Store          ports.Store
	Clock          clock.Clock
	Logger         *slog.Logger
	EmptyRetention time.Duration
}

type CleanupOptions struct {
	Batch          int
	EmptyRetention time.Duration
}

type CleanupResult struct {
	Carts int
}

type Cleaner struct {
	store          ports.Store
	clock          clock.Clock
	log            *slog.Logger
	emptyRetention time.Duration
}

func NewCleaner(cfg CleanupConfig) (*Cleaner, error) {
	if cfg.Store == nil {
		return nil, fmt.Errorf("cart: cleanup store is required")
	}
	if cfg.Clock == nil {
		cfg.Clock = clock.New()
	}
	if cfg.Logger == nil {
		cfg.Logger = logger.Nop()
	}
	if cfg.EmptyRetention < 0 {
		return nil, fmt.Errorf("cart: empty retention must not be negative")
	}
	return &Cleaner{
		store:          cfg.Store,
		clock:          cfg.Clock,
		log:            cfg.Logger,
		emptyRetention: cfg.EmptyRetention,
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
	retention := opts.EmptyRetention
	if retention < 0 {
		return CleanupResult{}, fmt.Errorf("cart: empty retention must not be negative")
	}
	if retention == 0 {
		retention = c.emptyRetention
	}

	now := c.clock.Now().UTC()
	var result CleanupResult
	err := c.store.InTx(ctx, func(ctx context.Context, store ports.Store) error {
		expired, err := store.Carts().PurgeExpired(ctx, now, batch)
		if err != nil {
			return err
		}
		result.Carts = expired
		if retention <= 0 {
			return nil
		}
		empty, err := store.Carts().PurgeEmpty(ctx, now.Add(-retention), batch)
		if err != nil {
			return err
		}
		result.Carts += empty
		return nil
	})
	if err != nil {
		return CleanupResult{}, fmt.Errorf("cart: cleanup: %w", err)
	}

	if result.Carts > 0 {
		log := c.log
		if current := logger.FromContext(ctx); current != nil && current != slog.Default() {
			log = current
		}
		log.Info("cart cleanup completed", "carts", result.Carts)
	}
	return result, nil
}
