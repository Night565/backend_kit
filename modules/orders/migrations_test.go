package orders

import (
	"io/fs"
	"strconv"
	"strings"
	"testing"
)

func TestMigrationsContainsOrdersFiles(t *testing.T) {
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
	if len(files) != 3 {
		t.Fatalf("sql migrations = %d, want 3 (%v)", len(files), files)
	}
	for _, want := range []string{
		"10001_orders_orders.sql",
		"10002_orders_items.sql",
		"10003_orders_history.sql",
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

func TestMigrationVersionsAreInOrdersRange(t *testing.T) {
	entries, err := fs.ReadDir(Migrations(), ".")
	if err != nil {
		t.Fatalf("ReadDir() error = %v", err)
	}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".sql") {
			continue
		}
		prefix, _, ok := strings.Cut(name, "_")
		if !ok {
			t.Fatalf("migration %q has no version prefix", name)
		}
		version, err := strconv.Atoi(prefix)
		if err != nil {
			t.Fatalf("migration %q version: %v", name, err)
		}
		if version < 10000 || version > 10999 {
			t.Fatalf("migration %q version %d is outside 10000-10999", name, version)
		}
	}
}
