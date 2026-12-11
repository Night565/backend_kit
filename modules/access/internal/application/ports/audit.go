package ports

import (
	"context"

	"github.com/google/uuid"
)

const (
	ActionPermissionsUpdated = "access.permissions.updated"

	AuditOutcomeSuccess = "success"
	AuditOutcomeFailure = "failure"
)

type AuditEvent struct {
	Action  string
	Outcome string
	ActorID uuid.UUID
	Added   []string
	Removed []string
	Version int64
	Reason  string
}

type Auditor interface {
	Record(ctx context.Context, event AuditEvent)
}

type NoopAuditor struct{}

func (NoopAuditor) Record(context.Context, AuditEvent) {}
