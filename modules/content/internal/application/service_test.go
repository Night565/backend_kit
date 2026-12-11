package application

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/core/clock"
	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/modules/content/internal/application/ports"
	"github.com/Night565/backend_kit/modules/content/internal/domain"
)

var (
	testActor = uuid.MustParse("11111111-1111-7111-8111-111111111111")
	testNow   = time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
)

func TestPublishCreatesRevisionAndSchedule(t *testing.T) {
	store := newFakeStore()
	entry := seedEntry(t, store, domain.EntryTypePage, "about", "About", testNow)
	clk := clock.NewFake(testNow)
	publisher := &fakePublisher{}
	auditor := &fakeAuditor{}
	service := newTestService(t, store, clk, publisher, auditor)

	future := testNow.Add(time.Hour)
	published, err := service.PublishEntry(context.Background(), PublishEntryInput{
		ActorID:         testActor,
		EntryID:         entry.ID,
		Type:            domain.EntryTypePage,
		ExpectedVersion: entry.Version,
		PublishedAt:     &future,
	})
	if err != nil {
		t.Fatalf("PublishEntry() error = %v", err)
	}
	if published.Status != domain.StatusPublished || published.Version != 2 {
		t.Fatalf("published = %+v", published)
	}
	if published.PublishedAt == nil || !published.PublishedAt.Equal(future) {
		t.Fatalf("published at = %v, want %v", published.PublishedAt, future)
	}
	if published.Published == nil || published.Published.Number != 1 || published.Published.Title != "About" {
		t.Fatalf("published revision = %+v", published.Published)
	}
	if len(publisher.events) != 1 {
		t.Fatalf("events = %d, want 1", len(publisher.events))
	}
	event, ok := publisher.events[0].(ports.EntryScheduledEvent)
	if !ok {
		t.Fatalf("event type = %T, want EntryScheduledEvent", publisher.events[0])
	}
	if event.EntryID != entry.ID || event.Slug != "about" || !event.PublishedAt.Equal(future) {
		t.Fatalf("event = %+v", event)
	}
	if len(auditor.events) != 1 || auditor.events[0].Action != ports.ActionEntryPublished {
		t.Fatalf("audit events = %+v", auditor.events)
	}

	if _, err := service.GetPublished(context.Background(), domain.EntryTypePage, "about"); !apperrors.IsCode(err, apperrors.CodeNotFound) {
		t.Fatalf("GetPublished before schedule error = %v, want not found", err)
	}
	clk.Set(future)
	publishedEntry, err := service.GetPublished(context.Background(), domain.EntryTypePage, "about")
	if err != nil {
		t.Fatalf("GetPublished() error = %v", err)
	}
	if publishedEntry.Revision.Title != "About" {
		t.Fatalf("published entry = %+v", publishedEntry)
	}
}

func TestUpdatePublishedEntryKeepsLiveCopy(t *testing.T) {
	store := newFakeStore()
	entry := seedEntry(t, store, domain.EntryTypePage, "about", "About", testNow)
	clk := clock.NewFake(testNow)
	service := newTestService(t, store, clk, nil, &fakeAuditor{})

	published, err := service.PublishEntry(context.Background(), PublishEntryInput{
		ActorID:         testActor,
		EntryID:         entry.ID,
		Type:            domain.EntryTypePage,
		ExpectedVersion: entry.Version,
	})
	if err != nil {
		t.Fatalf("PublishEntry() error = %v", err)
	}

	updated, err := service.UpdateEntry(context.Background(), UpdateEntryInput{
		ActorID:         testActor,
		EntryID:         entry.ID,
		Type:            domain.EntryTypePage,
		ExpectedVersion: published.Version,
		Draft:           draft("about", "Changed"),
	})
	if err != nil {
		t.Fatalf("UpdateEntry() error = %v", err)
	}
	if updated.Title != "Changed" || !updated.HasUnpublishedChanges {
		t.Fatalf("updated = %+v", updated)
	}

	live, err := service.GetPublished(context.Background(), domain.EntryTypePage, "about")
	if err != nil {
		t.Fatalf("GetPublished() error = %v", err)
	}
	if live.Revision.Title != "About" {
		t.Fatalf("live title = %q, want About", live.Revision.Title)
	}

	republished, err := service.PublishEntry(context.Background(), PublishEntryInput{
		ActorID:         testActor,
		EntryID:         entry.ID,
		Type:            domain.EntryTypePage,
		ExpectedVersion: updated.Version,
	})
	if err != nil {
		t.Fatalf("second PublishEntry() error = %v", err)
	}
	if republished.Published == nil || republished.Published.Number != 2 || republished.Published.Title != "Changed" {
		t.Fatalf("republished = %+v", republished.Published)
	}
	if republished.HasUnpublishedChanges {
		t.Fatal("published entry must not have unpublished changes")
	}
}

