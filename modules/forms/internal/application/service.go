package application

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/Night565/backend_kit/core/clock"
	"github.com/Night565/backend_kit/core/logger"
	"github.com/Night565/backend_kit/modules/forms/internal/application/ports"
)

const (
	DefaultListLimit    = 20
	MaxListLimit        = 100
	DefaultMaxDataBytes = 64 << 10
)

type Config struct {
	Store        ports.Store
	Clock        clock.Clock
	Logger       *slog.Logger
	Auditor      ports.Auditor
	Publisher    ports.EventPublisher
	MaxDataBytes int
}

type Service struct {
	store        ports.Store
	clock        clock.Clock
	log          *slog.Logger
	auditor      ports.Auditor
	publisher    ports.EventPublisher
	maxDataBytes int
}

func New(cfg Config) (*Service, error) {
	if cfg.Store == nil {
		return nil, fmt.Errorf("forms: store is required")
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
	if cfg.MaxDataBytes < 0 {
		return nil, fmt.Errorf("forms: max data bytes must not be negative")
	}
	if cfg.MaxDataBytes == 0 {
		cfg.MaxDataBytes = DefaultMaxDataBytes
	}

	return &Service{
		store:        cfg.Store,
		clock:        cfg.Clock,
		log:          cfg.Logger,
		auditor:      cfg.Auditor,
		publisher:    cfg.Publisher,
		maxDataBytes: cfg.MaxDataBytes,
	}, nil
}

func (s *Service) logger(ctx context.Context) *slog.Logger {
	if log := logger.FromContext(ctx); log != nil && log != slog.Default() {
		return log
	}
	return s.log
}
