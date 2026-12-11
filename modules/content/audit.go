package content

import (
	"context"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/modules/content/internal/application/ports"
)

const (
	AuditActionEntryCreated          = ports.ActionEntryCreated
	AuditActionEntryUpdated          = ports.ActionEntryUpdated
	AuditActionEntryPublished        = ports.ActionEntryPublished
	AuditActionEntryUnpublished      = ports.ActionEntryUnpublished
	AuditActionEntryArchived         = ports.ActionEntryArchived
	AuditActionEntryUnarchived       = ports.ActionEntryUnarchived
	AuditActionEntryRevisionRestored = ports.ActionEntryRevisionRestored

	AuditOutcomeSuccess = ports.AuditOutcomeSuccess
)

type AuditEvent struct {
	Action     string
	Outcome    string
	ActorID    uuid.UUID
	EntryID    uuid.UUID
	RevisionID uuid.UUID
	Version    int64
}

type Auditor interface {
	Record(ctx context.Context, event AuditEvent)
}
