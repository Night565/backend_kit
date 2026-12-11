package localstore

import (
	"context"
	stderrors "errors"
	"io"
	"testing"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/modules/media/internal/application/ports"
)

const testKey = "assets/11/11111111-1111-7111-8111-111111111111/thumb.jpg"

func TestStorePutOpenDelete(t *testing.T) {
	store, err := New(t.TempDir())
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	ctx := context.Background()

	if err := store.Put(ctx, testKey, []byte("payload")); err != nil {
		t.Fatalf("Put() error = %v", err)
	}
	blob, err := store.Open(ctx, testKey)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	data, err := io.ReadAll(blob)
	if err != nil {
		t.Fatalf("ReadAll() error = %v", err)
	}
	if err := blob.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	if string(data) != "payload" {
		t.Fatalf("data = %q", data)
	}

	if err := store.Delete(ctx, testKey); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	if err := store.Delete(ctx, testKey); err != nil {
		t.Fatalf("Delete() must be idempotent, error = %v", err)
	}
	if _, err := store.Open(ctx, testKey); !stderrors.Is(err, ports.ErrBlobNotFound) {
		t.Fatalf("Open() error = %v, want ErrBlobNotFound", err)
	}
}

func TestStoreRejectsInvalidKeys(t *testing.T) {
	store, err := New(t.TempDir())
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	keys := []string{
		"",
		"../escape.jpg",
		"assets/11/not-a-uuid/original.jpg",
		"assets/11/" + uuid.MustParse("11111111-1111-7111-8111-111111111111").String() + "/bad name.jpg",
	}
	for _, key := range keys {
		if err := store.Put(context.Background(), key, []byte("x")); err == nil {
			t.Fatalf("Put(%q) expected an error", key)
		}
	}
}

func TestNewRequiresWritableDirectory(t *testing.T) {
	if _, err := New(""); err == nil {
		t.Fatal("expected an error for an empty root")
	}
}
