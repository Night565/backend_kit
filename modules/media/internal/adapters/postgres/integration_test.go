package postgres_test

import (
	"context"
	stderrors "errors"
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Night565/backend_kit/core/database"
	"github.com/Night565/backend_kit/core/logger"
	kitmigrations "github.com/Night565/backend_kit/core/migrations"
	"github.com/Night565/backend_kit/modules/media/internal/adapters/postgres"
	"github.com/Night565/backend_kit/modules/media/internal/application/ports"
	"github.com/Night565/backend_kit/modules/media/internal/domain"
	mediamigrations "github.com/Night565/backend_kit/modules/media/migrations"
)

var (
	testPool  *pgxpool.Pool
	testStore *postgres.Store
)

func TestMain(m *testing.M) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		os.Exit(m.Run())
	}
	os.Exit(runTests(m, dsn))
}

func runTests(m *testing.M, dsn string) int {
	ctx := context.Background()

	admin, err := database.OpenSQL(dsn)
	if err != nil {
		fmt.Fprintf(os.Stderr, "media postgres test: open admin database: %v\n", err)
		return 1
	}
	defer func() { _ = admin.Close() }()

	schema := "media_it_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:16]
	if _, err := admin.ExecContext(ctx, "CREATE SCHEMA "+schema); err != nil {
		fmt.Fprintf(os.Stderr, "media postgres test: create schema: %v\n", err)
		return 1
	}
	defer func() {
		_, _ = admin.ExecContext(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
	}()

	testDSN, err := dsnWithSearchPath(dsn, schema)
	if err != nil {
		fmt.Fprintf(os.Stderr, "media postgres test: build dsn: %v\n", err)
		return 1
	}

	migrationDB, err := database.OpenSQL(testDSN)
	if err != nil {
		fmt.Fprintf(os.Stderr, "media postgres test: open migration database: %v\n", err)
		return 1
	}
	defer func() { _ = migrationDB.Close() }()

	runner, err := kitmigrations.New(migrationDB, mediamigrations.FS, kitmigrations.Config{}, logger.Nop())
	if err != nil {
		fmt.Fprintf(os.Stderr, "media postgres test: create migration runner: %v\n", err)
		return 1
	}
	if _, err := runner.Up(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "media postgres test: apply migrations: %v\n", err)
		return 1
	}

	pool, err := database.Open(ctx, database.Config{DSN: testDSN})
	if err != nil {
		fmt.Fprintf(os.Stderr, "media postgres test: open pool: %v\n", err)
		return 1
	}
	defer pool.Close()

	store, err := postgres.NewStore(pool)
	if err != nil {
		fmt.Fprintf(os.Stderr, "media postgres test: create store: %v\n", err)
		return 1
	}

	testPool = pool
	testStore = store
	return m.Run()
}

func TestInsertGetList(t *testing.T) {
	reset(t)
	ctx := context.Background()
	owner := uuid.New()
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)

	ids := []uuid.UUID{
		uuid.MustParse("00000000-0000-7000-8000-000000000001"),
		uuid.MustParse("00000000-0000-7000-8000-000000000002"),
		uuid.MustParse("00000000-0000-7000-8000-000000000003"),
	}
	var inserted []domain.Asset
	for index, id := range ids {
		asset, variants := newAssetWithID(t, id, owner, domain.VisibilityPrivate, now.Add(time.Duration(index)*time.Minute))
		if err := testStore.Assets().Insert(ctx, asset, variants); err != nil {
			t.Fatalf("Insert() error = %v", err)
		}
		inserted = append(inserted, asset)
	}

	got, err := testStore.Assets().Get(ctx, inserted[0].ID)
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if got.ID != inserted[0].ID || len(got.Variants) != 2 {
		t.Fatalf("asset = %+v", got)
	}

	first, err := testStore.Assets().List(ctx, ports.ListFilter{OwnerID: &owner, Limit: 2})
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(first) != 2 {
		t.Fatalf("first page = %d", len(first))
	}
	if first[0].ID != inserted[2].ID {
		t.Fatalf("first page order = %v", first)
	}

	second, err := testStore.Assets().List(ctx, ports.ListFilter{OwnerID: &owner, Cursor: first[1].ID, Limit: 2})
	if err != nil {
		t.Fatalf("List(cursor) error = %v", err)
	}
	if len(second) != 1 || second[0].ID != inserted[0].ID {
		t.Fatalf("second page = %+v", second)
	}

	visibility := domain.VisibilityPrivate
	filtered, err := testStore.Assets().List(ctx, ports.ListFilter{OwnerID: &owner, Visibility: visibility, Limit: 5})
	if err != nil || len(filtered) != 3 {
		t.Fatalf("List(visibility) = %d, %v", len(filtered), err)
	}

	if _, err := testStore.Assets().Get(ctx, uuid.New()); !stderrors.Is(err, ports.ErrNotFound) {
		t.Fatalf("Get(missing) error = %v", err)
	}
}

