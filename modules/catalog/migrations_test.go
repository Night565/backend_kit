package catalog

import (
	"io/fs"
	"strings"
	"testing"
)

func TestMigrationsContainsCatalogFiles(t *testing.T) {
	entries, err := fs.ReadDir(Migrations(), ".")
	if err != nil {
		t.Fatalf("ReadDir() error = %v", err)
	}
	files := make([]string, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".sql") {
			files = append(files, entry.Name())
		}
	}
	if len(files) != 5 {
		t.Fatalf("sql migrations = %d, want 5 (%v)", len(files), files)
	}
	for _, want := range []string{
		"08001_catalog_categories.sql",
		"08002_catalog_products.sql",
		"08003_catalog_product_categories.sql",
		"08004_catalog_product_variants.sql",
		"08005_catalog_product_images.sql",
	} {
		found := false
		for _, file := range files {
			if file == want {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("migration %q not found", want)
		}
	}
}

func TestPermissionConstants(t *testing.T) {
	want := map[string]string{
		PermissionCategoryRead:   "catalog.category.read",
		PermissionCategoryManage: "catalog.category.manage",
		PermissionProductRead:    "catalog.product.read",
		PermissionProductManage:  "catalog.product.manage",
	}
	for got, expected := range want {
		if got != expected {
			t.Fatalf("permission = %q, want %q", got, expected)
		}
	}
}
