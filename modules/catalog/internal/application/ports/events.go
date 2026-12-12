package ports

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/core/events"
)

const (
	EventProductPublished   = "catalog.product.published"
	EventProductScheduled   = "catalog.product.scheduled"
	EventProductUnpublished = "catalog.product.unpublished"
	EventProductUpdated     = "catalog.product.updated"
	EventProductSlugChanged = "catalog.product.slug_changed"

	EventCategorySlugChanged = "catalog.category.slug_changed"
)

type ProductPublishedEvent struct {
	ProductID   uuid.UUID `json:"product_id"`
	Slug        string    `json:"slug"`
	Version     int64     `json:"version"`
	PublishedAt time.Time `json:"published_at"`
	ActorID     uuid.UUID `json:"actor_id"`
}

func (e ProductPublishedEvent) EventName() string {
	return EventProductPublished
}

type ProductScheduledEvent struct {
	ProductID   uuid.UUID `json:"product_id"`
	Slug        string    `json:"slug"`
	Version     int64     `json:"version"`
	PublishedAt time.Time `json:"published_at"`
	ActorID     uuid.UUID `json:"actor_id"`
}

func (e ProductScheduledEvent) EventName() string {
	return EventProductScheduled
}

type ProductUnpublishedEvent struct {
	ProductID uuid.UUID `json:"product_id"`
	Slug      string    `json:"slug"`
	Version   int64     `json:"version"`
	Reason    string    `json:"reason"`
	At        time.Time `json:"at"`
	ActorID   uuid.UUID `json:"actor_id"`
}

func (e ProductUnpublishedEvent) EventName() string {
	return EventProductUnpublished
}

type ProductUpdatedEvent struct {
	ProductID uuid.UUID `json:"product_id"`
	Slug      string    `json:"slug"`
	Version   int64     `json:"version"`
	At        time.Time `json:"at"`
	ActorID   uuid.UUID `json:"actor_id"`
}

func (e ProductUpdatedEvent) EventName() string {
	return EventProductUpdated
}

type ProductSlugChangedEvent struct {
	ProductID uuid.UUID `json:"product_id"`
	OldSlug   string    `json:"old_slug"`
	NewSlug   string    `json:"new_slug"`
	Version   int64     `json:"version"`
	At        time.Time `json:"at"`
	ActorID   uuid.UUID `json:"actor_id"`
}

func (e ProductSlugChangedEvent) EventName() string {
	return EventProductSlugChanged
}

type CategorySlugChangedEvent struct {
	CategoryID uuid.UUID `json:"category_id"`
	OldSlug    string    `json:"old_slug"`
	NewSlug    string    `json:"new_slug"`
	Version    int64     `json:"version"`
	At         time.Time `json:"at"`
	ActorID    uuid.UUID `json:"actor_id"`
}

func (e CategorySlugChangedEvent) EventName() string {
	return EventCategorySlugChanged
}

type EventPublisher interface {
	Publish(ctx context.Context, event events.Event) error
}