func TestRestoreRevisionChangesDraftOnly(t *testing.T) {
	store := newFakeStore()
	entry := seedEntry(t, store, domain.EntryTypePage, "about", "About", testNow)
	clk := clock.NewFake(testNow)
	service := newTestService(t, store, clk, nil, &fakeAuditor{})

	published, err := service.PublishEntry(context.Background(), PublishEntryInput{
		ActorID:         testActor,
		EntryID:         entry.ID,
		Type:            domain.EntryTypePage,
		ExpectedVersion: entry.Version,
	})
	if err != nil {
		t.Fatalf("PublishEntry() error = %v", err)
	}
	revision := published.Published
	if revision == nil {
		t.Fatal("published revision is missing")
	}
	updated, err := service.UpdateEntry(context.Background(), UpdateEntryInput{
		ActorID:         testActor,
		EntryID:         entry.ID,
		Type:            domain.EntryTypePage,
		ExpectedVersion: published.Version,
		Draft:           draft("about", "Changed"),
	})
	if err != nil {
		t.Fatalf("UpdateEntry() error = %v", err)
	}

	restored, err := service.RestoreRevision(context.Background(), RestoreRevisionInput{
		ActorID:         testActor,
		Type:            domain.EntryTypePage,
		EntryID:         entry.ID,
		RevisionID:      revision.ID,
		ExpectedVersion: updated.Version,
	})
	if err != nil {
		t.Fatalf("RestoreRevision() error = %v", err)
	}
	if restored.Title != "About" || restored.Status != domain.StatusPublished {
		t.Fatalf("restored = %+v", restored)
	}
	if restored.Published == nil || restored.Published.Title != "About" {
		t.Fatalf("published snapshot = %+v", restored.Published)
	}
}

