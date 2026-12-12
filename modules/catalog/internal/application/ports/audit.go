package ports

import (
	"context"

	"github.com/google/uuid"
)

const (
	ActionCategoryCreated    = "catalog.category.created"
	ActionCategoryUpdated    = "catalog.category.updated"
	ActionCategoryArchived   = "catalog.category.archived"
	ActionCategoryUnarchived = "catalog.category.unarchived"

	ActionProductCreated     = "catalog.product.created"
	ActionProductUpdated     = "catalog.product.updated"
	ActionProductPublished   = "catalog.product.published"
	ActionProductUnpublished = "catalog.product.unpublished"
	ActionProductArchived    = "catalog.product.archived"
	ActionProductUnarchived  = "catalog.product.unarchived"
	ActionProductSlugChanged = "catalog.product.slug_changed"

	AuditOutcomeSuccess = "success"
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

type NoopAuditor struct{}

func (NoopAuditor) Record(context.Context, AuditEvent) {}
