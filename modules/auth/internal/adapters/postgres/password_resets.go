package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Night565/backend_kit/core/database"
	"github.com/Night565/backend_kit/modules/auth/internal/application/ports"
	"github.com/Night565/backend_kit/modules/auth/internal/domain"
)

const passwordResetColumns = `id, user_id, token_hash, created_at, expires_at, used_at`

type passwordResetRepository struct {
	db database.DBTX
}

func (r *passwordResetRepository) Create(ctx context.Context, reset domain.PasswordReset) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO auth_password_resets (`+passwordResetColumns+`)
		VALUES ($1, $2, $3, $4, $5, $6)`,
		reset.ID, reset.UserID, reset.TokenHash, reset.CreatedAt, reset.ExpiresAt, reset.UsedAt,
	)
	if err != nil {
		return fmt.Errorf("postgres: create password reset: %w", err)
	}
	return nil
}

func (r *passwordResetRepository) GetForUpdate(ctx context.Context, hash []byte) (domain.PasswordReset, error) {
	row := r.db.QueryRow(ctx, `
		SELECT `+passwordResetColumns+`
		FROM auth_password_resets
		WHERE token_hash = $1
		FOR UPDATE`, hash)

	reset, err := scanPasswordReset(row)
	if err != nil {
		if database.IsNotFound(err) {
			return domain.PasswordReset{}, ports.ErrNotFound
		}
		return domain.PasswordReset{}, fmt.Errorf("postgres: get password reset: %w", err)
	}
	return reset, nil
}

func (r *passwordResetRepository) MarkUsed(ctx context.Context, id uuid.UUID, at time.Time) (bool, error) {
	tag, err := r.db.Exec(ctx, `
		UPDATE auth_password_resets
		SET used_at = $2
		WHERE id = $1 AND used_at IS NULL`, id, at)
	if err != nil {
		return false, fmt.Errorf("postgres: mark password reset used: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

func (r *passwordResetRepository) InvalidateByUser(ctx context.Context, userID uuid.UUID, at time.Time) error {
	_, err := r.db.Exec(ctx, `
		UPDATE auth_password_resets
		SET used_at = $2
		WHERE user_id = $1 AND used_at IS NULL`, userID, at)
	if err != nil {
		return fmt.Errorf("postgres: invalidate password resets: %w", err)
	}
	return nil
}

func (r *passwordResetRepository) Purge(ctx context.Context, before time.Time, limit int) (int, error) {
	tag, err := r.db.Exec(ctx, `
		DELETE FROM auth_password_resets
		WHERE id IN (
			SELECT id
			FROM auth_password_resets
			WHERE expires_at < $1 OR (used_at IS NOT NULL AND used_at < $1)
			ORDER BY expires_at, id
			LIMIT $2
		)`, before, limit)
	if err != nil {
		return 0, fmt.Errorf("postgres: purge password resets: %w", err)
	}
	return int(tag.RowsAffected()), nil
}

func scanPasswordReset(row pgx.Row) (domain.PasswordReset, error) {
	var (
		reset  domain.PasswordReset
		usedAt *time.Time
	)
	if err := row.Scan(
		&reset.ID, &reset.UserID, &reset.TokenHash, &reset.CreatedAt, &reset.ExpiresAt, &usedAt,
	); err != nil {
		return domain.PasswordReset{}, err
	}
	reset.UsedAt = usedAt
	return reset, nil
}

var _ ports.PasswordResetRepository = (*passwordResetRepository)(nil)
