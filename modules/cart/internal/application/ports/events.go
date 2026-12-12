package ports

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/core/events"
)

const EventUpdated = "cart.updated"

type UpdatedEvent struct {
	CartID         uuid.UUID  `json:"cart_id"`
	UserID         *uuid.UUID `json:"user_id,omitempty"`
	ItemCount      int        `json:"item_count"`
	TotalQuantity  int        `json:"total_quantity"`
	SubtotalAmount int64      `json:"subtotal_amount"`
	Currency       string     `json:"currency"`
	At             time.Time  `json:"at"`
}

func (e UpdatedEvent) EventName() string {
	return EventUpdated
}

type EventPublisher interface {
	Publish(ctx context.Context, event events.Event) error
}
