package domain

import (
	"time"

	"github.com/google/uuid"
)

type Category struct {
	ID           uuid.UUID
	ParentID     *uuid.UUID
	Slug         string
	Title        string
	Description  string
	CoverAssetID *uuid.UUID
	SEO          SEO
	Position     int
	Status       CategoryStatus
	Version      int64
	CreatedAt    time.Time
	UpdatedAt    time.Time
	ArchivedAt   *time.Time
}

type CategoryDraft struct {
	Slug         string
	Title        string
	Description  string
	ParentID     *uuid.UUID
	CoverAssetID *uuid.UUID
	SEO          SEO
	Position     int
	Status       CategoryStatus
}

func (c Category) Draft() CategoryDraft {
	return CategoryDraft{
		Slug:         c.Slug,
		Title:        c.Title,
		Description:  c.Description,
		ParentID:     c.ParentID,
		CoverAssetID: c.CoverAssetID,
		SEO:          c.SEO,
		Position:     c.Position,
		Status:       c.Status,
	}
}

func (c *Category) ApplyDraft(draft CategoryDraft) {
	c.Slug = draft.Slug
	c.Title = draft.Title
	c.Description = draft.Description
	c.ParentID = draft.ParentID
	c.CoverAssetID = draft.CoverAssetID
	c.SEO = draft.SEO
	c.Position = draft.Position
	c.Status = draft.Status
}

func NormalizeCategoryDraft(draft CategoryDraft) (CategoryDraft, error) {
	slug, err := NormalizeSlug(draft.Slug)
	if err != nil {
		return CategoryDraft{}, err
	}
	draft.Slug = slug

	title, err := normalizeSingleLine(draft.Title, "title", MaxTitleLength)
	if err != nil {
		return CategoryDraft{}, err
	}
	if title == "" {
		return CategoryDraft{}, &FieldError{Field: "title", Code: "required"}
	}
	draft.Title = title

	description, err := normalizeText(draft.Description, "description", MaxCategoryDescriptionLength)
	if err != nil {
		return CategoryDraft{}, err
	}
	draft.Description = description

	seo, err := NormalizeSEO(draft.SEO)
	if err != nil {
		return CategoryDraft{}, err
	}
	draft.SEO = seo

	parentID, err := normalizeOptionalUUID(draft.ParentID, "parent_id")
	if err != nil {
		return CategoryDraft{}, err
	}
	draft.ParentID = parentID

	coverAssetID, err := normalizeOptionalUUID(draft.CoverAssetID, "cover_asset_id")
	if err != nil {
		return CategoryDraft{}, err
	}
	draft.CoverAssetID = coverAssetID

	if draft.Position < 0 {
		return CategoryDraft{}, &FieldError{Field: "position", Code: "invalid"}
	}

	status := draft.Status
	if status == "" {
		status = CategoryStatusActive
	}
	switch status {
	case CategoryStatusActive, CategoryStatusHidden:
	default:
		return CategoryDraft{}, &FieldError{Field: "status", Code: "oneof"}
	}
	draft.Status = status

	return draft, nil
}

func ValidateCategoryMove(categoryID uuid.UUID, parentID *uuid.UUID, newDepth, maxDepth int) error {
	if maxDepth <= 0 {
		maxDepth = DefaultMaxCategoryDepth
	}
	if newDepth <= 0 {
		newDepth = 1
	}
	if parentID != nil {
		if *parentID == uuid.Nil || *parentID == categoryID {
			return &FieldError{Field: "parent_id", Code: "invalid"}
		}
	}
	if newDepth > maxDepth {
		return &FieldError{Field: "parent_id", Code: "max"}
	}
	return nil
}
