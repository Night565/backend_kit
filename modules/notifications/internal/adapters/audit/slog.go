package audit

import (
	"context"
	"log/slog"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/core/logger"
	"github.com/Night565/backend_kit/modules/notifications/internal/application/ports"
)

type Slog struct {
	log *slog.Logger
}

func New(log *slog.Logger) *Slog {
	if log == nil {
		log = logger.Nop()
	}
	return &Slog{log: log}
}

func (a *Slog) Record(ctx context.Context, event ports.AuditEvent) {
	attrs := make([]any, 0, 12)
	attrs = append(attrs, "action", event.Action, "outcome", event.Outcome)
	if event.ActorID != uuid.Nil {
		attrs = append(attrs, "actor_id", event.ActorID.String())
	}
	if event.TemplateID != uuid.Nil {
		attrs = append(attrs, "template_id", event.TemplateID.String())
	}
	if event.RuleID != uuid.Nil {
		attrs = append(attrs, "rule_id", event.RuleID.String())
	}
	if event.DeliveryID != uuid.Nil {
		attrs = append(attrs, "delivery_id", event.DeliveryID.String())
	}
	if event.Version > 0 {
		attrs = append(attrs, "version", event.Version)
	}

	log := logger.FromContext(ctx)
	if log == nil || log == slog.Default() {
		log = a.log
	}

	log.Info("notifications audit", attrs...)
}

var _ ports.Auditor = (*Slog)(nil)
