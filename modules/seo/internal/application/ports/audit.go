package ports

import (
	"context"

	"github.com/google/uuid"
)

const (
	ActionRedirectCreated = "seo.redirect.created"
	ActionRedirectUpdated = "seo.redirect.updated"
	ActionRedirectDeleted = "seo.redirect.deleted"

	AuditOutcomeSuccess = "success"
)

type AuditEvent struct {
	Action     string
	Outcome    string
	ActorID    uuid.UUID
	RedirectID uuid.UUID
	Version    int64
}

type Auditor interface {
	Record(ctx context.Context, event AuditEvent)
}

type NoopAuditor struct{}

func (NoopAuditor) Record(context.Context, AuditEvent) {}
