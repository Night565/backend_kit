package domain

import (
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestNormalizeCategoryDraft(t *testing.T) {
	parentID := uuid.New()
	coverID := uuid.New()
	draft := CategoryDraft{
		Slug:         " Clothing ",
		Title:        " Одежда ",
		Description:  " Верхняя одежда ",
		ParentID:     &parentID,
		CoverAssetID: &coverID,
		SEO:          SEO{Title: "Одежда", CanonicalURL: "https://example.com/catalog/c/clothing"},
		Position:     2,
	}

	got, err := NormalizeCategoryDraft(draft)
	if err != nil {
		t.Fatalf("NormalizeCategoryDraft() error = %v", err)
	}
	if got.Slug != "clothing" || got.Title != "Одежда" || got.Description != "Верхняя одежда" {
		t.Fatalf("category = %+v", got)
	}
	if got.Status != CategoryStatusActive {
		t.Fatalf("status = %q, want active", got.Status)
	}
	if got.ParentID == nil || *got.ParentID != parentID {
		t.Fatalf("parent id = %v", got.ParentID)
	}
}

func TestNormalizeCategoryDraftRejectsInvalid(t *testing.T) {
	valid := CategoryDraft{
		Slug:  "clothing",
		Title: "Одежда",
	}

	tests := []struct {
		name   string
		mutate func(*CategoryDraft)
	}{
		{
			name: "invalid slug",
			mutate: func(draft *CategoryDraft) {
				draft.Slug = "Clothing!"
			},
		},
		{
			name: "empty title",
			mutate: func(draft *CategoryDraft) {
				draft.Title = " "
			},
		},
		{
			name: "description too long",
			mutate: func(draft *CategoryDraft) {
				draft.Description = strings.Repeat("x", MaxCategoryDescriptionLength+1)
			},
		},
		{
			name: "archived status",
			mutate: func(draft *CategoryDraft) {
				draft.Status = CategoryStatusArchived
			},
		},
		{
			name: "negative position",
			mutate: func(draft *CategoryDraft) {
				draft.Position = -1
			},
		},
		{
			name: "nil parent id",
			mutate: func(draft *CategoryDraft) {
				value := uuid.Nil
				draft.ParentID = &value
			},
		},
		{
			name: "nil cover id",
			mutate: func(draft *CategoryDraft) {
				value := uuid.Nil
				draft.CoverAssetID = &value
			},
		},
		{
			name: "invalid canonical url",
			mutate: func(draft *CategoryDraft) {
				draft.SEO.CanonicalURL = "/relative"
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			draft := valid
			test.mutate(&draft)
			if _, err := NormalizeCategoryDraft(draft); err == nil {
				t.Fatal("expected a validation error")
			}
		})
	}
}

func TestValidateCategoryMove(t *testing.T) {
	categoryID := uuid.New()
	parentID := uuid.New()

	if err := ValidateCategoryMove(categoryID, nil, 1, DefaultMaxCategoryDepth); err != nil {
		t.Fatalf("root move error = %v", err)
	}
	if err := ValidateCategoryMove(categoryID, &parentID, 2, DefaultMaxCategoryDepth); err != nil {
		t.Fatalf("child move error = %v", err)
	}
	if err := ValidateCategoryMove(categoryID, &categoryID, 2, DefaultMaxCategoryDepth); err == nil {
		t.Fatal("expected self-parent error")
	}
	if err := ValidateCategoryMove(categoryID, &parentID, DefaultMaxCategoryDepth+1, DefaultMaxCategoryDepth); err == nil {
		t.Fatal("expected depth error")
	}
	nilID := uuid.Nil
	if err := ValidateCategoryMove(categoryID, &nilID, 2, DefaultMaxCategoryDepth); err == nil {
		t.Fatal("expected nil-parent error")
	}
}

func TestCategoryDraftRoundTrip(t *testing.T) {
	category := Category{
		ID:          uuid.New(),
		Slug:        "clothing",
		Title:       "Одежда",
		Description: "Верхняя одежда",
		Position:    1,
		Status:      CategoryStatusHidden,
	}
	draft := category.Draft()
	if draft.Slug != category.Slug || draft.Status != category.Status {
		t.Fatalf("draft = %+v", draft)
	}
	draft.Title = "Одежда и аксессуары"
	category.ApplyDraft(draft)
	if category.Title != draft.Title {
		t.Fatalf("apply draft did not update category")
	}
}

func TestCategoryVisible(t *testing.T) {
	if !(Category{Status: CategoryStatusActive}).Visible() {
		t.Fatal("active category must be visible")
	}
	if (Category{Status: CategoryStatusHidden}).Visible() {
		t.Fatal("hidden category must not be visible")
	}
	if (Category{Status: CategoryStatusArchived}).Visible() {
		t.Fatal("archived category must not be visible")
	}
}
