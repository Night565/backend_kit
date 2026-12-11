package ports

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/core/events"
)

const (
	EventEntryPublished   = "content.entry.published"
	EventEntryScheduled   = "content.entry.scheduled"
	EventEntryUnpublished = "content.entry.unpublished"
)

type EntryPublishedEvent struct {
	EntryID     uuid.UUID `json:"entry_id"`
	Type        string    `json:"type"`
	Slug        string    `json:"slug"`
	Revision    int       `json:"revision"`
	PublishedAt time.Time `json:"published_at"`
	ActorID     uuid.UUID `json:"actor_id"`
}

func (e EntryPublishedEvent) EventName() string {
	return EventEntryPublished
}

type EntryScheduledEvent struct {
	EntryID     uuid.UUID `json:"entry_id"`
	Type        string    `json:"type"`
	Slug        string    `json:"slug"`
	Revision    int       `json:"revision"`
	PublishedAt time.Time `json:"published_at"`
	ActorID     uuid.UUID `json:"actor_id"`
}

func (e EntryScheduledEvent) EventName() string {
	return EventEntryScheduled
}

type EntryUnpublishedEvent struct {
	EntryID  uuid.UUID `json:"entry_id"`
	Type     string    `json:"type"`
	Slug     string    `json:"slug"`
	Revision int       `json:"revision"`
	Reason   string    `json:"reason"`
	At       time.Time `json:"at"`
	ActorID  uuid.UUID `json:"actor_id"`
}

func (e EntryUnpublishedEvent) EventName() string {
	return EventEntryUnpublished
}

type EventPublisher interface {
	Publish(ctx context.Context, event events.Event) error
}
