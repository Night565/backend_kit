package ports

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/core/events"
)

const EventSubmissionCreated = "forms.submission.created"

type SubmissionCreatedEvent struct {
	SubmissionID uuid.UUID      `json:"submission_id"`
	FormID       uuid.UUID      `json:"form_id"`
	FormSlug     string         `json:"form_slug"`
	FormTitle    string         `json:"form_title"`
	Data         map[string]any `json:"data"`
	CreatedAt    time.Time      `json:"created_at"`
}

func (e SubmissionCreatedEvent) EventName() string {
	return EventSubmissionCreated
}

type EventPublisher interface {
	Publish(ctx context.Context, event events.Event) error
}
