package ports

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/core/events"
)

const EventSubmissionCreated = "forms.submission.created"

type SubmissionCreatedEvent struct {
	SubmissionID uuid.UUID
	FormID       uuid.UUID
	FormSlug     string
	FormTitle    string
	Data         map[string]any
	CreatedAt    time.Time
}

func (e SubmissionCreatedEvent) EventName() string {
	return EventSubmissionCreated
}

type EventPublisher interface {
	Publish(ctx context.Context, event events.Event) error
}
