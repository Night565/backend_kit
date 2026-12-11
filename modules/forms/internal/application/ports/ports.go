package ports

import (
	"context"
	stderrors "errors"
	"time"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/modules/forms/internal/domain"
)

var (
	ErrNotFound  = stderrors.New("not found")
	ErrConflict  = stderrors.New("conflict")
	ErrSlugTaken = stderrors.New("slug is already taken")
)

type FormCursor struct {
	UpdatedAt time.Time
	ID        uuid.UUID
}

type FormListFilter struct {
	Limit  int
	Cursor FormCursor
}

type SubmissionCursor struct {
	CreatedAt time.Time
	ID        uuid.UUID
}

type SubmissionListFilter struct {
	FormID uuid.UUID
	Status domain.SubmissionStatus
	From   *time.Time
	To     *time.Time
	Limit  int
	Cursor SubmissionCursor
}

type PurgeFilter struct {
	OlderThan   time.Time
	Status      domain.SubmissionStatus
	DeletedOnly bool
	Limit       int
}

type FormRepository interface {
	Insert(ctx context.Context, form domain.Form) error
	Get(ctx context.Context, id uuid.UUID) (domain.Form, error)
	GetBySlug(ctx context.Context, slug string) (domain.Form, error)
	List(ctx context.Context, filter FormListFilter) ([]domain.Form, error)
	Update(ctx context.Context, form domain.Form, expectedVersion int64) (domain.Form, error)
	Archive(ctx context.Context, id uuid.UUID, expectedVersion int64, at time.Time) (domain.Form, error)
}

type SubmissionRepository interface {
	Insert(ctx context.Context, submission domain.Submission) error
	Get(ctx context.Context, formID, submissionID uuid.UUID) (domain.Submission, error)
	List(ctx context.Context, filter SubmissionListFilter) ([]domain.Submission, error)
	UpdateStatus(ctx context.Context, formID, submissionID uuid.UUID, expectedVersion int64, status domain.SubmissionStatus, at time.Time) (domain.Submission, error)
	SoftDelete(ctx context.Context, formID, submissionID uuid.UUID, expectedVersion int64, at time.Time) (bool, error)
	Purge(ctx context.Context, filter PurgeFilter) (int, error)
}

type Store interface {
	Forms() FormRepository
	Submissions() SubmissionRepository
}
