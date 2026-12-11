package audit

import (
	"context"
	"log/slog"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/core/logger"
	"github.com/Night565/backend_kit/modules/media/internal/application/ports"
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
	attrs := make([]any, 0, 10)
	attrs = append(attrs, "action", event.Action, "outcome", event.Outcome)
	if event.ActorID != uuid.Nil {
		attrs = append(attrs, "actor_id", event.ActorID.String())
	}
	if event.AssetID != uuid.Nil {
		attrs = append(attrs, "asset_id", event.AssetID.String())
	}
	if event.Version > 0 {
		attrs = append(attrs, "version", event.Version)
	}
	if event.Visibility != "" {
		attrs = append(attrs, "visibility", event.Visibility)
	}
	if event.Reason != "" {
		attrs = append(attrs, "reason", event.Reason)
	}

	log := logger.FromContext(ctx)
	if log == nil || log == slog.Default() {
		log = a.log
	}
	if event.Outcome == ports.AuditOutcomeFailure {
		log.Warn("media audit", attrs...)
		return
	}
	log.Info("media audit", attrs...)
}

var _ ports.Auditor = (*Slog)(nil)
