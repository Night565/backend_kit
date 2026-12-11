package notifications

import (
	"context"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/modules/notifications/internal/application/ports"
)

const (
	AuditActionTemplateCreated = ports.ActionTemplateCreated
	AuditActionTemplateUpdated = ports.ActionTemplateUpdated
	AuditActionTemplateDeleted = ports.ActionTemplateDeleted
	AuditActionRuleCreated     = ports.ActionRuleCreated
	AuditActionRuleUpdated     = ports.ActionRuleUpdated
	AuditActionRuleDeleted     = ports.ActionRuleDeleted
	AuditActionDeliveryRetried = ports.ActionDeliveryRetried
	AuditActionDeliveryTested  = ports.ActionDeliveryTested

	AuditOutcomeSuccess = ports.AuditOutcomeSuccess
)

type AuditEvent struct {
	Action     string
	Outcome    string
	ActorID    uuid.UUID
	TemplateID uuid.UUID
	RuleID     uuid.UUID
	DeliveryID uuid.UUID
	Version    int64
}

type Auditor interface {
	Record(ctx context.Context, event AuditEvent)
}