func TestUpdateMetadataCAS(t *testing.T) {
	reset(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	asset, variants := newAsset(t, uuid.New(), domain.VisibilityPrivate, now)
	if err := testStore.Assets().Insert(ctx, asset, variants); err != nil {
		t.Fatalf("Insert() error = %v", err)
	}

	updated, err := testStore.Assets().UpdateMetadata(ctx, asset.ID, 1, ports.MetadataUpdate{
		Alt:        "alt",
		Title:      "title",
		Visibility: domain.VisibilityPublic,
	}, now.Add(time.Minute))
	if err != nil {
		t.Fatalf("UpdateMetadata() error = %v", err)
	}
	if updated.Version != 2 || updated.Alt != "alt" || !updated.Public() || len(updated.Variants) != 2 {
		t.Fatalf("updated = %+v", updated)
	}

	if _, err := testStore.Assets().UpdateMetadata(ctx, asset.ID, 1, ports.MetadataUpdate{}, now); !stderrors.Is(err, ports.ErrConflict) {
		t.Fatalf("stale update error = %v, want conflict", err)
	}
	if _, err := testStore.Assets().UpdateMetadata(ctx, uuid.New(), 1, ports.MetadataUpdate{}, now); !stderrors.Is(err, ports.ErrNotFound) {
		t.Fatalf("missing update error = %v, want not found", err)
	}
}

func TestSoftDeleteAndHardDelete(t *testing.T) {
	reset(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	asset, variants := newAsset(t, uuid.New(), domain.VisibilityPrivate, now)
	if err := testStore.Assets().Insert(ctx, asset, variants); err != nil {
		t.Fatalf("Insert() error = %v", err)
	}

	deleted, err := testStore.Assets().SoftDelete(ctx, asset.ID, now)
	if err != nil || !deleted {
		t.Fatalf("SoftDelete() = %v, %v", deleted, err)
	}
	if deleted, err := testStore.Assets().SoftDelete(ctx, asset.ID, now); err != nil || deleted {
		t.Fatalf("second SoftDelete() = %v, %v", deleted, err)
	}
	if _, err := testStore.Assets().Get(ctx, asset.ID); !stderrors.Is(err, ports.ErrNotFound) {
		t.Fatalf("Get(deleted) error = %v", err)
	}

	assets, err := testStore.Assets().DeletedBefore(ctx, now.Add(time.Hour), 10)
	if err != nil || len(assets) != 1 || len(assets[0].Variants) != 2 {
		t.Fatalf("DeletedBefore() = %+v, %v", assets, err)
	}
	if err := testStore.Assets().HardDelete(ctx, asset.ID); err != nil {
		t.Fatalf("HardDelete() error = %v", err)
	}
	var count int
	if err := testPool.QueryRow(ctx, `SELECT count(*) FROM media_variants`).Scan(&count); err != nil {
		t.Fatalf("count variants: %v", err)
	}
	if count != 0 {
		t.Fatalf("variants after cascade = %d", count)
	}
}

func TestBlobIntents(t *testing.T) {
	reset(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	keys := []string{
		"assets/11/11111111-1111-7111-8111-111111111111/original.jpg",
		"assets/11/11111111-1111-7111-8111-111111111111/thumb.jpg",
	}
	if err := testStore.Assets().InsertIntents(ctx, keys, now.Add(-2*time.Hour)); err != nil {
		t.Fatalf("InsertIntents() error = %v", err)
	}
	if err := testStore.Assets().InsertIntents(ctx, keys, now); err != nil {
		t.Fatalf("InsertIntents(duplicate) error = %v", err)
	}

	expired, err := testStore.Assets().ExpiredIntents(ctx, now.Add(-time.Hour), 10)
	if err != nil || len(expired) != 2 {
		t.Fatalf("ExpiredIntents() = %v, %v", expired, err)
	}
	if err := testStore.Assets().DeleteIntents(ctx, expired); err != nil {
		t.Fatalf("DeleteIntents() error = %v", err)
	}
	expired, err = testStore.Assets().ExpiredIntents(ctx, now.Add(time.Hour), 10)
	if err != nil || len(expired) != 0 {
		t.Fatalf("ExpiredIntents(after) = %v, %v", expired, err)
	}
}

func TestConstraints(t *testing.T) {
	reset(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	asset, _ := newAsset(t, uuid.New(), domain.VisibilityPrivate, now)

	asset.Visibility = "hidden"
	if _, err := testPool.Exec(ctx, `
		INSERT INTO media_assets
			(id, owner_id, visibility, mime, size_bytes, width, height, checksum,
			 original_name, alt, title, version, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, '', '', 1, $10, $10)`,
		asset.ID, asset.OwnerID, asset.Visibility.String(), asset.MIME, asset.SizeBytes,
		asset.Width, asset.Height, asset.Checksum, asset.OriginalName, now,
	); !database.IsCheckViolation(err) {
		t.Fatalf("invalid visibility error = %v, want check violation", err)
	}

	asset.Visibility = domain.VisibilityPrivate
	asset.Checksum = []byte{1, 2, 3}
	if _, err := testPool.Exec(ctx, `
		INSERT INTO media_assets
			(id, owner_id, visibility, mime, size_bytes, width, height, checksum,
			 original_name, alt, title, version, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, '', '', 1, $10, $10)`,
		asset.ID, asset.OwnerID, asset.Visibility.String(), asset.MIME, asset.SizeBytes,
		asset.Width, asset.Height, asset.Checksum, asset.OriginalName, now,
	); !database.IsCheckViolation(err) {
		t.Fatalf("invalid checksum error = %v, want check violation", err)
	}
}

func reset(t *testing.T) {
	t.Helper()
	if testStore == nil {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	ctx := context.Background()
	if _, err := testPool.Exec(ctx, `TRUNCATE media_blob_intents, media_variants, media_assets`); err != nil {
		t.Fatalf("truncate media tables: %v", err)
	}
}

func newAsset(t *testing.T, owner uuid.UUID, visibility domain.Visibility, now time.Time) (domain.Asset, []domain.Variant) {
	t.Helper()
	id, err := uuid.NewV7()
	if err != nil {
		t.Fatalf("NewV7() error = %v", err)
	}
	return newAssetWithID(t, id, owner, visibility, now)
}

func newAssetWithID(t *testing.T, id uuid.UUID, owner uuid.UUID, visibility domain.Visibility, now time.Time) (domain.Asset, []domain.Variant) {
	t.Helper()
	checksum := make([]byte, 32)
	checksum[0] = byte(now.UnixNano())
	asset := domain.Asset{
		ID:           id,
		OwnerID:      owner,
		Visibility:   visibility,
		MIME:         "image/jpeg",
		SizeBytes:    100,
		Width:        10,
		Height:       10,
		Checksum:     checksum,
		OriginalName: "photo.jpg",
		Alt:          "alt",
		Title:        "title",
		Version:      1,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	variants := []domain.Variant{
		{
			AssetID: id, Name: "original", MIME: "image/jpeg", SizeBytes: 100,
			Width: 10, Height: 10, Checksum: checksum,
			StorageKey: "assets/" + id.String()[:2] + "/" + id.String() + "/original.jpg",
			CreatedAt:  now,
		},
		{
			AssetID: id, Name: "thumb", MIME: "image/jpeg", SizeBytes: 20,
			Width: 5, Height: 5, Checksum: checksum,
			StorageKey: "assets/" + id.String()[:2] + "/" + id.String() + "/thumb.jpg",
			CreatedAt:  now,
		},
	}
	return asset, variants
}

func dsnWithSearchPath(dsn, schema string) (string, error) {
	parsed, err := url.Parse(dsn)
	if err != nil {
		return "", err
	}
	query := parsed.Query()
	query.Set("search_path", schema)
	parsed.RawQuery = query.Encode()
	return parsed.String(), nil
}
