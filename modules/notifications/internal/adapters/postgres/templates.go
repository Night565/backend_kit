package postgres

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Night565/backend_kit/core/database"
	"github.com/Night565/backend_kit/modules/notifications/internal/application/ports"
	"github.com/Night565/backend_kit/modules/notifications/internal/domain"
)

const templateColumns = `id, key, name, subject, text_body, html_body, version, created_at, updated_at`

type templateRepository struct {
	db database.DBTX
}

func (r *templateRepository) Insert(ctx context.Context, template domain.Template) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO notifications_templates (`+templateColumns+`)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
		template.ID, template.Key, template.Name, template.Subject,
		template.TextBody, template.HTMLBody, template.Version,
		template.CreatedAt, template.UpdatedAt,
	)
	if err != nil {
		if database.IsUniqueViolation(err) {
			return ports.ErrTemplateKeyTaken
		}
		return fmt.Errorf("postgres: insert template: %w", err)
	}
	return nil
}

func (r *templateRepository) Get(ctx context.Context, id uuid.UUID) (domain.Template, error) {
	row := r.db.QueryRow(ctx, `
		SELECT `+templateColumns+`
		FROM notifications_templates
		WHERE id = $1`, id)

	template, err := scanTemplate(row)
	if err != nil {
		if database.IsNotFound(err) {
			return domain.Template{}, ports.ErrNotFound
		}
		return domain.Template{}, fmt.Errorf("postgres: get template: %w", err)
	}
	return template, nil
}

func (r *templateRepository) GetByKey(ctx context.Context, key string) (domain.Template, error) {
	row := r.db.QueryRow(ctx, `
		SELECT `+templateColumns+`
		FROM notifications_templates
		WHERE key = $1`, key)

	template, err := scanTemplate(row)
	if err != nil {
		if database.IsNotFound(err) {
			return domain.Template{}, ports.ErrNotFound
		}
		return domain.Template{}, fmt.Errorf("postgres: get template by key: %w", err)
	}
	return template, nil
}

func (r *templateRepository) List(ctx context.Context, filter ports.TemplateListFilter) ([]domain.Template, error) {
	query := strings.Builder{}
	query.WriteString(`SELECT ` + templateColumns + ` FROM notifications_templates`)

	args := make([]any, 0, 3)
	if !filter.Cursor.UpdatedAt.IsZero() {
		args = append(args, filter.Cursor.UpdatedAt, filter.Cursor.ID)
		fmt.Fprintf(&query, " WHERE (updated_at, id) < ($%d, $%d)", len(args)-1, len(args))
	}
	query.WriteString(" ORDER BY updated_at DESC, id DESC")
	args = append(args, filter.Limit)
	fmt.Fprintf(&query, " LIMIT $%d", len(args))

	rows, err := r.db.Query(ctx, query.String(), args...)
	if err != nil {
		return nil, fmt.Errorf("postgres: list templates: %w", err)
	}
	defer rows.Close()

	templates := make([]domain.Template, 0, filter.Limit)
	for rows.Next() {
		template, err := scanTemplate(rows)
		if err != nil {
			return nil, fmt.Errorf("postgres: scan template: %w", err)
		}
		templates = append(templates, template)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres: iterate templates: %w", err)
	}
	return templates, nil
}

func (r *templateRepository) Update(ctx context.Context, template domain.Template, expectedVersion int64) (domain.Template, error) {
	row := r.db.QueryRow(ctx, `
		UPDATE notifications_templates
		SET name = $3, subject = $4, text_body = $5, html_body = $6,
		    version = version + 1, updated_at = $7
		WHERE id = $1 AND version = $2
		RETURNING `+templateColumns,
		template.ID, expectedVersion, template.Name, template.Subject,
		template.TextBody, template.HTMLBody, template.UpdatedAt,
	)
	updated, err := scanTemplate(row)
	if err != nil {
		if database.IsNotFound(err) {
			return domain.Template{}, r.missingOrConflict(ctx, template.ID)
		}
		return domain.Template{}, fmt.Errorf("postgres: update template: %w", err)
	}
	return updated, nil
}

func (r *templateRepository) Delete(ctx context.Context, id uuid.UUID, expectedVersion int64) error {
	tag, err := r.db.Exec(ctx, `
		DELETE FROM notifications_templates
		WHERE id = $1 AND version = $2`, id, expectedVersion)
	if err != nil {
		if database.IsForeignKeyViolation(err) {
			return ports.ErrTemplateInUse
		}
		return fmt.Errorf("postgres: delete template: %w", err)
	}
	if tag.RowsAffected() > 0 {
		return nil
	}
	return r.missingOrConflict(ctx, id)
}

func (r *templateRepository) missingOrConflict(ctx context.Context, id uuid.UUID) error {
	var exists bool
	if err := r.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM notifications_templates WHERE id = $1)`, id).Scan(&exists); err != nil {
		return fmt.Errorf("postgres: check template existence: %w", err)
	}
	if exists {
		return ports.ErrConflict
	}
	return ports.ErrNotFound
}

func scanTemplate(row pgx.Row) (domain.Template, error) {
	var template domain.Template
	if err := row.Scan(
		&template.ID, &template.Key, &template.Name, &template.Subject,
		&template.TextBody, &template.HTMLBody, &template.Version,
		&template.CreatedAt, &template.UpdatedAt,
	); err != nil {
		return domain.Template{}, err
	}
	return template, nil
}

var _ ports.TemplateRepository = (*templateRepository)(nil)
