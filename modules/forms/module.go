package forms

import (
	"context"
	"fmt"
	"net/http"

	"github.com/Night565/backend_kit/core/clock"
	"github.com/Night565/backend_kit/core/logger"
	"github.com/Night565/backend_kit/modules/forms/internal/adapters/audit"
	"github.com/Night565/backend_kit/modules/forms/internal/adapters/httpapi"
	"github.com/Night565/backend_kit/modules/forms/internal/adapters/postgres"
	"github.com/Night565/backend_kit/modules/forms/internal/application"
	"github.com/Night565/backend_kit/modules/forms/internal/application/ports"
)

type Module struct {
	service *application.Service
	cleaner *application.Cleaner
	handler *httpapi.Handler
}

func New(cfg Config) (*Module, error) {
	if cfg.DB == nil {
		return nil, fmt.Errorf("forms: database pool is required")
	}
	if cfg.Access == nil {
		return nil, fmt.Errorf("forms: authorizer is required")
	}
	if cfg.Logger == nil {
		cfg.Logger = logger.Nop()
	}
	if cfg.Clock == nil {
		cfg.Clock = clock.New()
	}

	if cfg.MaxBodyBytes < 0 {
		return nil, fmt.Errorf("forms: max body bytes must not be negative")
	}
	if cfg.MaxBodyBytes == 0 {
		cfg.MaxBodyBytes = DefaultMaxBodyBytes
	}
	if cfg.PublicMaxBodyBytes < 0 {
		return nil, fmt.Errorf("forms: public max body bytes must not be negative")
	}
	if cfg.PublicMaxBodyBytes == 0 {
		cfg.PublicMaxBodyBytes = DefaultPublicMaxBodyBytes
	}
	if cfg.PublicMaxBodyBytes > cfg.MaxBodyBytes {
		return nil, fmt.Errorf("forms: public max body bytes must not exceed max body bytes")
	}
	if cfg.MaxDataBytes < 0 {
		return nil, fmt.Errorf("forms: max data bytes must not be negative")
	}
	if cfg.MaxDataBytes == 0 {
		cfg.MaxDataBytes = DefaultMaxDataBytes
	}

	if cfg.Retention < 0 || cfg.SpamRetention < 0 || cfg.DeletedRetention < 0 {
		return nil, fmt.Errorf("forms: retention must not be negative")
	}
	if cfg.SpamRetention == 0 {
		cfg.SpamRetention = DefaultSpamRetention
	}
	if cfg.DeletedRetention == 0 {
		cfg.DeletedRetention = DefaultDeletedRetention
	}

	store, err := postgres.NewStore(cfg.DB)
	if err != nil {
		return nil, fmt.Errorf("forms: %w", err)
	}

	auditor := ports.Auditor(audit.New(cfg.Logger))
	if cfg.Auditor != nil {
		auditor = publicAuditor{auditor: cfg.Auditor}
	}

	var publisher ports.EventPublisher
	if cfg.Publisher != nil {
		publisher = cfg.Publisher
	}

	service, err := application.New(application.Config{
		Store:        store,
		Clock:        cfg.Clock,
		Logger:       cfg.Logger,
		Auditor:      auditor,
		Publisher:    publisher,
		MaxDataBytes: cfg.MaxDataBytes,
	})
	if err != nil {
		return nil, fmt.Errorf("forms: %w", err)
	}

	cleaner, err := application.NewCleaner(application.CleanupConfig{
		Store:            store,
		Clock:            cfg.Clock,
		Logger:           cfg.Logger,
		Retention:        cfg.Retention,
		SpamRetention:    cfg.SpamRetention,
		DeletedRetention: cfg.DeletedRetention,
	})
	if err != nil {
		return nil, fmt.Errorf("forms: %w", err)
	}

	handler, err := httpapi.New(httpapi.Config{
		Service: service,
		Access:  cfg.Access,
		CSRF: httpapi.CSRFConfig{
			Disable:    cfg.CSRF.Disable,
			CookieName: cfg.CSRF.CookieName,
			HeaderName: cfg.CSRF.HeaderName,
			Domain:     cfg.CSRF.Domain,
			Secure:     cfg.CSRF.Secure,
			MaxAge:     cfg.CSRF.MaxAge,
		},
		RateLimit: httpapi.RateLimitConfig{
			Disable:        cfg.RateLimit.Disable,
			FailClosed:     cfg.RateLimit.FailClosed,
			Limiter:        cfg.RateLimit.Limiter,
			LimiterFactory: cfg.RateLimit.LimiterFactory,
			Submit: httpapi.RateLimitRule{
				PerMinute: cfg.RateLimit.Submit.PerMinute,
				Burst:     cfg.RateLimit.Submit.Burst,
			},
		},
		MaxBodyBytes:       cfg.MaxBodyBytes,
		PublicMaxBodyBytes: cfg.PublicMaxBodyBytes,
	})
	if err != nil {
		return nil, fmt.Errorf("forms: %w", err)
	}

	return &Module{
		service: service,
		cleaner: cleaner,
		handler: handler,
	}, nil
}

func (m *Module) Handler() http.Handler {
	return m.handler
}

func (m *Module) Cleanup(ctx context.Context, opts CleanupOptions) (CleanupResult, error) {
	result, err := m.cleaner.Run(ctx, application.CleanupOptions{
		Batch:            opts.Batch,
		Retention:        opts.Retention,
		SpamRetention:    opts.SpamRetention,
		DeletedRetention: opts.DeletedRetention,
	})
	if err != nil {
		return CleanupResult{}, err
	}
	return CleanupResult{
		Submissions: result.Submissions,
		Spam:        result.Spam,
		Deleted:     result.Deleted,
	}, nil
}

type publicAuditor struct {
	auditor Auditor
}

func (a publicAuditor) Record(ctx context.Context, event ports.AuditEvent) {
	a.auditor.Record(ctx, AuditEvent{
		Action:       event.Action,
		Outcome:      event.Outcome,
		ActorID:      event.ActorID,
		FormID:       event.FormID,
		SubmissionID: event.SubmissionID,
		Version:      event.Version,
	})
}
