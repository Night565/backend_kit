package audit

import (
	"context"
	"log/slog"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/core/logger"
	"github.com/Night565/backend_kit/modules/auth/internal/application/ports"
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
	attrs := make([]any, 0, 8)
	attrs = append(attrs, "action", event.Action, "outcome", event.Outcome)
	if event.UserID != uuid.Nil {
		attrs = append(attrs, "user_id", event.UserID.String())
	}
	if event.SessionID != uuid.Nil {
		attrs = append(attrs, "session_id", event.SessionID.String())
	}
	if event.IP != "" {
		attrs = append(attrs, "ip", event.IP)
	}
	if event.UserAgent != "" {
		attrs = append(attrs, "user_agent", event.UserAgent)
	}
	if event.Reason != "" {
		attrs = append(attrs, "reason", event.Reason)
	}

	log := logger.FromContext(ctx)
	if log == nil || log == slog.Default() {
		log = a.log
	}

	if event.Outcome == ports.AuditOutcomeFailure {
		log.Warn("auth audit", attrs...)
		return
	}
	log.Info("auth audit", attrs...)
}

var _ ports.Auditor = (*Slog)(nil)
