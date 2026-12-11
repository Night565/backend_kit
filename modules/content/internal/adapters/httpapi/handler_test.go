package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/core/clock"
	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/core/httpx"
	"github.com/Night565/backend_kit/modules/auth"
	"github.com/Night565/backend_kit/modules/content/internal/application"
	"github.com/Night565/backend_kit/modules/content/internal/domain"
)

var (
	testUser       = uuid.MustParse("11111111-1111-7111-8111-111111111111")
	testEntryID    = uuid.MustParse("22222222-2222-7222-8222-222222222222")
	testRevisionID = uuid.MustParse("33333333-3333-7333-8333-333333333333")
	testSessionID  = uuid.MustParse("44444444-4444-7444-8444-444444444444")
	testTime       = time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	testIdentity   = auth.Identity{UserID: testUser, SessionID: testSessionID, Role: auth.RoleAdmin}
)

type fakeService struct {
	create          func(context.Context, application.CreateEntryInput) (domain.Entry, error)
	update          func(context.Context, application.UpdateEntryInput) (domain.Entry, error)
	get             func(context.Context, domain.EntryType, uuid.UUID) (domain.Entry, error)
	list            func(context.Context, application.ListEntriesInput) (application.ListEntriesResult, error)
	publish         func(context.Context, application.PublishEntryInput) (domain.Entry, error)
	unpublish       func(context.Context, application.UnpublishEntryInput) (domain.Entry, error)
	archive         func(context.Context, application.ArchiveEntryInput) error
	unarchive       func(context.Context, application.UnarchiveEntryInput) (domain.Entry, error)
	listPublished   func(context.Context, application.ListPublishedInput) (application.ListPublishedResult, error)
	getPublished    func(context.Context, domain.EntryType, string) (domain.PublishedEntry, error)
	listRevisions   func(context.Context, application.ListRevisionsInput) (application.ListRevisionsResult, error)
	getRevision     func(context.Context, domain.EntryType, uuid.UUID, uuid.UUID) (domain.Revision, error)
	restoreRevision func(context.Context, application.RestoreRevisionInput) (domain.Entry, error)
	publishInput    *application.PublishEntryInput
	createInput     *application.CreateEntryInput
	updateInput     *application.UpdateEntryInput
}

func (s *fakeService) CreateEntry(ctx context.Context, in application.CreateEntryInput) (domain.Entry, error) {
	s.createInput = &in
	if s.create != nil {
		return s.create(ctx, in)
	}
	return domain.Entry{}, apperrors.NotFound("")
}

func (s *fakeService) UpdateEntry(ctx context.Context, in application.UpdateEntryInput) (domain.Entry, error) {
	s.updateInput = &in
	if s.update != nil {
		return s.update(ctx, in)
	}
	return domain.Entry{}, apperrors.NotFound("")
}

func (s *fakeService) GetEntry(ctx context.Context, entryType domain.EntryType, id uuid.UUID) (domain.Entry, error) {
	if s.get != nil {
		return s.get(ctx, entryType, id)
	}
	return domain.Entry{}, apperrors.NotFound("")
}

func (s *fakeService) ListEntries(ctx context.Context, in application.ListEntriesInput) (application.ListEntriesResult, error) {
	if s.list != nil {
		return s.list(ctx, in)
	}
	return application.ListEntriesResult{}, nil
}

func (s *fakeService) PublishEntry(ctx context.Context, in application.PublishEntryInput) (domain.Entry, error) {
	s.publishInput = &in
	if s.publish != nil {
		return s.publish(ctx, in)
	}
	return domain.Entry{}, apperrors.NotFound("")
}

func (s *fakeService) UnpublishEntry(ctx context.Context, in application.UnpublishEntryInput) (domain.Entry, error) {
	if s.unpublish != nil {
		return s.unpublish(ctx, in)
	}
	return domain.Entry{}, apperrors.NotFound("")
}

func (s *fakeService) ArchiveEntry(ctx context.Context, in application.ArchiveEntryInput) error {
	if s.archive != nil {
		return s.archive(ctx, in)
	}
	return apperrors.NotFound("")
}

func (s *fakeService) UnarchiveEntry(ctx context.Context, in application.UnarchiveEntryInput) (domain.Entry, error) {
	if s.unarchive != nil {
		return s.unarchive(ctx, in)
	}
	return domain.Entry{}, apperrors.NotFound("")
}

