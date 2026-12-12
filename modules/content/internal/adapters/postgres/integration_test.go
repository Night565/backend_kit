package postgres

import (
	"context"
	"errors"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/core/database"
	"github.com/Night565/backend_kit/core/logger"
	kitmigrations "github.com/Night565/backend_kit/core/migrations"
	"github.com/Night565/backend_kit/modules/content/internal/application/ports"
	"github.com/Night565/backend_kit/modules/content/internal/domain"
	contentmigrations "github.com/Night565/backend_kit/modules/content/migrations"
)

func TestStoreFlow(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}

	ctx := context.Background()
	adminDB, err := database.OpenSQL(dsn)
	if err != nil {
		t.Fatalf("open admin database: %v", err)
	}
	defer func() { _ = adminDB.Close() }()

	schema := "content_flow_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:16]
	if _, err := adminDB.ExecContext(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatalf("create schema: %v", err)
	}
	defer func() {
		_, _ = adminDB.ExecContext(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
	}()

	testDSN, err := dsnWithSearchPath(dsn, schema)
	if err != nil {
		t.Fatalf("build dsn: %v", err)
	}
	migrationDB, err := database.OpenSQL(testDSN)
	if err != nil {
		t.Fatalf("open migration database: %v", err)
	}
	defer func() { _ = migrationDB.Close() }()

	runner, err := kitmigrations.NewMulti(migrationDB, []kitmigrations.Source{
		{Name: "content", FS: contentmigrations.FS},
	}, kitmigrations.Config{}, logger.Nop())
	if err != nil {
		t.Fatalf("create migration runner: %v", err)
	}
	if _, err := runner.Up(ctx); err != nil {
		t.Fatalf("apply migrations: %v", err)
	}

	pool, err := database.Open(ctx, database.Config{DSN: testDSN})
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}
	defer pool.Close()

	store, err := NewStore(pool)
	if err != nil {
		t.Fatalf("NewStore() error = %v", err)
	}

	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	entry := newEntry(t, domain.EntryTypePage, "about", "About", now)
	if err := store.Entries().Insert(ctx, entry); err != nil {
		t.Fatalf("Insert() error = %v", err)
	}
	if err := store.Entries().Insert(ctx, entry); !errors.Is(err, ports.ErrSlugTaken) {
		t.Fatalf("duplicate Insert() error = %v, want ErrSlugTaken", err)
	}

	loaded, err := store.Entries().Get(ctx, entry.ID)
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if loaded.Status != domain.StatusDraft || loaded.Version != 1 || loaded.Title != "About" {
		t.Fatalf("loaded = %+v", loaded)
	}
	if loaded.Tags == nil || len(loaded.Tags) != 0 {
		t.Fatalf("tags = %#v", loaded.Tags)
	}

	list, err := store.Entries().List(ctx, ports.EntryListFilter{
		Type:  domain.EntryTypePage,
		Now:   now,
		Limit: 10,
	})
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(list) != 1 || list[0].ID != entry.ID {
		t.Fatalf("list = %+v", list)
	}

	published, revision := publish(t, ctx, store, entry.ID, 1, draftValue(t, "about", "About"), now)
	if published.Status != domain.StatusPublished || published.Version != 2 {
		t.Fatalf("published = %+v", published)
	}
	if revision.Number != 1 || published.Published == nil || published.Published.Number != 1 {
		t.Fatalf("revision = %+v, published revision = %+v", revision, published.Published)
	}

	if _, err := store.Entries().GetPublished(ctx, domain.EntryTypePage, "about", now.Add(-time.Hour)); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("GetPublished() before publication error = %v, want not found", err)
	}
	live, err := store.Entries().GetPublished(ctx, domain.EntryTypePage, "about", now)
	if err != nil {
		t.Fatalf("GetPublished() error = %v", err)
	}
	if live.Revision.Title != "About" {
		t.Fatalf("live = %+v", live)
	}

	changed := draftValue(t, "about", "Changed")
	updated, err := store.Entries().UpdateDraft(ctx, entry.ID, published.Version, changed, now.Add(time.Minute))
	if err != nil {
		t.Fatalf("UpdateDraft() error = %v", err)
	}
	if updated.Title != "Changed" || updated.Version != 3 {
		t.Fatalf("updated = %+v", updated)
	}
	live, err = store.Entries().GetPublished(ctx, domain.EntryTypePage, "about", now)
	if err != nil {
		t.Fatalf("GetPublished() after draft change error = %v", err)
	}
	if live.Revision.Title != "About" {
		t.Fatalf("live title = %q, want About", live.Revision.Title)
	}

	revisions, err := store.Revisions().List(ctx, ports.RevisionListFilter{EntryID: entry.ID, Limit: 10})
	if err != nil {
		t.Fatalf("List revisions error = %v", err)
	}
	if len(revisions) != 1 || revisions[0].Number != 1 {
		t.Fatalf("revisions = %+v", revisions)
	}

	renamed := draftValue(t, "about-v2", "Changed")
	published, revision = publish(t, ctx, store, entry.ID, updated.Version, renamed, now.Add(2*time.Minute))
	if revision.Number != 2 || published.PublishedSlug != "about-v2" {
		t.Fatalf("republished = %+v, revision = %+v", published, revision)
	}
	live, err = store.Entries().GetPublished(ctx, domain.EntryTypePage, "about-v2", now.Add(3*time.Minute))
	if err != nil {
		t.Fatalf("GetPublished() after rename error = %v", err)
	}
	if live.Revision.Title != "Changed" {
		t.Fatalf("live = %+v", live)
	}
	if _, err := store.Entries().GetPublished(ctx, domain.EntryTypePage, "about", now.Add(3*time.Minute)); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("old slug error = %v, want not found", err)
	}

	refs, err := store.Entries().ListPublishedRefs(ctx, ports.PublishedRefFilter{
		Now:   now.Add(3 * time.Minute),
		Limit: 10,
	})
	if err != nil {
		t.Fatalf("ListPublishedRefs() error = %v", err)
	}
	if len(refs) != 1 || refs[0].EntryID != entry.ID || refs[0].Slug != "about-v2" || refs[0].Type != domain.EntryTypePage || refs[0].NoIndex {
		t.Fatalf("refs = %+v", refs)
	}

	hidden := newEntry(t, domain.EntryTypePage, "hidden", "Hidden", now)
	if err := store.Entries().Insert(ctx, hidden); err != nil {
		t.Fatalf("insert hidden entry: %v", err)
	}
	hiddenDraft := draftValue(t, "hidden", "Hidden")
	hiddenDraft.SEO = domain.SEO{NoIndex: true}
	publish(t, ctx, store, hidden.ID, 1, hiddenDraft, now.Add(4*time.Minute))

	refs, err = store.Entries().ListPublishedRefs(ctx, ports.PublishedRefFilter{
		Now:   now.Add(5 * time.Minute),
		Limit: 10,
	})
	if err != nil {
		t.Fatalf("ListPublishedRefs() with noindex error = %v", err)
	}
	if len(refs) != 2 {
		t.Fatalf("refs with noindex = %+v", refs)
	}
	noIndexFound := false
	for _, ref := range refs {
		if ref.Slug == "hidden" && ref.NoIndex {
			noIndexFound = true
		}
	}
	if !noIndexFound {
		t.Fatalf("noindex ref not found: %+v", refs)
	}
}

