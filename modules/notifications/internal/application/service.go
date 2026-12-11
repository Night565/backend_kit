package application

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/Night565/backend_kit/core/clock"
	"github.com/Night565/backend_kit/core/logger"
	"github.com/Night565/backend_kit/modules/notifications/internal/application/ports"
)

const (
	DefaultListLimit     = 20
	MaxListLimit         = 100
	DefaultMaxMessage    = 256 << 10
	DefaultMaxData       = 64 << 10
	DefaultMaxRecipients = 50
	DefaultMaxAttempts   = 8
)

type Config struct {
	Store            ports.Store
	Clock            clock.Clock
	Logger           *slog.Logger
	Auditor          ports.Auditor
	MaxTemplateBytes int
	MaxMessageBytes  int
	MaxDataBytes     int
	MaxRecipients    int
	MaxAttempts      int
}

type Service struct {
	store            ports.Store
	clock            clock.Clock
	log              *slog.Logger
	auditor          ports.Auditor
	maxTemplateBytes int
	maxMessageBytes  int
	maxDataBytes     int
	maxRecipients    int
	maxAttempts      int
}

func New(cfg Config) (*Service, error) {
	if cfg.Store == nil {
		return nil, fmt.Errorf("notifications: store is required")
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
	if cfg.MaxTemplateBytes < 0 {
		return nil, fmt.Errorf("notifications: max template bytes must not be negative")
	}
	if cfg.MaxTemplateBytes == 0 {
		cfg.MaxTemplateBytes = 128 << 10
	}
	if cfg.MaxMessageBytes < 0 {
		return nil, fmt.Errorf("notifications: max message bytes must not be negative")
	}
	if cfg.MaxMessageBytes == 0 {
		cfg.MaxMessageBytes = DefaultMaxMessage
	}
	if cfg.MaxDataBytes < 0 {
		return nil, fmt.Errorf("notifications: max data bytes must not be negative")
	}
	if cfg.MaxDataBytes == 0 {
		cfg.MaxDataBytes = DefaultMaxData
	}
	if cfg.MaxRecipients < 0 {
		return nil, fmt.Errorf("notifications: max recipients must not be negative")
	}
	if cfg.MaxRecipients == 0 {
		cfg.MaxRecipients = DefaultMaxRecipients
	}
	if cfg.MaxAttempts < 0 {
		return nil, fmt.Errorf("notifications: max attempts must not be negative")
	}
	if cfg.MaxAttempts == 0 {
		cfg.MaxAttempts = DefaultMaxAttempts
	}

	return &Service{
		store:            cfg.Store,
		clock:            cfg.Clock,
		log:              cfg.Logger,
		auditor:          cfg.Auditor,
		maxTemplateBytes: cfg.MaxTemplateBytes,
		maxMessageBytes:  cfg.MaxMessageBytes,
		maxDataBytes:     cfg.MaxDataBytes,
		maxRecipients:    cfg.MaxRecipients,
		maxAttempts:      cfg.MaxAttempts,
	}, nil
}

func (s *Service) logger(ctx context.Context) *slog.Logger {
	if log := logger.FromContext(ctx); log != nil && log != slog.Default() {
		return log
	}
	return s.log
}
