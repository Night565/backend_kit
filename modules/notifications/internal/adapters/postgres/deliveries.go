package postgres

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Night565/backend_kit/core/database"
	"github.com/Night565/backend_kit/modules/notifications/internal/application/ports"
	"github.com/Night565/backend_kit/modules/notifications/internal/domain"
)

const deliveryColumns = `id, rule_id, rule_name, event_name, template_key, template_version,
	recipient, recipient_name, reply_to, subject, body_text, body_html, status,
	attempts, max_attempts, next_attempt_at, locked_until, last_error, dedupe_key,
	created_at, updated_at, finished_at`

const deliveryReturningColumns = `delivery.id, delivery.rule_id, delivery.rule_name, delivery.event_name,
	delivery.template_key, delivery.template_version, delivery.recipient, delivery.recipient_name,
	delivery.reply_to, delivery.subject, delivery.body_text, delivery.body_html, delivery.status,
	delivery.attempts, delivery.max_attempts, delivery.next_attempt_at, delivery.locked_until,
	delivery.last_error, delivery.dedupe_key, delivery.created_at, delivery.updated_at, delivery.finished_at`

type deliveryRepository struct {
	db database.DBTX
}

func (r *deliveryRepository) Insert(ctx context.Context, delivery domain.Delivery) (bool, error) {
	tag, err := r.db.Exec(ctx, `
		INSERT INTO notifications_deliveries (`+deliveryColumns+`)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12,
		        $13, $14, $15, $16, $17, $18, $19, $20, $21, $22)
		ON CONFLICT DO NOTHING`,
		delivery.ID, delivery.RuleID, delivery.RuleName, delivery.EventName,
		delivery.TemplateKey, delivery.TemplateVersion, delivery.Recipient,
		delivery.RecipientName, delivery.ReplyTo, delivery.Subject,
		delivery.BodyText, delivery.BodyHTML, delivery.Status.String(),
		delivery.Attempts, delivery.MaxAttempts, delivery.NextAttemptAt,
		delivery.LockedUntil, delivery.LastError, nullableString(delivery.DedupeKey),
		delivery.CreatedAt, delivery.UpdatedAt, delivery.FinishedAt,
	)
	if err != nil {
		return false, fmt.Errorf("postgres: insert delivery: %w", err)
	}
	return tag.RowsAffected() > 0, nil
}

func (r *deliveryRepository) Get(ctx context.Context, id uuid.UUID) (domain.Delivery, error) {
	row := r.db.QueryRow(ctx, `
		SELECT `+deliveryColumns+`
		FROM notifications_deliveries
		WHERE id = $1`, id)

	delivery, err := scanDelivery(row)
	if err != nil {
		if database.IsNotFound(err) {
			return domain.Delivery{}, ports.ErrNotFound
		}
		return domain.Delivery{}, fmt.Errorf("postgres: get delivery: %w", err)
	}
	return delivery, nil
}

func (r *deliveryRepository) List(ctx context.Context, filter ports.DeliveryListFilter) ([]domain.Delivery, error) {
	query := strings.Builder{}
	query.WriteString(`SELECT ` + deliveryColumns + ` FROM notifications_deliveries WHERE 1 = 1`)

	args := make([]any, 0, 8)
	if filter.Status != "" {
		args = append(args, filter.Status.String())
		fmt.Fprintf(&query, " AND status = $%d", len(args))
	}
	if filter.EventName != "" {
		args = append(args, filter.EventName)
		fmt.Fprintf(&query, " AND event_name = $%d", len(args))
	}
	if filter.RuleID != nil {
		args = append(args, *filter.RuleID)
		fmt.Fprintf(&query, " AND rule_id = $%d", len(args))
	}
	if filter.From != nil {
		args = append(args, *filter.From)
		fmt.Fprintf(&query, " AND created_at >= $%d", len(args))
	}
	if filter.To != nil {
		args = append(args, *filter.To)
		fmt.Fprintf(&query, " AND created_at < $%d", len(args))
	}
	if !filter.Cursor.CreatedAt.IsZero() {
		args = append(args, filter.Cursor.CreatedAt, filter.Cursor.ID)
		fmt.Fprintf(&query, " AND (created_at, id) < ($%d, $%d)", len(args)-1, len(args))
	}
	query.WriteString(" ORDER BY created_at DESC, id DESC")
	args = append(args, filter.Limit)
	fmt.Fprintf(&query, " LIMIT $%d", len(args))

	rows, err := r.db.Query(ctx, query.String(), args...)
	if err != nil {
		return nil, fmt.Errorf("postgres: list deliveries: %w", err)
	}
	defer rows.Close()

	deliveries := make([]domain.Delivery, 0, filter.Limit)
	for rows.Next() {
		delivery, err := scanDelivery(rows)
		if err != nil {
			return nil, fmt.Errorf("postgres: scan delivery: %w", err)
		}
		deliveries = append(deliveries, delivery)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres: iterate deliveries: %w", err)
	}
	return deliveries, nil
}