func TestStorePublishSlugConflict(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	store, ctx, cleanup := newTestStore(t, dsn)
	defer cleanup()

	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	first := newEntry(t, domain.EntryTypePage, "about", "About", now)
	if err := store.Entries().Insert(ctx, first); err != nil {
		t.Fatalf("insert first entry: %v", err)
	}
	published, _ := publish(t, ctx, store, first.ID, 1, draftValue(t, "about", "About"), now)

	renamed := draftValue(t, "about-v2", "About")
	updated, err := store.Entries().UpdateDraft(ctx, first.ID, published.Version, renamed, now.Add(time.Minute))
	if err != nil {
		t.Fatalf("UpdateDraft() error = %v", err)
	}
	second := newEntry(t, domain.EntryTypePage, "about", "About", now)
	if err := store.Entries().Insert(ctx, second); err != nil {
		t.Fatalf("insert second entry: %v", err)
	}

	var publishErr error
	err = store.InTx(ctx, func(ctx context.Context, tx ports.Store) error {
		revision := domain.Revision{
			ID:        uuid.New(),
			EntryID:   second.ID,
			Slug:      second.Slug,
			Title:     second.Title,
			Blocks:    second.Blocks,
			Tags:      []string{},
			CreatedAt: now,
		}
		revision, err = tx.Revisions().Insert(ctx, revision)
		if err != nil {
			return err
		}
		_, publishErr = tx.Entries().MarkPublished(ctx, second.ID, 1, revision.ID, second.Slug, now, now.Add(time.Minute))
		return publishErr
	})
	if !errors.Is(publishErr, ports.ErrPublishedSlugTaken) {
		t.Fatalf("publish error = %v, want ErrPublishedSlugTaken (outer %v, updated %+v)", publishErr, err, updated)
	}
}