func TestUnpublishAndArchivePublishEvents(t *testing.T) {
	store := newFakeStore()
	entry := seedEntry(t, store, domain.EntryTypePage, "about", "About", testNow)
	clk := clock.NewFake(testNow)
	publisher := &fakePublisher{}
	service := newTestService(t, store, clk, publisher, &fakeAuditor{})

	published, err := service.PublishEntry(context.Background(), PublishEntryInput{
		ActorID:         testActor,
		EntryID:         entry.ID,
		Type:            domain.EntryTypePage,
		ExpectedVersion: entry.Version,
	})
	if err != nil {
		t.Fatalf("PublishEntry() error = %v", err)
	}
	unpublished, err := service.UnpublishEntry(context.Background(), UnpublishEntryInput{
		ActorID:         testActor,
		EntryID:         entry.ID,
		Type:            domain.EntryTypePage,
		ExpectedVersion: published.Version,
	})
	if err != nil {
		t.Fatalf("UnpublishEntry() error = %v", err)
	}
	if unpublished.Status != domain.StatusDraft || unpublished.PublishedRevisionID != nil {
		t.Fatalf("unpublished = %+v", unpublished)
	}
	if len(publisher.events) != 2 {
		t.Fatalf("events = %d, want 2", len(publisher.events))
	}
	event, ok := publisher.events[1].(ports.EntryUnpublishedEvent)
	if !ok || event.Reason != "unpublished" || event.Slug != "about" {
		t.Fatalf("unpublished event = %#v", publisher.events[1])
	}

	republished, err := service.PublishEntry(context.Background(), PublishEntryInput{
		ActorID:         testActor,
		EntryID:         entry.ID,
		Type:            domain.EntryTypePage,
		ExpectedVersion: unpublished.Version,
	})
	if err != nil {
		t.Fatalf("second PublishEntry() error = %v", err)
	}
	if err := service.ArchiveEntry(context.Background(), ArchiveEntryInput{
		ActorID:         testActor,
		EntryID:         entry.ID,
		Type:            domain.EntryTypePage,
		ExpectedVersion: republished.Version,
	}); err != nil {
		t.Fatalf("ArchiveEntry() error = %v", err)
	}
	if len(publisher.events) != 4 {
		t.Fatalf("events = %d, want 4", len(publisher.events))
	}
	archivedEvent, ok := publisher.events[3].(ports.EntryUnpublishedEvent)
	if !ok || archivedEvent.Reason != "archived" {
		t.Fatalf("archived event = %#v", publisher.events[3])
	}
	archived, err := service.GetEntry(context.Background(), domain.EntryTypePage, entry.ID)
	if err != nil {
		t.Fatalf("GetEntry() error = %v", err)
	}
	if archived.Status != domain.StatusArchived || archived.ArchivedAt == nil {
		t.Fatalf("archived = %+v", archived)
	}

	restored, err := service.UnarchiveEntry(context.Background(), UnarchiveEntryInput{
		ActorID:         testActor,
		EntryID:         entry.ID,
		Type:            domain.EntryTypePage,
		ExpectedVersion: archived.Version,
	})
	if err != nil {
		t.Fatalf("UnarchiveEntry() error = %v", err)
	}
	if restored.Status != domain.StatusDraft || restored.ArchivedAt != nil {
		t.Fatalf("restored = %+v", restored)
	}
}

func TestPublishRequiresBlocks(t *testing.T) {
	store := newFakeStore()
	entry := seedEntry(t, store, domain.EntryTypePage, "empty", "Empty", testNow)
	store.entries[entry.ID] = domain.Entry{
		ID:        entry.ID,
		Type:      entry.Type,
		Slug:      entry.Slug,
		Title:     entry.Title,
		Status:    domain.StatusDraft,
		Version:   1,
		CreatedAt: testNow,
		UpdatedAt: testNow,
	}
	service := newTestService(t, store, clock.NewFake(testNow), nil, &fakeAuditor{})

	_, err := service.PublishEntry(context.Background(), PublishEntryInput{
		ActorID:         testActor,
		EntryID:         entry.ID,
		Type:            domain.EntryTypePage,
		ExpectedVersion: 1,
	})
	if !apperrors.IsCode(err, apperrors.CodeValidation) {
		t.Fatalf("PublishEntry() error = %v, want validation", err)
	}
}

func newTestService(t *testing.T, store ports.Store, clk clock.Clock, publisher ports.EventPublisher, auditor ports.Auditor) *Service {
	t.Helper()
	service, err := New(Config{
		Store:           store,
		Clock:           clk,
		Auditor:         auditor,
		Publisher:       publisher,
		MaxContentBytes: 1 << 20,
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	return service
}

func seedEntry(t *testing.T, store *fakeStore, entryType domain.EntryType, slug, title string, now time.Time) domain.Entry {
	t.Helper()
	normalized, err := domain.NormalizeDraft(entryType, draft(slug, title), 1<<20)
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
	if err := store.Entries().Insert(context.Background(), entry); err != nil {
		t.Fatalf("Insert() error = %v", err)
	}
	return entry
}

func draft(slug, title string) domain.Draft {
	return domain.Draft{
		Slug:   slug,
		Title:  title,
		Blocks: []domain.Block{{Type: domain.BlockTypeParagraph, Text: "Body"}},
	}
}
