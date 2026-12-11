package application

import (
	"context"
	stderrors "errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/core/clock"
	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/modules/media/internal/application/ports"
	"github.com/Night565/backend_kit/modules/media/internal/domain"
)

func TestUploadStoresAssetVariantsAndAudit(t *testing.T) {
	store := newFakeStore()
	blobs := newFakeBlobs()
	auditor := &fakeAuditor{}
	processor := &fakeProcessor{result: ports.ProcessedImage{
		Original: ports.ImageOutput{Name: "original", MIME: "image/jpeg", Data: []byte("original"), Width: 100, Height: 50},
		Variants: []ports.ImageOutput{
			{Name: "original", MIME: "image/jpeg", Data: []byte("original"), Width: 100, Height: 50},
			{Name: "thumb", MIME: "image/jpeg", Data: []byte("thumb"), Width: 40, Height: 20},
		},
	}}
	service := newTestService(t, store, blobs, processor, auditor)
	actor := uuid.MustParse("11111111-1111-7111-8111-111111111111")

	asset, err := service.Upload(context.Background(), UploadInput{
		ActorID:      actor,
		OriginalName: " Photo.JPG ",
		Visibility:   "public",
		Alt:          "  hello  ",
		Title:        " title ",
		Data:         []byte("source"),
	})
	if err != nil {
		t.Fatalf("Upload() error = %v", err)
	}
	if asset.OwnerID != actor || !asset.Public() || asset.OriginalName != "Photo.JPG" {
		t.Fatalf("asset = %+v", asset)
	}
	if asset.Alt != "hello" || asset.Title != "title" {
		t.Fatalf("metadata = %q %q", asset.Alt, asset.Title)
	}
	if asset.SizeBytes != int64(len("original")) || asset.Width != 100 || asset.Height != 50 {
		t.Fatalf("asset dimensions = %+v", asset)
	}
	if len(asset.Variants) != 2 {
		t.Fatalf("variants = %d, want 2", len(asset.Variants))
	}
	if len(blobs.data) != 2 {
		t.Fatalf("blobs = %d, want 2", len(blobs.data))
	}
	if len(store.repo.intents) != 0 {
		t.Fatalf("intents = %v, want empty", store.repo.intents)
	}
	if len(store.repo.inserted) != 1 {
		t.Fatalf("inserted = %d, want 1", len(store.repo.inserted))
	}
	if len(auditor.events) != 1 || auditor.events[0].Action != ports.ActionAssetUploaded {
		t.Fatalf("audit events = %+v", auditor.events)
	}
}

func TestUploadRejectsInvalidInput(t *testing.T) {
	processor := &fakeProcessor{result: ports.ProcessedImage{
		Original: ports.ImageOutput{Name: "original", MIME: "image/jpeg", Data: []byte("x"), Width: 1, Height: 1},
	}}
	service := newTestService(t, newFakeStore(), newFakeBlobs(), processor, &fakeAuditor{})
	actor := uuid.New()

	tests := []struct {
		name string
		in   UploadInput
		code apperrors.Code
	}{
		{name: "no actor", in: UploadInput{Data: []byte("x")}, code: apperrors.CodeUnauthorized},
		{name: "empty file", in: UploadInput{ActorID: actor}, code: apperrors.CodeValidation},
		{name: "oversized", in: UploadInput{ActorID: actor, Data: []byte(strings.Repeat("a", 1025))}, code: apperrors.CodePayloadTooLarge},
		{name: "bad visibility", in: UploadInput{ActorID: actor, Data: []byte("x"), Visibility: "hidden"}, code: apperrors.CodeValidation},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := service.Upload(context.Background(), test.in)
			requireCode(t, err, test.code)
		})
	}
}

func TestUploadMapsProcessorErrorsAndCleansUp(t *testing.T) {
	store := newFakeStore()
	blobs := newFakeBlobs()
	processor := &fakeProcessor{err: ports.ErrUnsupported}
	service := newTestService(t, store, blobs, processor, &fakeAuditor{})

	_, err := service.Upload(context.Background(), UploadInput{ActorID: uuid.New(), Data: []byte("x")})
	requireCode(t, err, apperrors.CodeUnsupportedMediaType)
	if len(store.repo.intents) != 0 || len(store.repo.assets) != 0 {
		t.Fatalf("upload left state behind: intents=%v assets=%v", store.repo.intents, store.repo.assets)
	}

	blobs.putErr = stderrors.New("disk unavailable")
	processor.err = nil
	processor.result = ports.ProcessedImage{
		Original: ports.ImageOutput{Name: "original", MIME: "image/jpeg", Data: []byte("x"), Width: 1, Height: 1},
	}
	_, err = service.Upload(context.Background(), UploadInput{ActorID: uuid.New(), Data: []byte("x")})
	requireCode(t, err, apperrors.CodeInternal)
	if len(store.repo.intents) != 0 {
		t.Fatalf("intents = %v, want empty", store.repo.intents)
	}
}

