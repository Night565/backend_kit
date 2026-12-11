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

const submissionColumns = `id, form_id, form_slug, form_title, form_version, schema_snapshot, data,
	status, source_url, user_agent, version, created_at, updated_at, deleted_at`

type submissionRepository struct {
	db database.DBTX
}

func (r *submissionRepository) Insert(ctx context.Context, submission domain.Submission) error {
	schema, err := json.Marshal(submission.Schema)
	if err != nil {
		return fmt.Errorf("postgres: encode submission schema: %w", err)
	}
	data, err := json.Marshal(submission.Data)
	if err != nil {
		return fmt.Errorf("postgres: encode submission data: %w", err)
	}

	_, err = r.db.Exec(ctx, `
		INSERT INTO forms_submissions (`+submissionColumns+`)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)`,
		submission.ID, submission.FormID, submission.FormSlug, submission.FormTitle,
		submission.FormVersion, string(schema), string(data), submission.Status.String(),
		submission.SourceURL, submission.UserAgent, submission.Version,
		submission.CreatedAt, submission.UpdatedAt, submission.DeletedAt,
	)
	if err != nil {
		if database.IsForeignKeyViolation(err) {
			return ports.ErrNotFound
		}
		return fmt.Errorf("postgres: insert submission: %w", err)
	}
	return nil
}

func (r *submissionRepository) Get(ctx context.Context, formID, submissionID uuid.UUID) (domain.Submission, error) {
	row := r.db.QueryRow(ctx, `
		SELECT `+submissionColumns+`
		FROM forms_submissions
		WHERE form_id = $1 AND id = $2 AND deleted_at IS NULL`, formID, submissionID)

	submission, err := scanSubmission(row)
	if err != nil {
		if database.IsNotFound(err) {
			return domain.Submission{}, ports.ErrNotFound
		}
		return domain.Submission{}, fmt.Errorf("postgres: get submission: %w", err)
	}
	return submission, nil
}

func (r *submissionRepository) List(ctx context.Context, filter ports.SubmissionListFilter) ([]domain.Submission, error) {
	query := strings.Builder{}
	query.WriteString(`SELECT ` + submissionColumns + ` FROM forms_submissions WHERE form_id = $1 AND deleted_at IS NULL`)

	args := []any{filter.FormID}
	if filter.Status != "" {
		args = append(args, filter.Status.String())
		fmt.Fprintf(&query, " AND status = $%d", len(args))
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
		return nil, fmt.Errorf("postgres: list submissions: %w", err)
	}
	defer rows.Close()

	submissions := make([]domain.Submission, 0, filter.Limit)
	for rows.Next() {
		submission, err := scanSubmission(rows)
		if err != nil {
			return nil, fmt.Errorf("postgres: scan submission: %w", err)
		}
		submissions = append(submissions, submission)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres: iterate submissions: %w", err)
	}
	return submissions, nil
}

func (r *submissionRepository) UpdateStatus(ctx context.Context, formID, submissionID uuid.UUID, expectedVersion int64, status domain.SubmissionStatus, at time.Time) (domain.Submission, error) {
	row := r.db.QueryRow(ctx, `
		UPDATE forms_submissions
		SET status = $4, version = version + 1, updated_at = $5
		WHERE form_id = $1 AND id = $2 AND version = $3 AND deleted_at IS NULL
		RETURNING `+submissionColumns,
		formID, submissionID, expectedVersion, status.String(), at,
	)
	submission, err := scanSubmission(row)
	if err != nil {
		if database.IsNotFound(err) {
			return domain.Submission{}, r.missingOrConflict(ctx, formID, submissionID)
		}
		return domain.Submission{}, fmt.Errorf("postgres: update submission status: %w", err)
	}
	return submission, nil
}

func (r *submissionRepository) SoftDelete(ctx context.Context, formID, submissionID uuid.UUID, expectedVersion int64, at time.Time) (bool, error) {
	tag, err := r.db.Exec(ctx, `
		UPDATE forms_submissions
		SET deleted_at = $4, updated_at = $4, version = version + 1
		WHERE form_id = $1 AND id = $2 AND version = $3 AND deleted_at IS NULL`,
		formID, submissionID, expectedVersion, at,
	)
	if err != nil {
		return false, fmt.Errorf("postgres: soft delete submission: %w", err)
	}
	if tag.RowsAffected() > 0 {
		return true, nil
	}

	var exists bool
	if err := r.db.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM forms_submissions
			WHERE form_id = $1 AND id = $2 AND deleted_at IS NULL
		)`, formID, submissionID).Scan(&exists); err != nil {
		return false, fmt.Errorf("postgres: check submission existence: %w", err)
	}
	if exists {
		return false, ports.ErrConflict
	}
	return false, nil
}

func (r *submissionRepository) Purge(ctx context.Context, filter ports.PurgeFilter) (int, error) {
	query := strings.Builder{}
	query.WriteString(`DELETE FROM forms_submissions WHERE id IN (
		SELECT id FROM forms_submissions WHERE 1 = 1`)

	args := make([]any, 0, 3)
	if !filter.OlderThan.IsZero() {
		args = append(args, filter.OlderThan)
		fmt.Fprintf(&query, " AND created_at < $%d", len(args))
	}
	if filter.Status != "" {
		args = append(args, filter.Status.String())
		fmt.Fprintf(&query, " AND status = $%d", len(args))
	}
	if filter.DeletedOnly {
		query.WriteString(" AND deleted_at IS NOT NULL")
	}
	query.WriteString(" ORDER BY created_at, id")
	args = append(args, filter.Limit)
	fmt.Fprintf(&query, " LIMIT $%d)", len(args))

	tag, err := r.db.Exec(ctx, query.String(), args...)
	if err != nil {
		return 0, fmt.Errorf("postgres: purge submissions: %w", err)
	}
	return int(tag.RowsAffected()), nil
}

func (r *submissionRepository) missingOrConflict(ctx context.Context, formID, submissionID uuid.UUID) error {
	var exists bool
	if err := r.db.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM forms_submissions
			WHERE form_id = $1 AND id = $2 AND deleted_at IS NULL
		)`, formID, submissionID).Scan(&exists); err != nil {
		return fmt.Errorf("postgres: check submission existence: %w", err)
	}
	if exists {
		return ports.ErrConflict
	}
	return ports.ErrNotFound
}

func scanSubmission(row pgx.Row) (domain.Submission, error) {
	var (
		submission domain.Submission
		status     string
		schemaRaw  []byte
		dataRaw    []byte
		deletedAt  *time.Time
	)
	if err := row.Scan(
		&submission.ID, &submission.FormID, &submission.FormSlug, &submission.FormTitle,
		&submission.FormVersion, &schemaRaw, &dataRaw, &status, &submission.SourceURL,
		&submission.UserAgent, &submission.Version, &submission.CreatedAt,
		&submission.UpdatedAt, &deletedAt,
	); err != nil {
		return domain.Submission{}, err
	}
	submission.Status = domain.SubmissionStatus(status)
	submission.DeletedAt = deletedAt
	if err := json.Unmarshal(schemaRaw, &submission.Schema); err != nil {
		return domain.Submission{}, fmt.Errorf("postgres: decode submission schema: %w", err)
	}
	if err := json.Unmarshal(dataRaw, &submission.Data); err != nil {
		return domain.Submission{}, fmt.Errorf("postgres: decode submission data: %w", err)
	}
	if submission.Data == nil {
		submission.Data = map[string]any{}
	}
	return submission, nil
}

var _ ports.SubmissionRepository = (*submissionRepository)(nil)
