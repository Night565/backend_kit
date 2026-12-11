package application

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/Night565/backend_kit/core/clock"
	"github.com/Night565/backend_kit/core/logger"
	"github.com/Night565/backend_kit/modules/media/internal/application/ports"
)

const (
	DefaultMaxUploadBytes = 15 << 20
	DefaultRetention      = 7 * 24 * time.Hour
	DefaultMaxConcurrent  = 2
)

type Config struct {
	Store          ports.Store
	Blobs          ports.BlobStore
	Processor      ports.Processor
	Clock          clock.Clock
	Logger         *slog.Logger
	Auditor        ports.Auditor
	MaxUploadBytes int64
	MaxConcurrent  int
	Retention      time.Duration
}

type Service struct {
	store          ports.Store
	blobs          ports.BlobStore
	processor      ports.Processor
	clock          clock.Clock
	log            *slog.Logger
	auditor        ports.Auditor
	maxUploadBytes int64
	slots          chan struct{}
	retention      time.Duration
}

func New(cfg Config) (*Service, error) {
	if cfg.Store == nil {
		return nil, fmt.Errorf("media: store is required")
	}
	if cfg.Blobs == nil {
		return nil, fmt.Errorf("media: blob store is required")
	}
	if cfg.Processor == nil {
		return nil, fmt.Errorf("media: image processor is required")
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
	if cfg.MaxUploadBytes <= 0 {
		cfg.MaxUploadBytes = DefaultMaxUploadBytes
	}
	if cfg.MaxConcurrent <= 0 {
		cfg.MaxConcurrent = DefaultMaxConcurrent
	}
	if cfg.Retention < 0 {
		return nil, fmt.Errorf("media: retention must not be negative")
	}
	if cfg.Retention == 0 {
		cfg.Retention = DefaultRetention
	}

	return &Service{
		store:          cfg.Store,
		blobs:          cfg.Blobs,
		processor:      cfg.Processor,
		clock:          cfg.Clock,
		log:            cfg.Logger,
		auditor:        cfg.Auditor,
		maxUploadBytes: cfg.MaxUploadBytes,
		slots:          make(chan struct{}, cfg.MaxConcurrent),
		retention:      cfg.Retention,
	}, nil
}

func (s *Service) acquire(ctx context.Context) (func(), error) {
	select {
	case s.slots <- struct{}{}:
		return func() { <-s.slots }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (s *Service) logger(ctx context.Context) *slog.Logger {
	if log := logger.FromContext(ctx); log != nil && log != slog.Default() {
		return log
	}
	return s.log
}