func (r *deliveryRepository) Claim(ctx context.Context, now time.Time, limit int, lease time.Duration) ([]domain.Delivery, error) {
	rows, err := r.db.Query(ctx, `
		WITH due AS (
			SELECT id
			FROM notifications_deliveries
			WHERE status = 'pending' AND next_attempt_at <= $1
			ORDER BY next_attempt_at, id
			LIMIT $2
			FOR UPDATE SKIP LOCKED
		)
		UPDATE notifications_deliveries AS delivery
		SET status = 'sending',
		    attempts = delivery.attempts + 1,
		    locked_until = $3,
		    updated_at = $1
		FROM due
		WHERE delivery.id = due.id
		RETURNING `+deliveryReturningColumns,
		now, limit, now.Add(lease),
	)
	if err != nil {
		return nil, fmt.Errorf("postgres: claim deliveries: %w", err)
	}
	defer rows.Close()

	deliveries := make([]domain.Delivery, 0, limit)
	for rows.Next() {
		delivery, err := scanDelivery(rows)
		if err != nil {
			return nil, fmt.Errorf("postgres: scan claimed delivery: %w", err)
		}
		deliveries = append(deliveries, delivery)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres: iterate claimed deliveries: %w", err)
	}
	return deliveries, nil
}

func (r *deliveryRepository) RecoverStale(ctx context.Context, now time.Time) (int, error) {
	tag, err := r.db.Exec(ctx, `
		UPDATE notifications_deliveries
		SET status = CASE WHEN attempts >= max_attempts THEN 'failed' ELSE 'pending' END,
		    next_attempt_at = CASE WHEN attempts >= max_attempts THEN next_attempt_at ELSE $1 END,
		    finished_at = CASE WHEN attempts >= max_attempts THEN $1 ELSE finished_at END,
		    last_error = CASE
		        WHEN attempts >= max_attempts AND last_error = '' THEN 'delivery lease expired'
		        ELSE last_error
		    END,
		    locked_until = NULL,
		    updated_at = $1
		WHERE status = 'sending' AND locked_until IS NOT NULL AND locked_until < $1`,
		now,
	)
	if err != nil {
		return 0, fmt.Errorf("postgres: recover stale deliveries: %w", err)
	}
	return int(tag.RowsAffected()), nil
}

func (r *deliveryRepository) MarkSent(ctx context.Context, id uuid.UUID, now time.Time) error {
	_, err := r.db.Exec(ctx, `
		UPDATE notifications_deliveries
		SET status = 'sent', locked_until = NULL, last_error = '',
		    finished_at = $2, updated_at = $2
		WHERE id = $1 AND status = 'sending'`,
		id, now,
	)
	if err != nil {
		return fmt.Errorf("postgres: mark delivery sent: %w", err)
	}
	return nil
}

func (r *deliveryRepository) MarkFailure(ctx context.Context, id uuid.UUID, now time.Time, nextAttemptAt time.Time, terminal bool, lastError string) error {
	_, err := r.db.Exec(ctx, `
		UPDATE notifications_deliveries
		SET status = CASE WHEN $4::boolean THEN 'failed' ELSE 'pending' END,
		    next_attempt_at = $3::timestamptz,
		    locked_until = NULL,
		    last_error = $5,
		    finished_at = CASE WHEN $4::boolean THEN $2::timestamptz ELSE NULL END,
		    updated_at = $2::timestamptz
		WHERE id = $1 AND status = 'sending'`,
		id, now, nextAttemptAt, terminal, lastError,
	)
	if err != nil {
		return fmt.Errorf("postgres: mark delivery failure: %w", err)
	}
	return nil
}

