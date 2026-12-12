package postgres

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Night565/backend_kit/core/database"
	"github.com/Night565/backend_kit/modules/seo/internal/application/ports"
	"github.com/Night565/backend_kit/modules/seo/internal/domain"
)

const redirectColumns = `id, from_path, to_path, match_type, status_code, enabled,
	version, created_by, updated_by, created_at, updated_at`

type redirectRepository struct {
	db database.DBTX
}

func (r *redirectRepository) Insert(ctx context.Context, redirect domain.Redirect) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO seo_redirects (`+redirectColumns+`)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`,
		redirect.ID, redirect.FromPath, redirect.ToPath, redirect.MatchType.String(),
		redirect.StatusCode, redirect.Enabled, redirect.Version, redirect.CreatedBy,
		redirect.UpdatedBy, redirect.CreatedAt, redirect.UpdatedAt,
	)
	if err != nil {
		if database.IsUniqueViolation(err) {
			return ports.ErrRedirectTaken
		}
		return fmt.Errorf("postgres: insert seo redirect: %w", err)
	}
	return nil
}

func (r *redirectRepository) Get(ctx context.Context, id uuid.UUID) (domain.Redirect, error) {
	row := r.db.QueryRow(ctx, `
		SELECT `+redirectColumns+`
		FROM seo_redirects
		WHERE id = $1`, id)

	redirect, err := scanRedirect(row)
	if err != nil {
		if database.IsNotFound(err) {
			return domain.Redirect{}, ports.ErrNotFound
		}
		return domain.Redirect{}, fmt.Errorf("postgres: get seo redirect: %w", err)
	}
	return redirect, nil
}

func (r *redirectRepository) List(ctx context.Context, filter ports.RedirectListFilter) ([]domain.Redirect, error) {
	query := strings.Builder{}
	query.WriteString(`SELECT ` + redirectColumns + ` FROM seo_redirects`)

	conditions := make([]string, 0, 4)
	args := make([]any, 0, 8)
	if !filter.Cursor.CreatedAt.IsZero() {
		args = append(args, filter.Cursor.CreatedAt, filter.Cursor.ID)
		conditions = append(conditions, fmt.Sprintf("(created_at, id) < ($%d, $%d)", len(args)-1, len(args)))
	}
	if filter.Enabled != nil {
		args = append(args, *filter.Enabled)
		conditions = append(conditions, fmt.Sprintf("enabled = $%d", len(args)))
	}
	if filter.MatchType != nil {
		args = append(args, filter.MatchType.String())
		conditions = append(conditions, fmt.Sprintf("match_type = $%d", len(args)))
	}
	if filter.Query != "" {
		args = append(args, escapeLike(filter.Query)+"%")
		conditions = append(conditions, fmt.Sprintf("from_path LIKE $%d ESCAPE '\\'", len(args)))
	}
	if len(conditions) > 0 {
		query.WriteString(" WHERE ")
		query.WriteString(strings.Join(conditions, " AND "))
	}
	query.WriteString(" ORDER BY created_at DESC, id DESC")
	args = append(args, filter.Limit)
	fmt.Fprintf(&query, " LIMIT $%d", len(args))

	rows, err := r.db.Query(ctx, query.String(), args...)
	if err != nil {
		return nil, fmt.Errorf("postgres: list seo redirects: %w", err)
	}
	defer rows.Close()

	redirects := make([]domain.Redirect, 0, filter.Limit)
	for rows.Next() {
		redirect, err := scanRedirect(rows)
		if err != nil {
			return nil, fmt.Errorf("postgres: scan seo redirect: %w", err)
		}
		redirects = append(redirects, redirect)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres: iterate seo redirects: %w", err)
	}
	return redirects, nil
}

func (r *redirectRepository) Update(ctx context.Context, redirect domain.Redirect, expectedVersion int64) (domain.Redirect, error) {
	row := r.db.QueryRow(ctx, `
		UPDATE seo_redirects
		SET from_path = $3, to_path = $4, match_type = $5, status_code = $6,
		    enabled = $7, version = version + 1, updated_by = $8, updated_at = $9
		WHERE id = $1 AND version = $2
		RETURNING `+redirectColumns,
		redirect.ID, expectedVersion, redirect.FromPath, redirect.ToPath,
		redirect.MatchType.String(), redirect.StatusCode, redirect.Enabled,
		redirect.UpdatedBy, redirect.UpdatedAt,
	)
	updated, err := scanRedirect(row)
	if err != nil {
		if database.IsNotFound(err) {
			return domain.Redirect{}, r.missingOrConflict(ctx, redirect.ID)
		}
		if database.IsUniqueViolation(err) {
			return domain.Redirect{}, ports.ErrRedirectTaken
		}
		return domain.Redirect{}, fmt.Errorf("postgres: update seo redirect: %w", err)
	}
	return updated, nil
}

func (r *redirectRepository) Delete(ctx context.Context, id uuid.UUID, expectedVersion int64) error {
	tag, err := r.db.Exec(ctx, `
		DELETE FROM seo_redirects
		WHERE id = $1 AND version = $2`, id, expectedVersion)
	if err != nil {
		return fmt.Errorf("postgres: delete seo redirect: %w", err)
	}
	if tag.RowsAffected() > 0 {
		return nil
	}
	return r.missingOrConflict(ctx, id)
}

func (r *redirectRepository) Resolve(ctx context.Context, candidates []string) (domain.Redirect, error) {
	if len(candidates) == 0 {
		return domain.Redirect{}, ports.ErrNotFound
	}

	row := r.db.QueryRow(ctx, `
		SELECT `+redirectColumns+`
		FROM seo_redirects
		WHERE enabled AND from_path = ANY($1)
		ORDER BY length(from_path) DESC,
		         CASE match_type WHEN 'exact' THEN 0 ELSE 1 END,
		         from_path
		LIMIT 1`, candidates)

	redirect, err := scanRedirect(row)
	if err != nil {
		if database.IsNotFound(err) {
			return domain.Redirect{}, ports.ErrNotFound
		}
		return domain.Redirect{}, fmt.Errorf("postgres: resolve seo redirect: %w", err)
	}
	return redirect, nil
}

func (r *redirectRepository) missingOrConflict(ctx context.Context, id uuid.UUID) error {
	var exists bool
	if err := r.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM seo_redirects WHERE id = $1)`, id).Scan(&exists); err != nil {
		return fmt.Errorf("postgres: check seo redirect existence: %w", err)
	}
	if exists {
		return ports.ErrConflict
	}
	return ports.ErrNotFound
}

func scanRedirect(row pgx.Row) (domain.Redirect, error) {
	var (
		redirect  domain.Redirect
		matchType string
	)
	if err := row.Scan(
		&redirect.ID, &redirect.FromPath, &redirect.ToPath, &matchType,
		&redirect.StatusCode, &redirect.Enabled, &redirect.Version,
		&redirect.CreatedBy, &redirect.UpdatedBy, &redirect.CreatedAt, &redirect.UpdatedAt,
	); err != nil {
		return domain.Redirect{}, err
	}
	redirect.MatchType = domain.MatchType(matchType)
	return redirect, nil
}

func escapeLike(value string) string {
	value = strings.ReplaceAll(value, `\`, `\\`)
	value = strings.ReplaceAll(value, `%`, `\%`)
	value = strings.ReplaceAll(value, `_`, `\_`)
	return value
}

var _ ports.RedirectRepository = (*redirectRepository)(nil)
