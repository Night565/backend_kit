package ports

import (
	"context"

	"github.com/google/uuid"
)

type AuditEvent struct {
	Action    string
	Outcome   string
	UserID    uuid.UUID
	SessionID uuid.UUID
	IP        string
	UserAgent string
	Reason    string
}

const (
	AuditOutcomeSuccess = "success"
	AuditOutcomeFailure = "failure"
)

type Auditor interface {
	Record(ctx context.Context, event AuditEvent)
}

type NoopAuditor struct{}

func (NoopAuditor) Record(context.Context, AuditEvent) {}
