package catalog

import (
	"time"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/modules/catalog/internal/domain"
)

const (
	PermissionCategoryRead   = domain.PermissionCategoryRead
	PermissionCategoryManage = domain.PermissionCategoryManage

	PermissionProductRead   = domain.PermissionProductRead
	PermissionProductManage = domain.PermissionProductManage
)

const (
	EventProductPublished   = "catalog.product.published"
	EventProductUnpublished = "catalog.product.unpublished"
	EventProductUpdated     = "catalog.product.updated"
	EventProductSlugChanged = "catalog.product.slug_changed"

	EventCategorySlugChanged = "catalog.category.slug_changed"
)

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
