package postgres

import (
	"context"
	stderrors "errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Night565/backend_kit/core/database"
	"github.com/Night565/backend_kit/modules/auth/internal/application/ports"
	"github.com/Night565/backend_kit/modules/auth/internal/domain"
	"github.com/Night565/backend_kit/modules/auth/internal/domain/values"
)

const userColumns = "id, email, password_hash, role, status, created_at, updated_at"

type userRepository struct {
	db database.DBTX
}

func (r *userRepository) Create(ctx context.Context, user domain.User) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO auth_users (id, email, password_hash, role, status, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		user.ID,
		user.Email.String(),
		user.PasswordHash,
		user.Role.String(),
		string(user.Status),
		user.CreatedAt,
		user.UpdatedAt,
	)
	if err != nil {
		if isEmailConflict(err) {
			return ports.ErrConflict
		}
		return fmt.Errorf("postgres: create user: %w", err)
	}
	return nil
}

func (r *userRepository) UpdatePassword(ctx context.Context, id uuid.UUID, oldHash, newHash string, updatedAt time.Time) (bool, error) {
	tag, err := r.db.Exec(ctx, `
		UPDATE auth_users
		SET password_hash = $3, updated_at = $4
		WHERE id = $1 AND password_hash = $2`,
		id, oldHash, newHash, updatedAt,
	)
	if err != nil {
		return false, fmt.Errorf("postgres: update user password: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

func (r *userRepository) ByID(ctx context.Context, id uuid.UUID) (domain.User, error) {
	row := r.db.QueryRow(ctx, `SELECT `+userColumns+` FROM auth_users WHERE id = $1`, id)
	return scanUser(row)
}

func (r *userRepository) ByEmail(ctx context.Context, email values.Email) (domain.User, error) {
	row := r.db.QueryRow(ctx, `SELECT `+userColumns+` FROM auth_users WHERE lower(email) = lower($1)`, email.String())
	return scanUser(row)
}

func scanUser(row rowScanner) (domain.User, error) {
	var (
		user      domain.User
		rawEmail  string
		rawRole   string
		rawStatus string
	)

	err := row.Scan(
		&user.ID,
		&rawEmail,
		&user.PasswordHash,
		&rawRole,
		&rawStatus,
		&user.CreatedAt,
		&user.UpdatedAt,
	)
	if err != nil {
		if database.IsNotFound(err) {
			return domain.User{}, ports.ErrNotFound
		}
		return domain.User{}, fmt.Errorf("postgres: scan user: %w", err)
	}

	email, err := values.NewEmail(rawEmail)
	if err != nil {
		return domain.User{}, fmt.Errorf("postgres: invalid stored email: %w", err)
	}
	role, err := domain.ParseRole(rawRole)
	if err != nil {
		return domain.User{}, fmt.Errorf("postgres: invalid stored role: %w", err)
	}
	status := domain.UserStatus(rawStatus)
	if !status.Valid() {
		return domain.User{}, fmt.Errorf("postgres: invalid stored status %q", rawStatus)
	}

	user.Email = email
	user.Role = role
	user.Status = status
	return user, nil
}

func isEmailConflict(err error) bool {
	var pgErr *pgconn.PgError
	return stderrors.As(err, &pgErr) &&
		pgErr.Code == "23505" &&
		pgErr.ConstraintName == "auth_users_email_lower_key"
}
