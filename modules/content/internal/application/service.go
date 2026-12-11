package application

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/Night565/backend_kit/core/clock"
	"github.com/Night565/backend_kit/core/events"
	"github.com/Night565/backend_kit/core/logger"
	"github.com/Night565/backend_kit/modules/content/internal/application/ports"
)

const (
	DefaultListLimit       = 20
	MaxListLimit           = 100
	DefaultMaxContentBytes = 256 << 10
)

type Config struct {
	Store           ports.Store
	Clock           clock.Clock
	Logger          *slog.Logger
	Auditor         ports.Auditor
	Publisher       ports.EventPublisher
	MaxContentBytes int
}

type Service struct {
	store           ports.Store
	clock           clock.Clock
	log             *slog.Logger
	auditor         ports.Auditor
	publisher       ports.EventPublisher
	maxContentBytes int
}

func New(cfg Config) (*Service, error) {
	if cfg.Store == nil {
		return nil, fmt.Errorf("content: store is required")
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
	if cfg.MaxContentBytes < 0 {
		return nil, fmt.Errorf("content: max content bytes must not be negative")
	}
	if cfg.MaxContentBytes == 0 {
		cfg.MaxContentBytes = DefaultMaxContentBytes
	}

	return &Service{
		store:           cfg.Store,
		clock:           cfg.Clock,
		log:             cfg.Logger,
		auditor:         cfg.Auditor,
		publisher:       cfg.Publisher,
		maxContentBytes: cfg.MaxContentBytes,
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
		s.logger(ctx).Error("content event publish failed",
			"event", event.EventName(),
			"error", err,
		)
	}
}