func (s *fakeService) ListPublished(ctx context.Context, in application.ListPublishedInput) (application.ListPublishedResult, error) {
	if s.listPublished != nil {
		return s.listPublished(ctx, in)
	}
	return application.ListPublishedResult{}, nil
}

func (s *fakeService) GetPublished(ctx context.Context, entryType domain.EntryType, slug string) (domain.PublishedEntry, error) {
	if s.getPublished != nil {
		return s.getPublished(ctx, entryType, slug)
	}
	return domain.PublishedEntry{}, apperrors.NotFound("")
}

func (s *fakeService) ListRevisions(ctx context.Context, in application.ListRevisionsInput) (application.ListRevisionsResult, error) {
	if s.listRevisions != nil {
		return s.listRevisions(ctx, in)
	}
	return application.ListRevisionsResult{}, nil
}

func (s *fakeService) GetRevision(ctx context.Context, entryType domain.EntryType, entryID, revisionID uuid.UUID) (domain.Revision, error) {
	if s.getRevision != nil {
		return s.getRevision(ctx, entryType, entryID, revisionID)
	}
	return domain.Revision{}, apperrors.NotFound("")
}

func (s *fakeService) RestoreRevision(ctx context.Context, in application.RestoreRevisionInput) (domain.Entry, error) {
	if s.restoreRevision != nil {
		return s.restoreRevision(ctx, in)
	}
	return domain.Entry{}, apperrors.NotFound("")
}

type fakeAccess struct {
	allow bool
	err   error
}

func (a *fakeAccess) Can(context.Context, auth.Identity, string) (bool, error) {
	return a.allow, a.err
}

