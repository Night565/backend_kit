package application

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/Night565/backend_kit/core/clock"
	"github.com/Night565/backend_kit/core/events"
	"github.com/Night565/backend_kit/core/logger"
	"github.com/Night565/backend_kit/modules/orders/internal/application/ports"
	"github.com/Night565/backend_kit/modules/orders/internal/domain"
)

type Config struct {
	Store          ports.Store
	Clock          clock.Clock
	Logger         *slog.Logger
	Cart           ports.Cart
	Catalog        ports.Catalog
	Publisher      ports.EventPublisher
	Currency       string
	DeliveryAmount int64
	MaxItems       int
}

type Service struct {
	store          ports.Store
	clock          clock.Clock
	log            *slog.Logger
	cart           ports.Cart
	catalog        ports.Catalog
	publisher      ports.EventPublisher
	currency       string
	deliveryAmount int64
	maxItems       int
}

func New(cfg Config) (*Service, error) {
	if cfg.Store == nil {
		return nil, fmt.Errorf("orders: store is required")
	}
	if cfg.Cart == nil {
		return nil, fmt.Errorf("orders: cart is required")
	}
	if cfg.Catalog == nil {
		return nil, fmt.Errorf("orders: catalog is required")
	}
	if cfg.Clock == nil {
		cfg.Clock = clock.New()
	}
	if cfg.Logger == nil {
		cfg.Logger = logger.Nop()
	}
	currency, err := domain.NormalizeCurrency(cfg.Currency)
	if err != nil {
		return nil, fmt.Errorf("orders: invalid currency: %w", err)
	}
	if cfg.DeliveryAmount < 0 {
		return nil, fmt.Errorf("orders: delivery amount must not be negative")
	}
	if cfg.MaxItems < 0 {
		return nil, fmt.Errorf("orders: max items must not be negative")
	}
	if cfg.MaxItems == 0 {
		cfg.MaxItems = domain.MaxItems
	}
	if cfg.MaxItems > domain.MaxItems {
		return nil, fmt.Errorf("orders: max items must not exceed %d", domain.MaxItems)
	}
	return &Service{
		store:          cfg.Store,
		clock:          cfg.Clock,
		log:            cfg.Logger,
		cart:           cfg.Cart,
		catalog:        cfg.Catalog,
		publisher:      cfg.Publisher,
		currency:       currency,
		deliveryAmount: cfg.DeliveryAmount,
		maxItems:       cfg.MaxItems,
	}, nil
}

func (s *Service) logger(ctx context.Context) *slog.Logger {
	if log := logger.FromContext(ctx); log != nil && log != slog.Default() {
		return log
	}
	return s.log
}

func (s *Service) publish(ctx context.Context, event events.Event) {
	if s.publisher == nil || event == nil {
		return
	}
	if err := s.publisher.Publish(ctx, event); err != nil {
		s.logger(ctx).Error("orders event publish failed",
			"event", event.EventName(),
			"error", err,
		)
	}
}
