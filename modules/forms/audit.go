package forms

import (
	"context"

	"github.com/google/uuid"
)

const (
	AuditActionFormCreated       = "forms.form.created"
	AuditActionFormUpdated       = "forms.form.updated"
	AuditActionFormArchived      = "forms.form.archived"
	AuditActionSubmissionUpdated = "forms.submission.updated"
	AuditActionSubmissionDeleted = "forms.submission.deleted"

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
