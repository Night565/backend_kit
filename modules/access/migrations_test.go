package access

import (
	"io/fs"
	"strings"
	"testing"
)

func TestMigrationsContainsAccessFiles(t *testing.T) {
	entries, err := fs.ReadDir(Migrations(), ".")
	if err != nil {
		t.Fatalf("ReadDir() error = %v", err)
	}

	var sqlFiles int
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".sql") {
			sqlFiles++
		}
	}
	if sqlFiles != 2 {
		t.Fatalf("sql migrations = %d, want 2", sqlFiles)
	}
}
