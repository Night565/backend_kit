package catalog

import (
	"context"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/modules/catalog/internal/application/ports"
)

const (
	AuditActionCategoryCreated    = ports.ActionCategoryCreated
	AuditActionCategoryUpdated    = ports.ActionCategoryUpdated
	AuditActionCategoryArchived   = ports.ActionCategoryArchived
	AuditActionCategoryUnarchived = ports.ActionCategoryUnarchived

	AuditActionProductCreated     = ports.ActionProductCreated
	AuditActionProductUpdated     = ports.ActionProductUpdated
	AuditActionProductPublished   = ports.ActionProductPublished
	AuditActionProductUnpublished = ports.ActionProductUnpublished
	AuditActionProductArchived    = ports.ActionProductArchived
	AuditActionProductUnarchived  = ports.ActionProductUnarchived
	AuditActionProductSlugChanged = ports.ActionProductSlugChanged

	AuditOutcomeSuccess = ports.AuditOutcomeSuccess
)

type AuditEvent struct {
	Action     string
	Outcome    string
	ActorID    uuid.UUID
	CategoryID uuid.UUID
	ProductID  uuid.UUID
	Version    int64
}

type Auditor interface {
	Record(ctx context.Context, event AuditEvent)
}

type publicAuditor struct {
	auditor Auditor
}

func (a publicAuditor) Record(ctx context.Context, event ports.AuditEvent) {
	a.auditor.Record(ctx, AuditEvent{
		Action:     event.Action,
		Outcome:    event.Outcome,
		ActorID:    event.ActorID,
		CategoryID: event.CategoryID,
		ProductID:  event.ProductID,
		Version:    event.Version,
	})
}
