package audit

import (
	"context"
	"log/slog"

	"github.com/Night565/backend_kit/modules/seo/internal/application/ports"
)

type Logger struct {
	log *slog.Logger
}

func New(log *slog.Logger) *Logger {
	if log == nil {
		log = slog.Default()
	}
	return &Logger{log: log}
}

func (l *Logger) Record(ctx context.Context, event ports.AuditEvent) {
	l.log.InfoContext(ctx, "seo audit",
		"action", event.Action,
		"outcome", event.Outcome,
		"actor_id", event.ActorID.String(),
		"redirect_id", event.RedirectID.String(),
		"version", event.Version,
	)
}
