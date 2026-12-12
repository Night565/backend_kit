package ports

import (
	"context"
	stderrors "errors"
	"time"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/modules/catalog/internal/domain"
)

var (
	ErrNotFound         = stderrors.New("not found")
	ErrConflict         = stderrors.New("conflict")
	ErrSlugTaken        = stderrors.New("slug is already taken")
	ErrSKUTaken         = stderrors.New("sku is already taken")
	ErrVariantsMissing  = stderrors.New("variants are missing")
	ErrVariantNotFound  = stderrors.New("variant not found")
	ErrCategoryNotFound = stderrors.New("category not found")
)

type ProductCursor struct {
	Sort  domain.ProductSort
	Time  time.Time
	Price int64
	Title string
	ID    uuid.UUID
}

type ProductListFilter struct {
	Public       bool
	Status       domain.EffectiveStatus
	CategorySlug string
	Query        string
	MinPrice     *int64
	MaxPrice     *int64
	Available    *bool
	Featured     *bool
	Sort         domain.ProductSort
	Now          time.Time
	Limit        int
	Cursor       ProductCursor
}

type ProductListItem struct {
	ID               uuid.UUID
	Slug             string
	Title            string
	ShortDescription string
	Status           domain.Status
	Currency         string
	Featured         bool
	PriceFromAmount  *int64
	PriceToAmount    *int64
	Available        bool
	CoverAssetID     *uuid.UUID
	PublishedAt      *time.Time
	UpdatedAt        time.Time
	Version          int64
}

type CategoryListFilter struct {
	Status *domain.CategoryStatus
}

type CategoryNode struct {
	Category domain.Category
	Children []CategoryNode
}

type PublicCategory struct {
	Category    domain.Category
	Breadcrumbs []domain.Category
	Children    []CategoryNode
}

type SitemapRef struct {
	Kind      string
	ID        uuid.UUID
	Slug      string
	UpdatedAt time.Time
	NoIndex   bool
}

type VariantSnapshot struct {
	ID              uuid.UUID
	ProductID       uuid.UUID
	ProductSlug     string
	ProductTitle    string
	Title           string
	SKU             string
	PriceAmount     int64
	CompareAtAmount *int64
	Currency        string
	Available       bool
	CoverAssetID    *uuid.UUID
}

type SitemapCursor struct {
	Kind string
	Slug string
}

type SitemapRefFilter struct {
	Now    time.Time
	Limit  int
	Cursor SitemapCursor
}

type ProductRepository interface {
	Insert(ctx context.Context, product domain.Product) (domain.Product, error)
	Get(ctx context.Context, id uuid.UUID) (domain.Product, error)
	GetForUpdate(ctx context.Context, id uuid.UUID) (domain.Product, error)
	GetPublished(ctx context.Context, slug string, now time.Time) (domain.Product, error)
	List(ctx context.Context, filter ProductListFilter) ([]ProductListItem, error)
	VariantsByIDs(ctx context.Context, ids []uuid.UUID, now time.Time) ([]VariantSnapshot, error)
	Update(ctx context.Context, product domain.Product, expectedVersion int64) (domain.Product, error)
	MarkPublished(ctx context.Context, id uuid.UUID, expectedVersion int64, publishedAt, at time.Time) (domain.Product, error)
	ClearPublication(ctx context.Context, id uuid.UUID, expectedVersion int64, status domain.Status, at time.Time) (domain.Product, error)
	Unarchive(ctx context.Context, id uuid.UUID, expectedVersion int64, at time.Time) (domain.Product, error)
	PurgeArchived(ctx context.Context, olderThan time.Time, limit int) (int, error)
}

type CategoryRepository interface {
	Insert(ctx context.Context, category domain.Category) (domain.Category, error)
	Get(ctx context.Context, id uuid.UUID) (domain.Category, error)
	GetForUpdate(ctx context.Context, id uuid.UUID) (domain.Category, error)
	List(ctx context.Context, filter CategoryListFilter) ([]domain.Category, error)
	Update(ctx context.Context, category domain.Category, expectedVersion int64) (domain.Category, error)
	Archive(ctx context.Context, id uuid.UUID, expectedVersion int64, at time.Time) (domain.Category, error)
	Unarchive(ctx context.Context, id uuid.UUID, expectedVersion int64, at time.Time) (domain.Category, error)
	PublicTree(ctx context.Context) ([]CategoryNode, error)
	GetPublic(ctx context.Context, slug string) (PublicCategory, error)
	Ancestors(ctx context.Context, id uuid.UUID) ([]domain.Category, error)
	Depth(ctx context.Context, parentID *uuid.UUID) (int, error)
	IsDescendant(ctx context.Context, ancestorID, candidateID uuid.UUID) (bool, error)
	ExistsAll(ctx context.Context, ids []uuid.UUID) (bool, error)
	PurgeArchived(ctx context.Context, olderThan time.Time, limit int) (int, error)
}

type Store interface {
	Categories() CategoryRepository
	Products() ProductRepository
	SitemapRefs(ctx context.Context, filter SitemapRefFilter) ([]SitemapRef, error)
	LockCategories(ctx context.Context) error
	InTx(ctx context.Context, fn func(context.Context, Store) error) error
}
