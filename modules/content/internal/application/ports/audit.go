package ports

import (
	"context"

	"github.com/google/uuid"
)

const (
	ActionEntryCreated          = "content.entry.created"
	ActionEntryUpdated          = "content.entry.updated"
	ActionEntryPublished        = "content.entry.published"
	ActionEntryUnpublished      = "content.entry.unpublished"
	ActionEntryArchived         = "content.entry.archived"
	ActionEntryUnarchived       = "content.entry.unarchived"
	ActionEntryRevisionRestored = "content.entry.revision_restored"

	AuditOutcomeSuccess = "success"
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

type NoopAuditor struct{}

func (NoopAuditor) Record(context.Context, AuditEvent) {}