func TestUpdateAppliesCASAndHidesForeignAssets(t *testing.T) {
	store := newFakeStore()
	owner := uuid.New()
	other := uuid.New()
	asset := testAsset(owner, 3)
	store.repo.assets[asset.ID] = asset
	service := newTestService(t, store, newFakeBlobs(), &fakeProcessor{}, &fakeAuditor{})

	alt := "new alt"
	updated, err := service.Update(context.Background(), UpdateInput{
		ActorID:         owner,
		AssetID:         asset.ID,
		ExpectedVersion: 3,
		Alt:             &alt,
	})
	if err != nil {
		t.Fatalf("Update() error = %v", err)
	}
	if updated.Alt != alt || updated.Version != 4 {
		t.Fatalf("updated = %+v", updated)
	}

	_, err = service.Update(context.Background(), UpdateInput{
		ActorID:         other,
		AssetID:         asset.ID,
		ExpectedVersion: 4,
		Alt:             &alt,
	})
	requireCode(t, err, apperrors.CodeNotFound)

	_, err = service.Update(context.Background(), UpdateInput{
		ActorID:         owner,
		AssetID:         asset.ID,
		ExpectedVersion: 1,
		Alt:             &alt,
	})
	requireCode(t, err, apperrors.CodePreconditionFailed)
}

func TestDeleteSoftDeletesAndHidesForeignAssets(t *testing.T) {
	store := newFakeStore()
	owner := uuid.New()
	asset := testAsset(owner, 1)
	store.repo.assets[asset.ID] = asset
	service := newTestService(t, store, newFakeBlobs(), &fakeProcessor{}, &fakeAuditor{})

	if err := service.Delete(context.Background(), DeleteInput{ActorID: uuid.New(), AssetID: asset.ID}); apperrors.IsCode(err, apperrors.CodeNotFound) == false {
		t.Fatalf("foreign delete error = %v", err)
	}
	if err := service.Delete(context.Background(), DeleteInput{ActorID: owner, AssetID: asset.ID}); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	if !store.repo.softDeleted[asset.ID] {
		t.Fatal("asset must be soft deleted")
	}
}

func TestListPaginatesWithOpaqueCursor(t *testing.T) {
	store := newFakeStore()
	owner := uuid.New()
	ids := []uuid.UUID{uuid.New(), uuid.New(), uuid.New()}
	store.repo.listFn = func(ports.ListFilter) ([]domain.Asset, error) {
		return []domain.Asset{
			{ID: ids[2], OwnerID: owner},
			{ID: ids[1], OwnerID: owner},
			{ID: ids[0], OwnerID: owner},
		}, nil
	}
	service := newTestService(t, store, newFakeBlobs(), &fakeProcessor{}, &fakeAuditor{})

	result, err := service.List(context.Background(), ListInput{ActorID: owner, Limit: 2})
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(result.Assets) != 2 || result.NextCursor == "" {
		t.Fatalf("result = %+v", result)
	}
	decoded, err := decodeCursor(result.NextCursor)
	if err != nil || decoded != ids[1] {
		t.Fatalf("cursor = %v, %v; want %v", decoded, err, ids[1])
	}
	if _, err := service.List(context.Background(), ListInput{ActorID: owner, Limit: 2, Cursor: "bad"}); !apperrors.IsCode(err, apperrors.CodeValidation) {
		t.Fatalf("invalid cursor error = %v", err)
	}
}

func TestCleanupRemovesIntentsAndDeletedAssets(t *testing.T) {
	store := newFakeStore()
	blobs := newFakeBlobs()
	asset := testAsset(uuid.New(), 1)
	asset.Variants = []domain.Variant{
		{AssetID: asset.ID, Name: "original", StorageKey: "assets/11/11111111-1111-7111-8111-111111111111/original.jpg"},
		{AssetID: asset.ID, Name: "thumb", StorageKey: "assets/11/11111111-1111-7111-8111-111111111111/thumb.jpg"},
	}
	store.repo.assets[asset.ID] = asset
	store.repo.softDeleted[asset.ID] = true
	store.repo.intents["assets/22/22222222-2222-7222-8222-222222222222/original.jpg"] = time.Now().Add(-2 * time.Hour)
	blobs.data[asset.Variants[0].StorageKey] = []byte("a")
	blobs.data[asset.Variants[1].StorageKey] = []byte("b")

	cleaner, err := NewCleaner(CleanupConfig{Store: store, Blobs: blobs, Clock: clock.NewFake(time.Now())})
	if err != nil {
		t.Fatalf("NewCleaner() error = %v", err)
	}
	result, err := cleaner.Run(context.Background(), CleanupOptions{})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if result.Intents != 1 || result.Assets != 1 || result.Blobs != 2 {
		t.Fatalf("result = %+v", result)
	}
	if len(store.repo.intents) != 0 || len(store.repo.assets) != 0 {
		t.Fatalf("cleanup left state: intents=%v assets=%v", store.repo.intents, store.repo.assets)
	}
}

func newTestService(t *testing.T, store ports.Store, blobs ports.BlobStore, processor ports.Processor, auditor ports.Auditor) *Service {
	t.Helper()
	service, err := New(Config{
		Store:          store,
		Blobs:          blobs,
		Processor:      processor,
		Clock:          clock.NewFake(time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)),
		Auditor:        auditor,
		MaxUploadBytes: 1024,
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	return service
}

func testAsset(owner uuid.UUID, version int64) domain.Asset {
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	return domain.Asset{
		ID:           uuid.MustParse("33333333-3333-7333-8333-333333333333"),
		OwnerID:      owner,
		Visibility:   domain.VisibilityPrivate,
		MIME:         "image/jpeg",
		SizeBytes:    10,
		Width:        10,
		Height:       10,
		OriginalName: "image.jpg",
		Version:      version,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
}

func requireCode(t *testing.T, err error, code apperrors.Code) {
	t.Helper()
	appErr, ok := apperrors.From(err)
	if !ok {
		t.Fatalf("error = %v, want application error %q", err, code)
	}
	if appErr.Code != code {
		t.Fatalf("code = %q, want %q (error: %v)", appErr.Code, code, err)
	}
}
