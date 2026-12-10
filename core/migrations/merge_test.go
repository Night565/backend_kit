package migrations

import (
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"
)

func TestMergeSources(t *testing.T) {
	merged, err := Merge([]Source{
		{
			Name: "app",
			FS: fstest.MapFS{
				"00001_init.sql": &fstest.MapFile{Data: []byte("app")},
				"README.md":      &fstest.MapFile{Data: []byte("ignored")},
			},
		},
		{
			Name: "auth",
			FS: fstest.MapFS{
				"01000_auth.sql": &fstest.MapFile{Data: []byte("auth")},
			},
		},
	})
	if err != nil {
		t.Fatalf("Merge: %v", err)
	}

	entries, err := fs.ReadDir(merged, ".")
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("entries = %d", len(entries))
	}

	data, err := fs.ReadFile(merged, "01000_auth.sql")
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if string(data) != "auth" {
		t.Fatalf("data = %q", data)
	}
}

func TestMergeRejectsDuplicateVersion(t *testing.T) {
	_, err := Merge([]Source{
		{Name: "app", FS: fstest.MapFS{"00001_init.sql": &fstest.MapFile{Data: []byte("a")}}},
		{Name: "auth", FS: fstest.MapFS{"00001_auth.sql": &fstest.MapFile{Data: []byte("b")}}},
	})
	if err == nil {
		t.Fatal("expected an error")
	}
	if !strings.Contains(err.Error(), "duplicate version 1") {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(err.Error(), "app/00001_init.sql") || !strings.Contains(err.Error(), "auth/00001_auth.sql") {
		t.Fatalf("error does not name both sources: %v", err)
	}
}

func TestMergeRejectsInvalidFilename(t *testing.T) {
	_, err := Merge([]Source{
		{Name: "app", FS: fstest.MapFS{"init.sql": &fstest.MapFile{Data: []byte("a")}}},
	})
	if err == nil {
		t.Fatal("expected an error")
	}
	if !strings.Contains(err.Error(), "no numeric version") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestMergeRejectsNilFilesystem(t *testing.T) {
	if _, err := Merge([]Source{{Name: "app"}}); err == nil {
		t.Fatal("expected an error")
	}
}

func TestMergeReturnsEmptyFS(t *testing.T) {
	merged, err := Merge(nil)
	if err != nil {
		t.Fatalf("Merge: %v", err)
	}
	entries, err := fs.ReadDir(merged, ".")
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("entries = %d", len(entries))
	}
}

func TestMigrationVersion(t *testing.T) {
	cases := []struct {
		name    string
		version int64
		ok      bool
	}{
		{"00001_init.sql", 1, true},
		{"01000_auth.sql", 1000, true},
		{"20260101120000_timestamp.sql", 20260101120000, true},
		{"init.sql", 0, false},
		{"00000_zero.sql", 0, false},
		{"_leading.sql", 0, false},
	}
	for _, tc := range cases {
		version, ok := migrationVersion(tc.name)
		if ok != tc.ok || version != tc.version {
			t.Errorf("migrationVersion(%q) = %d, %v", tc.name, version, ok)
		}
	}
}
