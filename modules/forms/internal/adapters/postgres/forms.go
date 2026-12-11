package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Night565/backend_kit/core/database"
	"github.com/Night565/backend_kit/modules/forms/internal/application/ports"
	"github.com/Night565/backend_kit/modules/forms/internal/domain"
)

const formColumns = `id, slug, title, description, status, fields, settings, version, created_at, updated_at`

type formRepository struct {
	db database.DBTX
}

func (r *formRepository) Insert(ctx context.Context, form domain.Form) error {
	fields, err := json.Marshal(form.Fields)
	if err != nil {
		return fmt.Errorf("postgres: encode form fields: %w", err)
	}
	settings, err := json.Marshal(form.Settings)
	if err != nil {
		return fmt.Errorf("postgres: encode form settings: %w", err)
	}

	_, err = r.db.Exec(ctx, `
		INSERT INTO forms_forms (`+formColumns+`)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
		form.ID, form.Slug, form.Title, form.Description, form.Status.String(),
		string(fields), string(settings), form.Version, form.CreatedAt, form.UpdatedAt,
	)
	if err != nil {
		if database.IsUniqueViolation(err) {
			return ports.ErrSlugTaken
		}
		return fmt.Errorf("postgres: insert form: %w", err)
	}
	return nil
}

func (r *formRepository) Get(ctx context.Context, id uuid.UUID) (domain.Form, error) {
	row := r.db.QueryRow(ctx, `
		SELECT `+formColumns+`
		FROM forms_forms
		WHERE id = $1`, id)

	form, err := scanForm(row)
	if err != nil {
		if database.IsNotFound(err) {
			return domain.Form{}, ports.ErrNotFound
		}
		return domain.Form{}, fmt.Errorf("postgres: get form: %w", err)
	}
	return form, nil
}

func (r *formRepository) GetBySlug(ctx context.Context, slug string) (domain.Form, error) {
	row := r.db.QueryRow(ctx, `
		SELECT `+formColumns+`
		FROM forms_forms
		WHERE slug = $1`, slug)

	form, err := scanForm(row)
	if err != nil {
		if database.IsNotFound(err) {
			return domain.Form{}, ports.ErrNotFound
		}
		return domain.Form{}, fmt.Errorf("postgres: get form by slug: %w", err)
	}
	return form, nil
}

func (r *formRepository) List(ctx context.Context, filter ports.FormListFilter) ([]domain.Form, error) {
	query := strings.Builder{}
	query.WriteString(`SELECT ` + formColumns + ` FROM forms_forms`)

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
		return nil, fmt.Errorf("postgres: list forms: %w", err)
	}
	defer rows.Close()

	forms := make([]domain.Form, 0, filter.Limit)
	for rows.Next() {
		form, err := scanForm(rows)
		if err != nil {
			return nil, fmt.Errorf("postgres: scan form: %w", err)
		}
		forms = append(forms, form)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres: iterate forms: %w", err)
	}
	return forms, nil
}

func (r *formRepository) Update(ctx context.Context, form domain.Form, expectedVersion int64) (domain.Form, error) {
	fields, err := json.Marshal(form.Fields)
	if err != nil {
		return domain.Form{}, fmt.Errorf("postgres: encode form fields: %w", err)
	}
	settings, err := json.Marshal(form.Settings)
	if err != nil {
		return domain.Form{}, fmt.Errorf("postgres: encode form settings: %w", err)
	}

	row := r.db.QueryRow(ctx, `
		UPDATE forms_forms
		SET slug = $2, title = $3, description = $4, status = $5,
		    fields = $6, settings = $7, version = version + 1, updated_at = $8
		WHERE id = $1 AND version = $9
		RETURNING `+formColumns,
		form.ID, form.Slug, form.Title, form.Description, form.Status.String(),
		string(fields), string(settings), form.UpdatedAt, expectedVersion,
	)
	updated, err := scanForm(row)
	if err != nil {
		if database.IsUniqueViolation(err) {
			return domain.Form{}, ports.ErrSlugTaken
		}
		if database.IsNotFound(err) {
			return domain.Form{}, r.missingOrConflict(ctx, form.ID)
		}
		return domain.Form{}, fmt.Errorf("postgres: update form: %w", err)
	}
	return updated, nil
}

func (r *formRepository) Archive(ctx context.Context, id uuid.UUID, expectedVersion int64, at time.Time) (domain.Form, error) {
	row := r.db.QueryRow(ctx, `
		UPDATE forms_forms
		SET status = 'archived', version = version + 1, updated_at = $3
		WHERE id = $1 AND version = $2
		RETURNING `+formColumns,
		id, expectedVersion, at,
	)
	form, err := scanForm(row)
	if err != nil {
		if database.IsNotFound(err) {
			return domain.Form{}, r.missingOrConflict(ctx, id)
		}
		return domain.Form{}, fmt.Errorf("postgres: archive form: %w", err)
	}
	return form, nil
}

func (r *formRepository) missingOrConflict(ctx context.Context, id uuid.UUID) error {
	var exists bool
	if err := r.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM forms_forms WHERE id = $1)`, id).Scan(&exists); err != nil {
		return fmt.Errorf("postgres: check form existence: %w", err)
	}
	if exists {
		return ports.ErrConflict
	}
	return ports.ErrNotFound
}

func scanForm(row pgx.Row) (domain.Form, error) {
	var (
		form        domain.Form
		status      string
		fieldsRaw   []byte
		settingsRaw []byte
	)
	if err := row.Scan(
		&form.ID, &form.Slug, &form.Title, &form.Description, &status,
		&fieldsRaw, &settingsRaw, &form.Version, &form.CreatedAt, &form.UpdatedAt,
	); err != nil {
		return domain.Form{}, err
	}
	form.Status = domain.Status(status)
	if err := json.Unmarshal(fieldsRaw, &form.Fields); err != nil {
		return domain.Form{}, fmt.Errorf("postgres: decode form fields: %w", err)
	}
	if err := json.Unmarshal(settingsRaw, &form.Settings); err != nil {
		return domain.Form{}, fmt.Errorf("postgres: decode form settings: %w", err)
	}
	return form, nil
}

var _ ports.FormRepository = (*formRepository)(nil)
