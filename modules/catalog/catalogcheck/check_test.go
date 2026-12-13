package catalogcheck_test

import (
	"testing"

	"github.com/Night565/backend_kit/modules/catalog/catalogcheck"
)

func TestValidateProduct(t *testing.T) {
	in := catalogcheck.ProductInput{
		Slug:  "  T-Shirt  ",
		Title: "T-Shirt",
		Variants: []catalogcheck.VariantDraft{{
			SKU:         "SKU-1",
			PriceAmount: 1000,
			Available:   true,
		}},
	}
	normalized, err := catalogcheck.NormalizeProduct(in, catalogcheck.Options{})
	if err != nil {
		t.Fatalf("NormalizeProduct: %v", err)
	}
	if normalized.Slug != "t-shirt" {
		t.Fatalf("slug = %q", normalized.Slug)
	}

	in.Slug = "bad slug"
	if err := catalogcheck.ValidateProduct(in, catalogcheck.Options{}); err == nil {
		t.Fatal("expected a validation error for an invalid slug")
	}
}

func TestValidateCategory(t *testing.T) {
	normalized, err := catalogcheck.NormalizeCategory(catalogcheck.CategoryInput{
		Slug:  " Clothing ",
		Title: "Clothing",
	})
	if err != nil {
		t.Fatalf("NormalizeCategory: %v", err)
	}
	if normalized.Slug != "clothing" || normalized.Status != "active" {
		t.Fatalf("normalized = %+v", normalized)
	}

	if err := catalogcheck.ValidateCategory(catalogcheck.CategoryInput{Slug: "bad slug", Title: "Bad"}); err == nil {
		t.Fatal("expected a validation error for an invalid slug")
	}
}
