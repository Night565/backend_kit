package application

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/Night565/backend_kit/core/clock"
	"github.com/Night565/backend_kit/core/events"
	"github.com/Night565/backend_kit/core/logger"
	"github.com/Night565/backend_kit/modules/catalog/internal/application/ports"
	"github.com/Night565/backend_kit/modules/catalog/internal/domain"
)

const (
	DefaultListLimit    = 20
	MaxListLimit        = 100
	DefaultSitemapLimit = 200
	MaxSitemapLimit     = 500
)

type Config struct {
	Store            ports.Store
	Clock            clock.Clock
	Logger           *slog.Logger
	Auditor          ports.Auditor
	Publisher        ports.EventPublisher
	Schema           domain.Schema
	Currency         string
	MaxCategoryDepth int
	Limits           domain.ProductLimits
}

type Service struct {
	store            ports.Store
	clock            clock.Clock
	log              *slog.Logger
	auditor          ports.Auditor
	publisher        ports.EventPublisher
	schema           domain.Schema
	currency         string
	maxCategoryDepth int
	limits           domain.ProductLimits
}

func New(cfg Config) (*Service, error) {
	if cfg.Store == nil {
		return nil, fmt.Errorf("catalog: store is required")
	}
	if cfg.Clock == nil {
		cfg.Clock = clock.New()
	}
	if cfg.Logger == nil {
		cfg.Logger = logger.Nop()
	}
	if cfg.Auditor == nil {
		cfg.Auditor = ports.NoopAuditor{}
	}
	schema, err := domain.NormalizeSchema(cfg.Schema)
	if err != nil {
		return nil, fmt.Errorf("catalog: invalid schema: %w", err)
	}
	currency, err := domain.NormalizeCurrency(cfg.Currency)
	if err != nil {
		return nil, fmt.Errorf("catalog: invalid currency: %w", err)
	}
	maxCategoryDepth := cfg.MaxCategoryDepth
	if maxCategoryDepth <= 0 {
		maxCategoryDepth = domain.DefaultMaxCategoryDepth
	}

	return &Service{
		store:            cfg.Store,
		clock:            cfg.Clock,
		log:              cfg.Logger,
		auditor:          cfg.Auditor,
		publisher:        cfg.Publisher,
		schema:           schema,
		currency:         currency,
		maxCategoryDepth: maxCategoryDepth,
		limits:           cfg.Limits,
	}, nil
}

func (s *Service) Schema() domain.Schema {
	return s.schema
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
		s.logger(ctx).Error("catalog event publish failed",
			"event", event.EventName(),
			"error", err,
		)
	}
}