func TestStoreCleanup(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	store, ctx, cleanup := newTestStore(t, dsn)
	defer cleanup()

	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	entry := newEntry(t, domain.EntryTypeArticle, "news", "News", now)
	if err := store.Entries().Insert(ctx, entry); err != nil {
		t.Fatalf("Insert() error = %v", err)
	}

	version := int64(1)
	for index := 0; index < 4; index++ {
		value := draftValue(t, "news", "News "+string(rune('A'+index)))
		published, _ := publish(t, ctx, store, entry.ID, version, value, now.Add(time.Duration(index)*time.Minute))
		version = published.Version
	}

	trimmed, err := store.Revisions().Trim(ctx, 2, 10)
	if err != nil {
		t.Fatalf("Trim() error = %v", err)
	}
	if trimmed != 2 {
		t.Fatalf("trimmed = %d, want 2", trimmed)
	}
	revisions, err := store.Revisions().List(ctx, ports.RevisionListFilter{EntryID: entry.ID, Limit: 10})
	if err != nil {
		t.Fatalf("List revisions error = %v", err)
	}
	if len(revisions) != 2 || revisions[0].Number != 4 || revisions[1].Number != 3 {
		t.Fatalf("revisions = %+v", revisions)
	}

	if _, err := store.Entries().ClearPublication(ctx, entry.ID, version, domain.StatusArchived, now.Add(time.Hour)); err != nil {
		t.Fatalf("ClearPublication() error = %v", err)
	}
	purged, err := store.Entries().PurgeArchived(ctx, now.Add(2*time.Hour), 10)
	if err != nil {
		t.Fatalf("PurgeArchived() error = %v", err)
	}
	if purged != 1 {
		t.Fatalf("purged = %d, want 1", purged)
	}
	if _, err := store.Entries().Get(ctx, entry.ID); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("Get() after purge error = %v, want not found", err)
	}
}

func newTestStore(t *testing.T, dsn string) (*Store, context.Context, func()) {
	t.Helper()
	ctx := context.Background()
	adminDB, err := database.OpenSQL(dsn)
	if err != nil {
		t.Fatalf("open admin database: %v", err)
	}
	schema := "content_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:16]
	if _, err := adminDB.ExecContext(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatalf("create schema: %v", err)
	}

	testDSN, err := dsnWithSearchPath(dsn, schema)
	if err != nil {
		t.Fatalf("build dsn: %v", err)
	}
	migrationDB, err := database.OpenSQL(testDSN)
	if err != nil {
		t.Fatalf("open migration database: %v", err)
	}
	runner, err := kitmigrations.NewMulti(migrationDB, []kitmigrations.Source{
		{Name: "content", FS: contentmigrations.FS},
	}, kitmigrations.Config{}, logger.Nop())
	if err != nil {
		t.Fatalf("create migration runner: %v", err)
	}
	if _, err := runner.Up(ctx); err != nil {
		t.Fatalf("apply migrations: %v", err)
	}
	pool, err := database.Open(ctx, database.Config{DSN: testDSN})
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}
	store, err := NewStore(pool)
	if err != nil {
		t.Fatalf("NewStore() error = %v", err)
	}

	cleanup := func() {
		pool.Close()
		_ = migrationDB.Close()
		_, _ = adminDB.ExecContext(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
		_ = adminDB.Close()
	}
	return store, ctx, cleanup
}

func newEntry(t *testing.T, entryType domain.EntryType, slug, title string, now time.Time) domain.Entry {
	t.Helper()
	normalized, err := domain.NormalizeDraft(entryType, domain.Draft{
		Slug:   slug,
		Title:  title,
		Blocks: []domain.Block{{Type: domain.BlockTypeParagraph, Text: "Body"}},
	}, 1<<20)
	if err != nil {
		t.Fatalf("NormalizeDraft() error = %v", err)
	}
	entry := domain.Entry{
		ID:        uuid.New(),
		Type:      entryType,
		Status:    domain.StatusDraft,
		Version:   1,
		CreatedAt: now,
		UpdatedAt: now,
	}
	entry.ApplyDraft(normalized)
	return entry
}

func draftValue(t *testing.T, slug, title string) domain.Draft {
	t.Helper()
	normalized, err := domain.NormalizeDraft(domain.EntryTypePage, domain.Draft{
		Slug:   slug,
		Title:  title,
		Blocks: []domain.Block{{Type: domain.BlockTypeParagraph, Text: "Body"}},
	}, 1<<20)
	if err != nil {
		t.Fatalf("NormalizeDraft() error = %v", err)
	}
	return normalized
}

func publish(t *testing.T, ctx context.Context, store *Store, entryID uuid.UUID, expectedVersion int64, draft domain.Draft, now time.Time) (domain.Entry, domain.Revision) {
	t.Helper()
	var (
		updated  domain.Entry
		revision domain.Revision
	)
	err := store.InTx(ctx, func(ctx context.Context, tx ports.Store) error {
		current, err := tx.Entries().GetForUpdate(ctx, entryID)
		if err != nil {
			return err
		}
		revision = domain.Revision{
			ID:        uuid.New(),
			EntryID:   current.ID,
			Slug:      draft.Slug,
			Title:     draft.Title,
			Excerpt:   draft.Excerpt,
			Blocks:    draft.Blocks,
			SEO:       draft.SEO,
			Tags:      draft.Tags,
			Featured:  draft.Featured,
			CreatedAt: now,
		}
		revision, err = tx.Revisions().Insert(ctx, revision)
		if err != nil {
			return err
		}
		updated, err = tx.Entries().MarkPublished(ctx, entryID, expectedVersion, revision.ID, draft.Slug, now, now)
		return err
	})
	if err != nil {
		t.Fatalf("publish: %v", err)
	}
	return updated, revision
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
