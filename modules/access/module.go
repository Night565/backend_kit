package access

import (
	"context"
	"fmt"
	"net/http"

	"github.com/Night565/backend_kit/core/clock"
	"github.com/Night565/backend_kit/core/logger"
	"github.com/Night565/backend_kit/modules/access/internal/adapters/audit"
	"github.com/Night565/backend_kit/modules/access/internal/adapters/httpapi"
	"github.com/Night565/backend_kit/modules/access/internal/adapters/postgres"
	"github.com/Night565/backend_kit/modules/access/internal/application"
	"github.com/Night565/backend_kit/modules/access/internal/application/ports"
)

const defaultMaxBody = 64 << 10

type authorizer interface {
	Can(ctx context.Context, role, permission string) (bool, error)
	Rights(ctx context.Context, role string) (application.Rights, error)
	SetRolePermissions(ctx context.Context, in application.SetRolePermissionsInput) (application.PermissionSet, error)
}

type Module struct {
	service authorizer
	handler *httpapi.Handler
}

func New(cfg Config) (*Module, error) {
	if cfg.DB == nil {
		return nil, fmt.Errorf("access: database pool is required")
	}
	if cfg.Logger == nil {
		cfg.Logger = logger.Nop()
	}
	if cfg.Clock == nil {
		cfg.Clock = clock.New()
	}
	if cfg.MaxBodyBytes < 0 {
		return nil, fmt.Errorf("access: max body bytes must not be negative")
	}
	if cfg.MaxBodyBytes == 0 {
		cfg.MaxBodyBytes = defaultMaxBody
	}

	store, err := postgres.NewStore(cfg.DB)
	if err != nil {
		return nil, fmt.Errorf("access: %w", err)
	}

	auditor := ports.Auditor(audit.New(cfg.Logger))
	if cfg.Auditor != nil {
		auditor = publicAuditor{auditor: cfg.Auditor}
	}

	service, err := application.New(application.Config{
		Store:   store,
		Clock:   cfg.Clock,
		Auditor: auditor,
	})
	if err != nil {
		return nil, fmt.Errorf("access: %w", err)
	}

	handler, err := httpapi.New(httpapi.Config{
		Service: service,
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
		return nil, fmt.Errorf("access: %w", err)
	}

	return &Module{
		service: service,
		handler: handler,
	}, nil
}

func (m *Module) Handler() http.Handler {
	return m.handler
}

type publicAuditor struct {
	auditor Auditor
}

func (a publicAuditor) Record(ctx context.Context, event ports.AuditEvent) {
	a.auditor.Record(ctx, AuditEvent{
		Action:  event.Action,
		Outcome: event.Outcome,
		ActorID: event.ActorID,
		Added:   event.Added,
		Removed: event.Removed,
		Version: event.Version,
	})
}
