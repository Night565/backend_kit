package application

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/Night565/backend_kit/core/clock"
	"github.com/Night565/backend_kit/core/events"
	"github.com/Night565/backend_kit/core/logger"
	"github.com/Night565/backend_kit/modules/cart/internal/application/ports"
	"github.com/Night565/backend_kit/modules/cart/internal/domain"
)

type Config struct {
	Store          ports.Store
	Clock          clock.Clock
	Logger         *slog.Logger
	Catalog        ports.Catalog
	Publisher      ports.EventPublisher
	Currency       string
	Limits         domain.Limits
	GuestRetention time.Duration
}

type Service struct {
	store          ports.Store
	clock          clock.Clock
	log            *slog.Logger
	catalog        ports.Catalog
	publisher      ports.EventPublisher
	currency       string
	limits         domain.Limits
	guestRetention time.Duration
}

func New(cfg Config) (*Service, error) {
	if cfg.Store == nil {
		return nil, fmt.Errorf("cart: store is required")
	}
	if cfg.Catalog == nil {
		return nil, fmt.Errorf("cart: catalog is required")
	}
	if cfg.Clock == nil {
		cfg.Clock = clock.New()
	}
	if cfg.Logger == nil {
		cfg.Logger = logger.Nop()
	}
	currency, err := domain.NormalizeCurrency(cfg.Currency)
	if err != nil {
		return nil, fmt.Errorf("cart: invalid currency: %w", err)
	}
	limits := cfg.Limits.WithDefaults()
	if limits.MaxItems > domain.MaxItemsCeiling {
		return nil, fmt.Errorf("cart: max items must not exceed %d", domain.MaxItemsCeiling)
	}
	if limits.MaxQuantityPerLine > domain.MaxQuantityCeiling {
		return nil, fmt.Errorf("cart: max quantity per line must not exceed %d", domain.MaxQuantityCeiling)
	}
	if cfg.GuestRetention < 0 {
		return nil, fmt.Errorf("cart: guest retention must not be negative")
	}
	if cfg.GuestRetention == 0 {
		cfg.GuestRetention = domain.DefaultGuestRetention
	}

	return &Service{
		store:          cfg.Store,
		clock:          cfg.Clock,
		log:            cfg.Logger,
		catalog:        cfg.Catalog,
		publisher:      cfg.Publisher,
		currency:       currency,
		limits:         limits,
		guestRetention: cfg.GuestRetention,
	}, nil
}

func (s *Service) logger(ctx context.Context) *slog.Logger {
	if log := logger.FromContext(ctx); log != nil && log != slog.Default() {
		return log
	}
	return s.log
}

func (s *Service) publish(ctx context.Context, event events.Event) {
	if s.publisher == nil {
		return
	}
	if err := s.publisher.Publish(ctx, event); err != nil {
		s.logger(ctx).Error("cart event publish failed",
			"event", event.EventName(),
			"error", err,
		)
	}
}