func (a *fakeAccess) Require(string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if a.err != nil {
				httpx.WriteError(w, r, apperrors.Internal(a.err))
				return
			}
			if !a.allow {
				httpx.WriteError(w, r, apperrors.Forbidden("Access denied"))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func TestCreatePage(t *testing.T) {
	service := &fakeService{
		create: func(context.Context, application.CreateEntryInput) (domain.Entry, error) {
			return sampleEntry(domain.StatusDraft, nil), nil
		},
	}
	handler := newTestHandler(t, service, &fakeAccess{allow: true}, true)

	request := httptest.NewRequest(http.MethodPost, "/pages",
		strings.NewReader(`{"slug":"about","title":"About","blocks":[{"type":"paragraph","text":"Body"}]}`))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusCreated {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	if recorder.Header().Get("ETag") != `"3"` {
		t.Fatalf("etag = %q", recorder.Header().Get("ETag"))
	}
	if service.createInput == nil || service.createInput.Type != domain.EntryTypePage {
		t.Fatalf("create input = %+v", service.createInput)
	}
	var response struct {
		Data entryResponse `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if response.Data.Status != "draft" || response.Data.ID != testEntryID.String() {
		t.Fatalf("response = %+v", response.Data)
	}
}

func TestCreatePageRejectsInvalidAsset(t *testing.T) {
	handler := newTestHandler(t, &fakeService{}, &fakeAccess{allow: true}, true)
	request := httptest.NewRequest(http.MethodPost, "/pages",
		strings.NewReader(`{"slug":"about","title":"About","blocks":[{"type":"image","asset_id":"bad"}]}`))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), `"field":"blocks.0.asset_id"`) {
		t.Fatalf("body = %s", recorder.Body.String())
	}
}

func TestAdminRequiresPermission(t *testing.T) {
	handler := newTestHandler(t, &fakeService{}, &fakeAccess{allow: false}, true)
	request := httptest.NewRequest(http.MethodGet, "/pages", nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
}

func TestUpdateRequiresIfMatch(t *testing.T) {
	handler := newTestHandler(t, &fakeService{}, &fakeAccess{allow: true}, true)
	request := httptest.NewRequest(http.MethodPut, "/pages/"+testEntryID.String(),
		strings.NewReader(`{"slug":"about","title":"About","blocks":[{"type":"paragraph","text":"Body"}]}`))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusPreconditionFailed {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
}

func TestGetPageReturnsScheduledStatus(t *testing.T) {
	future := testTime.Add(time.Hour)
	service := &fakeService{
		get: func(context.Context, domain.EntryType, uuid.UUID) (domain.Entry, error) {
			return sampleEntry(domain.StatusPublished, &future), nil
		},
	}
	handler := newTestHandler(t, service, &fakeAccess{allow: true}, true)
	request := httptest.NewRequest(http.MethodGet, "/pages/"+testEntryID.String(), nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	var response struct {
		Data entryResponse `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if response.Data.Status != "scheduled" {
		t.Fatalf("status = %q, want scheduled", response.Data.Status)
	}
}

func TestPublicPageETag(t *testing.T) {
	service := &fakeService{
		getPublished: func(context.Context, domain.EntryType, string) (domain.PublishedEntry, error) {
			return samplePublishedEntry(), nil
		},
	}
	handler := newTestHandler(t, service, &fakeAccess{allow: true}, true)
	request := httptest.NewRequest(http.MethodGet, "/public/pages/about", nil)
	request.Header.Set("If-None-Match", `"`+testRevisionID.String()+`"`)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusNotModified {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	if recorder.Header().Get("Cache-Control") != "no-cache" {
		t.Fatalf("cache control = %q", recorder.Header().Get("Cache-Control"))
	}
}

func TestPublishParsesPublishedAt(t *testing.T) {
	service := &fakeService{
		get: func(context.Context, domain.EntryType, uuid.UUID) (domain.Entry, error) {
			return sampleEntry(domain.StatusDraft, nil), nil
		},
		publish: func(_ context.Context, in application.PublishEntryInput) (domain.Entry, error) {
			return sampleEntry(domain.StatusPublished, nil), nil
		},
	}
	handler := newTestHandler(t, service, &fakeAccess{allow: true}, true)
	request := httptest.NewRequest(http.MethodPost, "/pages/"+testEntryID.String()+"/publish",
		strings.NewReader(`{"published_at":"2026-12-12T12:00:00Z"}`))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("If-Match", `"3"`)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	if service.publishInput == nil || service.publishInput.PublishedAt == nil {
		t.Fatalf("publish input = %+v", service.publishInput)
	}
	want := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	if !service.publishInput.PublishedAt.Equal(want) {
		t.Fatalf("published at = %v, want %v", service.publishInput.PublishedAt, want)
	}
}

func newTestHandler(t *testing.T, service Service, access Authorizer, authenticated bool) *Handler {
	t.Helper()
	handler, err := New(Config{
		Service:      service,
		Access:       access,
		Identity:     identityFunc(authenticated),
		Clock:        clock.NewFake(testTime),
		CSRF:         CSRFConfig{Disable: true},
		MaxBodyBytes: 1 << 20,
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	return handler
}

func identityFunc(authenticated bool) IdentityFunc {
	return func(context.Context) (auth.Identity, bool) {
		if !authenticated {
			return auth.Identity{}, false
		}
		return testIdentity, true
	}
}

func sampleEntry(status domain.Status, publishedAt *time.Time) domain.Entry {
	var publishedRevisionID *uuid.UUID
	publishedSlug := ""
	if status == domain.StatusPublished {
		id := testRevisionID
		publishedRevisionID = &id
		publishedSlug = "about"
	}
	return domain.Entry{
		ID:                  testEntryID,
		Type:                domain.EntryTypePage,
		Slug:                "about",
		Title:               "About",
		Blocks:              []domain.Block{{Type: domain.BlockTypeParagraph, Text: "Body"}},
		Tags:                []string{},
		Status:              status,
		Version:             3,
		PublishedRevisionID: publishedRevisionID,
		PublishedSlug:       publishedSlug,
		PublishedAt:         publishedAt,
		CreatedAt:           testTime,
		UpdatedAt:           testTime,
	}
}

func samplePublishedEntry() domain.PublishedEntry {
	return domain.PublishedEntry{
		EntryID: testEntryID,
		Type:    domain.EntryTypePage,
		Revision: domain.Revision{
			ID:        testRevisionID,
			EntryID:   testEntryID,
			Number:    1,
			Slug:      "about",
			Title:     "About",
			Blocks:    []domain.Block{{Type: domain.BlockTypeParagraph, Text: "Body"}},
			Tags:      []string{},
			CreatedAt: testTime,
		},
		PublishedAt: testTime,
	}
}
