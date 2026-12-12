package content

import (
	"context"
	"fmt"
	"net/http"

	"github.com/Night565/backend_kit/core/clock"
	"github.com/Night565/backend_kit/core/logger"
	"github.com/Night565/backend_kit/modules/content/internal/adapters/audit"
	"github.com/Night565/backend_kit/modules/content/internal/adapters/httpapi"
	"github.com/Night565/backend_kit/modules/content/internal/adapters/postgres"
	"github.com/Night565/backend_kit/modules/content/internal/application"
	"github.com/Night565/backend_kit/modules/content/internal/application/ports"
)

type Module struct {
	service *application.Service
	cleaner *application.Cleaner
	handler *httpapi.Handler
}

func New(cfg Config) (*Module, error) {
	if cfg.DB == nil {
		return nil, fmt.Errorf("content: database pool is required")
	}
	if cfg.Access == nil {
		return nil, fmt.Errorf("content: authorizer is required")
	}
	if cfg.Logger == nil {
		cfg.Logger = logger.Nop()
	}
	if cfg.Clock == nil {
		cfg.Clock = clock.New()
	}

	if cfg.MaxBodyBytes < 0 {
		return nil, fmt.Errorf("content: max body bytes must not be negative")
	}
	if cfg.MaxBodyBytes == 0 {
		cfg.MaxBodyBytes = DefaultMaxBodyBytes
	}
	if cfg.MaxContentBytes < 0 {
		return nil, fmt.Errorf("content: max content bytes must not be negative")
	}
	if cfg.MaxContentBytes == 0 {
		cfg.MaxContentBytes = DefaultMaxContentBytes
	}
	if int64(cfg.MaxContentBytes) >= cfg.MaxBodyBytes {
		return nil, fmt.Errorf("content: max content bytes must be less than max body bytes")
	}
	if cfg.RevisionsPerEntry < 0 {
		return nil, fmt.Errorf("content: revisions per entry must not be negative")
	}
	if cfg.RevisionsPerEntry == 0 {
		cfg.RevisionsPerEntry = DefaultRevisionsPerEntry
	}
	if cfg.ArchivedRetention < 0 {
		return nil, fmt.Errorf("content: archived retention must not be negative")
	}

	store, err := postgres.NewStore(cfg.DB)
	if err != nil {
		return nil, fmt.Errorf("content: %w", err)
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
		Store:           store,
		Clock:           cfg.Clock,
		Logger:          cfg.Logger,
		Auditor:         auditor,
		Publisher:       publisher,
		MaxContentBytes: cfg.MaxContentBytes,
	})
	if err != nil {
		return nil, fmt.Errorf("content: %w", err)
	}

	cleaner, err := application.NewCleaner(application.CleanupConfig{
		Store:             store,
		Clock:             cfg.Clock,
		Logger:            cfg.Logger,
		RevisionsPerEntry: cfg.RevisionsPerEntry,
		ArchivedRetention: cfg.ArchivedRetention,
	})
	if err != nil {
		return nil, fmt.Errorf("content: %w", err)
	}

	handler, err := httpapi.New(httpapi.Config{
		Service: service,
		Access:  cfg.Access,
		Clock:   cfg.Clock,
		CSRF: httpapi.CSRFConfig{
			Disable:    cfg.CSRF.Disable,
			CookieName: cfg.CSRF.CookieName,
			HeaderName: cfg.CSRF.HeaderName,
			Domain:     cfg.CSRF.Domain,
			Secure:     cfg.CSRF.Secure,
			MaxAge:     cfg.CSRF.MaxAge,
		},
		MaxBodyBytes: cfg.MaxBodyBytes,
	})
	if err != nil {
		return nil, fmt.Errorf("content: %w", err)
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

func (m *Module) PublishedRefs(ctx context.Context, cursor string, limit int) (PublishedRefsPage, error) {
	result, err := m.service.PublishedRefs(ctx, application.PublishedRefsInput{Limit: limit, Cursor: cursor})
	if err != nil {
		return PublishedRefsPage{}, err
	}

	refs := make([]PublishedRef, 0, len(result.Refs))
	for _, ref := range result.Refs {
		refs = append(refs, PublishedRef{
			EntryID:     ref.EntryID,
			Type:        ref.Type.String(),
			Slug:        ref.Slug,
			PublishedAt: ref.PublishedAt,
			NoIndex:     ref.NoIndex,
		})
	}
	return PublishedRefsPage{Refs: refs, NextCursor: result.NextCursor}, nil
}

func (m *Module) Cleanup(ctx context.Context, opts CleanupOptions) (CleanupResult, error) {
	result, err := m.cleaner.Run(ctx, application.CleanupOptions{
		Batch:             opts.Batch,
		RevisionsPerEntry: opts.RevisionsPerEntry,
		ArchivedRetention: opts.ArchivedRetention,
	})
	if err != nil {
		return CleanupResult{}, err
	}
	return CleanupResult{
		Revisions: result.Revisions,
		Archived:  result.Archived,
	}, nil
}

type publicAuditor struct {
	auditor Auditor
}

func (a publicAuditor) Record(ctx context.Context, event ports.AuditEvent) {
	a.auditor.Record(ctx, AuditEvent{
		Action:     event.Action,
		Outcome:    event.Outcome,
		ActorID:    event.ActorID,
		EntryID:    event.EntryID,
		RevisionID: event.RevisionID,
		Version:    event.Version,
	})
}
