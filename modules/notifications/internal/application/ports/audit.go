package ports

import (
	"context"

	"github.com/google/uuid"
)

const (
	ActionTemplateCreated = "notifications.template.created"
	ActionTemplateUpdated = "notifications.template.updated"
	ActionTemplateDeleted = "notifications.template.deleted"
	ActionRuleCreated     = "notifications.rule.created"
	ActionRuleUpdated     = "notifications.rule.updated"
	ActionRuleDeleted     = "notifications.rule.deleted"
	ActionDeliveryRetried = "notifications.delivery.retried"
	ActionDeliveryTested  = "notifications.delivery.tested"

	AuditOutcomeSuccess = "success"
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

type NoopAuditor struct{}

func (NoopAuditor) Record(context.Context, AuditEvent) {}