func (r *deliveryRepository) Release(ctx context.Context, id uuid.UUID, now time.Time) error {
	_, err := r.db.Exec(ctx, `
		UPDATE notifications_deliveries
		SET status = 'pending', locked_until = NULL, next_attempt_at = $2, updated_at = $2
		WHERE id = $1 AND status = 'sending'`,
		id, now,
	)
	if err != nil {
		return fmt.Errorf("postgres: release delivery: %w", err)
	}
	return nil
}

func (r *deliveryRepository) Retry(ctx context.Context, id uuid.UUID, now time.Time, maxAttempts int) (domain.Delivery, error) {
	row := r.db.QueryRow(ctx, `
		UPDATE notifications_deliveries
		SET status = 'pending', attempts = 0, max_attempts = $2, next_attempt_at = $3,
		    locked_until = NULL, finished_at = NULL, updated_at = $3
		WHERE id = $1 AND status = 'failed'
		RETURNING `+deliveryColumns,
		id, maxAttempts, now,
	)
	delivery, err := scanDelivery(row)
	if err != nil {
		if database.IsNotFound(err) {
			return domain.Delivery{}, r.missingOrConflict(ctx, id)
		}
		return domain.Delivery{}, fmt.Errorf("postgres: retry delivery: %w", err)
	}
	return delivery, nil
}

func (r *deliveryRepository) Purge(ctx context.Context, olderThan time.Time, limit int) (int, error) {
	tag, err := r.db.Exec(ctx, `
		DELETE FROM notifications_deliveries
		WHERE id IN (
			SELECT id
			FROM notifications_deliveries
			WHERE status IN ('sent', 'failed') AND finished_at IS NOT NULL AND finished_at < $1
			ORDER BY finished_at, id
			LIMIT $2
		)`,
		olderThan, limit,
	)
	if err != nil {
		return 0, fmt.Errorf("postgres: purge deliveries: %w", err)
	}
	return int(tag.RowsAffected()), nil
}

func (r *deliveryRepository) missingOrConflict(ctx context.Context, id uuid.UUID) error {
	var exists bool
	if err := r.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM notifications_deliveries WHERE id = $1)`, id).Scan(&exists); err != nil {
		return fmt.Errorf("postgres: check delivery existence: %w", err)
	}
	if exists {
		return ports.ErrConflict
	}
	return ports.ErrNotFound
}

func scanDelivery(row pgx.Row) (domain.Delivery, error) {
	var (
		delivery    domain.Delivery
		ruleID      *uuid.UUID
		status      string
		lockedUntil *time.Time
		dedupeKey   *string
		finishedAt  *time.Time
	)
	if err := row.Scan(
		&delivery.ID, &ruleID, &delivery.RuleName, &delivery.EventName,
		&delivery.TemplateKey, &delivery.TemplateVersion, &delivery.Recipient,
		&delivery.RecipientName, &delivery.ReplyTo, &delivery.Subject,
		&delivery.BodyText, &delivery.BodyHTML, &status, &delivery.Attempts,
		&delivery.MaxAttempts, &delivery.NextAttemptAt, &lockedUntil,
		&delivery.LastError, &dedupeKey, &delivery.CreatedAt, &delivery.UpdatedAt,
		&finishedAt,
	); err != nil {
		return domain.Delivery{}, err
	}

	delivery.RuleID = ruleID
	delivery.Status = domain.DeliveryStatus(status)
	delivery.LockedUntil = lockedUntil
	delivery.FinishedAt = finishedAt
	if dedupeKey != nil {
		delivery.DedupeKey = *dedupeKey
	}
	return delivery, nil
}

func nullableString(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

var _ ports.DeliveryRepository = (*deliveryRepository)(nil)
