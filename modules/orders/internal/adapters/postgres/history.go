package postgres

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/core/database"
	"github.com/Night565/backend_kit/modules/orders/internal/application/ports"
	"github.com/Night565/backend_kit/modules/orders/internal/domain"
)

const historyColumns = `id, order_id, event_type, from_status, to_status, from_payment_status,
	to_payment_status, actor_type, actor_id, comment, created_at`

type historyRepository struct {
	db database.DBTX
}

func (r *historyRepository) Create(ctx context.Context, entry domain.HistoryEntry) error {
	var fromStatus, toStatus, fromPayment, toPayment *string
	if entry.FromStatus != nil {
		value := entry.FromStatus.String()
		fromStatus = &value
	}
	if entry.ToStatus != nil {
		value := entry.ToStatus.String()
		toStatus = &value
	}
	if entry.FromPaymentStatus != nil {
		value := entry.FromPaymentStatus.String()
		fromPayment = &value
	}
	if entry.ToPaymentStatus != nil {
		value := entry.ToPaymentStatus.String()
		toPayment = &value
	}

	_, err := r.db.Exec(ctx, `
		INSERT INTO orders_history (
			id, order_id, event_type, from_status, to_status, from_payment_status,
			to_payment_status, actor_type, actor_id, comment, created_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`,
		entry.ID,
		entry.OrderID,
		entry.EventType,
		fromStatus,
		toStatus,
		fromPayment,
		toPayment,
		entry.ActorType,
		entry.ActorID,
		entry.Comment,
		entry.CreatedAt,
	)
	if err != nil {
		return fmt.Errorf("postgres: create order history: %w", err)
	}
	return nil
}

func (r *historyRepository) ListByOrder(ctx context.Context, orderID uuid.UUID) ([]domain.HistoryEntry, error) {
	rows, err := r.db.Query(ctx, `
		SELECT `+historyColumns+`
		FROM orders_history
		WHERE order_id = $1
		ORDER BY created_at, id`, orderID)
	if err != nil {
		return nil, fmt.Errorf("postgres: list order history: %w", err)
	}
	defer rows.Close()

	entries := make([]domain.HistoryEntry, 0)
	for rows.Next() {
		var entry domain.HistoryEntry
		var fromStatus, toStatus, fromPayment, toPayment *string
		if err := rows.Scan(
			&entry.ID,
			&entry.OrderID,
			&entry.EventType,
			&fromStatus,
			&toStatus,
			&fromPayment,
			&toPayment,
			&entry.ActorType,
			&entry.ActorID,
			&entry.Comment,
			&entry.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("postgres: scan order history: %w", err)
		}
		if fromStatus != nil {
			value := domain.Status(*fromStatus)
			entry.FromStatus = &value
		}
		if toStatus != nil {
			value := domain.Status(*toStatus)
			entry.ToStatus = &value
		}
		if fromPayment != nil {
			value := domain.PaymentStatus(*fromPayment)
			entry.FromPaymentStatus = &value
		}
		if toPayment != nil {
			value := domain.PaymentStatus(*toPayment)
			entry.ToPaymentStatus = &value
		}
		entries = append(entries, entry)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres: iterate order history: %w", err)
	}
	return entries, nil
}

var _ ports.HistoryRepository = (*historyRepository)(nil)
