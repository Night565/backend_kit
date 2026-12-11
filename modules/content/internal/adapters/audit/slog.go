package audit

import (
	"context"
	"log/slog"

	"github.com/Night565/backend_kit/modules/content/internal/application/ports"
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
	l.log.InfoContext(ctx, "content audit",
		"action", event.Action,
		"outcome", event.Outcome,
		"actor_id", event.ActorID.String(),
		"entry_id", event.EntryID.String(),
		"revision_id", event.RevisionID.String(),
		"version", event.Version,
	)
}
