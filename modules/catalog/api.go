package catalog

import (
	"time"

	"github.com/google/uuid"
)

const (
	PermissionCategoryRead   = "catalog.category.read"
	PermissionCategoryManage = "catalog.category.manage"

	PermissionProductRead   = "catalog.product.read"
	PermissionProductManage = "catalog.product.manage"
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

type OptionValue struct {
	Value string `json:"value"`
	Title string `json:"title"`
}

type OptionDefinition struct {
	Key    string        `json:"key"`
	Title  string        `json:"title"`
	Values []OptionValue `json:"values"`
}

type AttributeType string

const (
	AttributeString  AttributeType = "string"
	AttributeNumber  AttributeType = "number"
	AttributeBoolean AttributeType = "boolean"
	AttributeEnum    AttributeType = "enum"
)

type AttributeDefinition struct {
	Key       string        `json:"key"`
	Title     string        `json:"title"`
	Type      AttributeType `json:"type"`
	Required  bool          `json:"required,omitempty"`
	Values    []string      `json:"values,omitempty"`
	Min       *float64      `json:"min,omitempty"`
	Max       *float64      `json:"max,omitempty"`
	MaxLength int           `json:"max_length,omitempty"`
	Unit      string        `json:"unit,omitempty"`
}

type Schema struct {
	Options    []OptionDefinition    `json:"options"`
	Attributes []AttributeDefinition `json:"attributes"`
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
