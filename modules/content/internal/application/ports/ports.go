package ports

import (
	"context"
	stderrors "errors"
	"time"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/modules/content/internal/domain"
)

var (
	ErrNotFound           = stderrors.New("not found")
	ErrConflict           = stderrors.New("conflict")
	ErrSlugTaken          = stderrors.New("slug is already taken")
	ErrPublishedSlugTaken = stderrors.New("published slug is already taken")
)

type EntryCursor struct {
	UpdatedAt time.Time
	ID        uuid.UUID
}

type PublishedCursor struct {
	PublishedAt time.Time
	ID          uuid.UUID
}

type RevisionCursor struct {
	Number int
}

type EntryListFilter struct {
	Type     domain.EntryType
	Status   domain.EffectiveStatus
	Tag      string
	Featured *bool
	Now      time.Time
	Limit    int
	Cursor   EntryCursor
}

type PublishedListFilter struct {
	Type     domain.EntryType
	Tag      string
	Featured *bool
	Now      time.Time
	Limit    int
	Cursor   PublishedCursor
}

type PublishedRef struct {
	EntryID     uuid.UUID
	Type        domain.EntryType
	Slug        string
	PublishedAt time.Time
	NoIndex     bool
}

type PublishedRefFilter struct {
	Now    time.Time
	Limit  int
	Cursor PublishedCursor
}

type RevisionListFilter struct {
	EntryID uuid.UUID
	Limit   int
	Cursor  RevisionCursor
}

type EntryRepository interface {
	Insert(ctx context.Context, entry domain.Entry) error
	Get(ctx context.Context, id uuid.UUID) (domain.Entry, error)
	GetForUpdate(ctx context.Context, id uuid.UUID) (domain.Entry, error)
	List(ctx context.Context, filter EntryListFilter) ([]domain.Entry, error)
	UpdateDraft(ctx context.Context, id uuid.UUID, expectedVersion int64, draft domain.Draft, at time.Time) (domain.Entry, error)
	MarkPublished(ctx context.Context, id uuid.UUID, expectedVersion int64, revisionID uuid.UUID, slug string, publishedAt, at time.Time) (domain.Entry, error)
	ClearPublication(ctx context.Context, id uuid.UUID, expectedVersion int64, status domain.Status, at time.Time) (domain.Entry, error)
	Unarchive(ctx context.Context, id uuid.UUID, expectedVersion int64, at time.Time) (domain.Entry, error)
	GetPublished(ctx context.Context, entryType domain.EntryType, slug string, now time.Time) (domain.PublishedEntry, error)
	ListPublished(ctx context.Context, filter PublishedListFilter) ([]domain.PublishedEntry, error)
	ListPublishedRefs(ctx context.Context, filter PublishedRefFilter) ([]PublishedRef, error)
	PurgeArchived(ctx context.Context, olderThan time.Time, limit int) (int, error)
}

type RevisionRepository interface {
	Insert(ctx context.Context, revision domain.Revision) (domain.Revision, error)
	Get(ctx context.Context, entryID, revisionID uuid.UUID) (domain.Revision, error)
	List(ctx context.Context, filter RevisionListFilter) ([]domain.Revision, error)
	Trim(ctx context.Context, keep, limit int) (int, error)
}

type Store interface {
	Entries() EntryRepository
	Revisions() RevisionRepository
	InTx(ctx context.Context, fn func(context.Context, Store) error) error
}
