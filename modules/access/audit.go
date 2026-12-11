package access

import (
	"context"

	"github.com/google/uuid"
)

const (
	AuditActionPermissionsUpdated = "access.permissions.updated"

	AuditOutcomeSuccess = "success"
)

type AuditEvent struct {
	Action  string
	Outcome string
	ActorID uuid.UUID
	Added   []string
	Removed []string
	Version int64
}

type Auditor interface {
	Record(ctx context.Context, event AuditEvent)
}
