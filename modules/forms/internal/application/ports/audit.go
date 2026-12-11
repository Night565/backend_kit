package ports

import (
	"context"

	"github.com/google/uuid"
)

const (
	ActionFormCreated       = "forms.form.created"
	ActionFormUpdated       = "forms.form.updated"
	ActionFormArchived      = "forms.form.archived"
	ActionSubmissionUpdated = "forms.submission.updated"
	ActionSubmissionDeleted = "forms.submission.deleted"

	AuditOutcomeSuccess = "success"
)

type AuditEvent struct {
	Action       string
	Outcome      string
	ActorID      uuid.UUID
	FormID       uuid.UUID
	SubmissionID uuid.UUID
	Version      int64
}

type Auditor interface {
	Record(ctx context.Context, event AuditEvent)
}

type NoopAuditor struct{}

func (NoopAuditor) Record(context.Context, AuditEvent) {}
