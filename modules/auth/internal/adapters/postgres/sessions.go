package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/core/database"
	"github.com/Night565/backend_kit/modules/auth/internal/application/ports"
	"github.com/Night565/backend_kit/modules/auth/internal/domain"
)

const sessionColumns = "id, user_id, token_hash, user_agent, ip, created_at, last_used_at, expires_at"

type sessionRepository struct {
	db database.DBTX
}

func (r *sessionRepository) Create(ctx context.Context, session domain.Session) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO auth_sessions (id, user_id, token_hash, user_agent, ip, created_at, last_used_at, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		session.ID,
		session.UserID,
		session.TokenHash,
		nilIfEmpty(session.UserAgent),
		nilIfEmpty(session.IP),
		session.CreatedAt,
		session.LastUsedAt,
		session.ExpiresAt,
	)
	if err != nil {
		return fmt.Errorf("postgres: create session: %w", err)
	}
	return nil
}

func (r *sessionRepository) ByTokenHash(ctx context.Context, hash []byte) (domain.Session, error) {
	row := r.db.QueryRow(ctx, `SELECT `+sessionColumns+` FROM auth_sessions WHERE token_hash = $1`, hash)
	return scanSession(row)
}

func (r *sessionRepository) Touch(ctx context.Context, id uuid.UUID, at time.Time) error {
	_, err := r.db.Exec(ctx, `UPDATE auth_sessions SET last_used_at = $2 WHERE id = $1`, id, at)
	if err != nil {
		return fmt.Errorf("postgres: touch session: %w", err)
	}
	return nil
}

func (r *sessionRepository) ListByUser(ctx context.Context, userID uuid.UUID) ([]domain.Session, error) {
	rows, err := r.db.Query(ctx, `
		SELECT `+sessionColumns+`
		FROM auth_sessions
		WHERE user_id = $1
		ORDER BY created_at DESC`, userID)
	if err != nil {
		return nil, fmt.Errorf("postgres: list sessions: %w", err)
	}
	defer rows.Close()

	sessions := make([]domain.Session, 0, 4)
	for rows.Next() {
		session, err := scanSession(rows)
		if err != nil {
			return nil, err
		}
		sessions = append(sessions, session)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres: iterate sessions: %w", err)
	}
	return sessions, nil
}

func (r *sessionRepository) Delete(ctx context.Context, id uuid.UUID) error {
	if _, err := r.db.Exec(ctx, `DELETE FROM auth_sessions WHERE id = $1`, id); err != nil {
		return fmt.Errorf("postgres: delete session: %w", err)
	}
	return nil
}

func (r *sessionRepository) DeleteByTokenHash(ctx context.Context, hash []byte) error {
	if _, err := r.db.Exec(ctx, `DELETE FROM auth_sessions WHERE token_hash = $1`, hash); err != nil {
		return fmt.Errorf("postgres: delete session by token hash: %w", err)
	}
	return nil
}

func (r *sessionRepository) DeleteByUser(ctx context.Context, userID uuid.UUID) error {
	if _, err := r.db.Exec(ctx, `DELETE FROM auth_sessions WHERE user_id = $1`, userID); err != nil {
		return fmt.Errorf("postgres: delete user sessions: %w", err)
	}
	return nil
}

func (r *sessionRepository) DeleteOthers(ctx context.Context, userID, keepID uuid.UUID) error {
	if _, err := r.db.Exec(ctx, `DELETE FROM auth_sessions WHERE user_id = $1 AND id <> $2`, userID, keepID); err != nil {
		return fmt.Errorf("postgres: delete other sessions: %w", err)
	}
	return nil
}

func (r *sessionRepository) DeleteOwned(ctx context.Context, id, userID uuid.UUID) (bool, error) {
	tag, err := r.db.Exec(ctx, `DELETE FROM auth_sessions WHERE id = $1 AND user_id = $2`, id, userID)
	if err != nil {
		return false, fmt.Errorf("postgres: delete owned session: %w", err)
	}
	return tag.RowsAffected() > 0, nil
}

func (r *sessionRepository) DeleteExcess(ctx context.Context, userID uuid.UUID, keep int) error {
	if keep <= 0 {
		return nil
	}
	_, err := r.db.Exec(ctx, `
		DELETE FROM auth_sessions
		WHERE id IN (
			SELECT id
			FROM auth_sessions
			WHERE user_id = $1
			ORDER BY created_at DESC, id DESC
			OFFSET $2
		)`, userID, keep)
	if err != nil {
		return fmt.Errorf("postgres: delete excess sessions: %w", err)
	}
	return nil
}

func (r *sessionRepository) PurgeExpired(ctx context.Context, before time.Time, limit int) (int, error) {
	tag, err := r.db.Exec(ctx, `
		DELETE FROM auth_sessions
		WHERE id IN (
			SELECT id
			FROM auth_sessions
			WHERE expires_at < $1
			ORDER BY expires_at, id
			LIMIT $2
		)`, before, limit)
	if err != nil {
		return 0, fmt.Errorf("postgres: purge expired sessions: %w", err)
	}
	return int(tag.RowsAffected()), nil
}

func scanSession(row rowScanner) (domain.Session, error) {
	var (
		session   domain.Session
		userAgent *string
		ip        *string
	)

	err := row.Scan(
		&session.ID,
		&session.UserID,
		&session.TokenHash,
		&userAgent,
		&ip,
		&session.CreatedAt,
		&session.LastUsedAt,
		&session.ExpiresAt,
	)
	if err != nil {
		if database.IsNotFound(err) {
			return domain.Session{}, ports.ErrNotFound
		}
		return domain.Session{}, fmt.Errorf("postgres: scan session: %w", err)
	}

	if userAgent != nil {
		session.UserAgent = *userAgent
	}
	if ip != nil {
		session.IP = *ip
	}
	return session, nil
}

func nilIfEmpty(value string) any {
	if value == "" {
		return nil
	}
	return value
}
