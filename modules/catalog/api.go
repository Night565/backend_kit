package catalog

import (
	"time"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/modules/catalog/catalogcheck"
	"github.com/Night565/backend_kit/modules/catalog/internal/application/ports"
	"github.com/Night565/backend_kit/modules/catalog/internal/domain"
)

const (
	PermissionCategoryRead   = domain.PermissionCategoryRead
	PermissionCategoryManage = domain.PermissionCategoryManage

	PermissionProductRead   = domain.PermissionProductRead
	PermissionProductManage = domain.PermissionProductManage
)

const (
	EventProductPublished   = ports.EventProductPublished
	EventProductScheduled   = ports.EventProductScheduled
	EventProductUnpublished = ports.EventProductUnpublished
	EventProductUpdated     = ports.EventProductUpdated
	EventProductSlugChanged = ports.EventProductSlugChanged

	EventCategorySlugChanged = ports.EventCategorySlugChanged
)

type ProductPublishedEvent = ports.ProductPublishedEvent
type ProductScheduledEvent = ports.ProductScheduledEvent
type ProductUnpublishedEvent = ports.ProductUnpublishedEvent
type ProductUpdatedEvent = ports.ProductUpdatedEvent
type ProductSlugChangedEvent = ports.ProductSlugChangedEvent
type CategorySlugChangedEvent = ports.CategorySlugChangedEvent

const (
	SitemapKindProduct  = "product"
	SitemapKindCategory = "category"
)

type OptionValue = domain.OptionValue
type OptionDefinition = domain.OptionDefinition
type AttributeType = domain.AttributeType

const (
	AttributeString  = domain.AttributeString
	AttributeNumber  = domain.AttributeNumber
	AttributeBoolean = domain.AttributeBoolean
	AttributeEnum    = domain.AttributeEnum
)

type AttributeDefinition = domain.AttributeDefinition
type Schema = domain.Schema

type SEO = domain.SEO
type Image = domain.Image
type ProductOption = domain.ProductOption
type VariantDraft = domain.VariantDraft
type CategoryStatus = domain.CategoryStatus

type CreateProductInput struct {
	ActorID uuid.UUID
	catalogcheck.ProductInput
}

type CreateCategoryInput struct {
	ActorID uuid.UUID
	catalogcheck.CategoryInput
}

type Product struct {
	ID              uuid.UUID
	Slug            string
	Title           string
	Status          string
	Currency        string
	Version         int64
	PriceFromAmount *int64
	PriceToAmount   *int64
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

type Category struct {
	ID        uuid.UUID
	Slug      string
	Title     string
	Status    string
	Version   int64
	CreatedAt time.Time
	UpdatedAt time.Time
}

type SitemapRef struct {
	Kind      string
	ID        uuid.UUID
	Slug      string
	UpdatedAt time.Time
	NoIndex   bool
}

type SitemapRefsPage struct {
	Refs       []SitemapRef
	NextCursor string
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

type SchemaIssue struct {
	ProductID uuid.UUID
	Slug      string
	VariantID *uuid.UUID
	Field     string
	Code      string
}

type SchemaCheckResult struct {
	Checked int
	Issues  []SchemaIssue
}
