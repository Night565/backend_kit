package ports

import (
	"context"
	stderrors "errors"
	"io"
	"time"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/modules/media/internal/domain"
)

var (
	ErrNotFound      = stderrors.New("not found")
	ErrConflict      = stderrors.New("conflict")
	ErrBlobNotFound  = stderrors.New("blob not found")
	ErrUnsupported   = stderrors.New("unsupported image")
	ErrInvalidImage  = stderrors.New("invalid image")
	ErrImageTooLarge = stderrors.New("image is too large")
)

type ListFilter struct {
	OwnerID    *uuid.UUID
	Visibility domain.Visibility
	Cursor     uuid.UUID
	Limit      int
}

type MetadataUpdate struct {
	Alt        string
	Title      string
	Visibility domain.Visibility
}

type AssetRepository interface {
	Insert(ctx context.Context, asset domain.Asset, variants []domain.Variant) error
	Get(ctx context.Context, id uuid.UUID) (domain.Asset, error)
	List(ctx context.Context, filter ListFilter) ([]domain.Asset, error)
	UpdateMetadata(ctx context.Context, id uuid.UUID, expectedVersion int64, update MetadataUpdate, at time.Time) (domain.Asset, error)
	SoftDelete(ctx context.Context, id uuid.UUID, at time.Time) (bool, error)
	DeletedBefore(ctx context.Context, cutoff time.Time, limit int) ([]domain.Asset, error)
	HardDelete(ctx context.Context, id uuid.UUID) error
	InsertIntents(ctx context.Context, keys []string, at time.Time) error
	DeleteIntents(ctx context.Context, keys []string) error
	ExpiredIntents(ctx context.Context, before time.Time, limit int) ([]string, error)
}

type Store interface {
	Assets() AssetRepository
	InTx(ctx context.Context, fn func(ctx context.Context, store Store) error) error
}

type BlobStore interface {
	Put(ctx context.Context, key string, data []byte) error
	Open(ctx context.Context, key string) (io.ReadSeekCloser, error)
	Delete(ctx context.Context, key string) error
}

type ImageOutput struct {
	Name   string
	MIME   string
	Data   []byte
	Width  int
	Height int
}

type ProcessedImage struct {
	Original ImageOutput
	Variants []ImageOutput
}

type Processor interface {
	Process(ctx context.Context, data []byte) (ProcessedImage, error)
}
