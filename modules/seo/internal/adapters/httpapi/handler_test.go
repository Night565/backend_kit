package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/core/httpx"
	"github.com/Night565/backend_kit/modules/auth"
	"github.com/Night565/backend_kit/modules/seo/internal/application"
	"github.com/Night565/backend_kit/modules/seo/internal/domain"
)

func TestRedirectLifecycle(t *testing.T) {
	service := newFakeService()
	handler := newTestHandler(t, service, true)

	create := doRequest(t, handler, http.MethodPost, "/redirects",
		`{"from_path":"/old","to_path":"/new","match_type":"exact","status_code":301}`,
		map[string]string{"Content-Type": "application/json"})
	if create.Code != http.StatusCreated {
		t.Fatalf("create status = %d, body = %s", create.Code, create.Body.String())
	}
	if etag := create.Header().Get(httpx.ETagHeader); etag != `"1"` {
		t.Fatalf("create etag = %q", etag)
	}
	id := service.lastID
	if id == uuid.Nil {
		t.Fatal("no redirect was stored")
	}

	get := doRequest(t, handler, http.MethodGet, "/redirects/"+id.String(), "", nil)
	if get.Code != http.StatusOK {
		t.Fatalf("get status = %d, body = %s", get.Code, get.Body.String())
	}

	updateWithoutMatch := doRequest(t, handler, http.MethodPut, "/redirects/"+id.String(),
		`{"from_path":"/old","to_path":"/newer"}`, map[string]string{"Content-Type": "application/json"})
	if updateWithoutMatch.Code != http.StatusPreconditionFailed {
		t.Fatalf("update without If-Match status = %d", updateWithoutMatch.Code)
	}

	update := doRequest(t, handler, http.MethodPut, "/redirects/"+id.String(),
		`{"from_path":"/old","to_path":"/newer"}`, map[string]string{
			"Content-Type": "application/json",
			"If-Match":     `"1"`,
		})
	if update.Code != http.StatusOK {
		t.Fatalf("update status = %d, body = %s", update.Code, update.Body.String())
	}

	deleteWithoutMatch := doRequest(t, handler, http.MethodDelete, "/redirects/"+id.String(), "", nil)
	if deleteWithoutMatch.Code != http.StatusPreconditionFailed {
		t.Fatalf("delete without If-Match status = %d", deleteWithoutMatch.Code)
	}

	deleteRequest := doRequest(t, handler, http.MethodDelete, "/redirects/"+id.String(), "", map[string]string{"If-Match": `"2"`})
	if deleteRequest.Code != http.StatusNoContent {
		t.Fatalf("delete status = %d, body = %s", deleteRequest.Code, deleteRequest.Body.String())
	}
}

func TestRedirectListAndValidation(t *testing.T) {
	service := newFakeService()
	service.seed(domain.Redirect{FromPath: "/old", ToPath: "/new", Enabled: true})
	handler := newTestHandler(t, service, true)

	list := doRequest(t, handler, http.MethodGet, "/redirects?limit=10&enabled=true", "", nil)
	if list.Code != http.StatusOK {
		t.Fatalf("list status = %d, body = %s", list.Code, list.Body.String())
	}
	if !strings.Contains(list.Body.String(), `"redirects"`) {
		t.Fatalf("list body = %s", list.Body.String())
	}

	invalid := doRequest(t, handler, http.MethodPost, "/redirects",
		`{"from_path":"old","to_path":"/new"}`, map[string]string{"Content-Type": "application/json"})
	if invalid.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid status = %d, body = %s", invalid.Code, invalid.Body.String())
	}
}

func TestRedirectPermissions(t *testing.T) {
	service := newFakeService()
	denied := newTestHandler(t, service, false)
	response := doRequest(t, denied, http.MethodGet, "/redirects", "", nil)
	if response.Code != http.StatusForbidden {
		t.Fatalf("denied status = %d", response.Code)
	}
}

func TestResolveRedirectPublic(t *testing.T) {
	service := newFakeService()
	service.resolve = application.ResolvedRedirect{
		Redirect: domain.Redirect{StatusCode: 301},
		Location: "/new",
	}
	service.resolveFound = true
	handler := newTestHandler(t, service, true)

	found := doRequest(t, handler, http.MethodGet, "/resolve?path=/old", "", nil)
	if found.Code != http.StatusOK || !strings.Contains(found.Body.String(), `"location":"/new"`) {
		t.Fatalf("resolve = %d %s", found.Code, found.Body.String())
	}

	service.resolveFound = false
	missing := doRequest(t, handler, http.MethodGet, "/resolve?path=/missing", "", nil)
	if missing.Code != http.StatusOK || !strings.Contains(missing.Body.String(), `"redirect":null`) {
		t.Fatalf("missing resolve = %d %s", missing.Code, missing.Body.String())
	}

	invalid := doRequest(t, handler, http.MethodGet, "/resolve?path=old", "", nil)
	if invalid.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid resolve status = %d, body = %s", invalid.Code, invalid.Body.String())
	}
}

func TestSitemapAndRobotsHandlers(t *testing.T) {
	service := newFakeService()
	service.document = application.SitemapDocument{
		Parts: []application.SitemapPart{{
			Number: 1,
			XML:    []byte(`<?xml version="1.0"?><urlset></urlset>`),
			ETag:   `"sitemap-1"`,
		}},
	}
	service.robots = []byte("User-agent: *\nDisallow: /\n")
	service.robotsETag = `"robots-1"`
	handler := newTestHandler(t, service, true)

	sitemap := doRequest(t, handler, http.MethodGet, "/sitemap.xml", "", nil)
	if sitemap.Code != http.StatusOK {
		t.Fatalf("sitemap status = %d, body = %s", sitemap.Code, sitemap.Body.String())
	}
	if contentType := sitemap.Header().Get("Content-Type"); !strings.Contains(contentType, "application/xml") {
		t.Fatalf("sitemap content type = %q", contentType)
	}

	notModified := doRequest(t, handler, http.MethodGet, "/sitemap.xml", "", map[string]string{"If-None-Match": `"sitemap-1"`})
	if notModified.Code != http.StatusNotModified {
		t.Fatalf("sitemap not-modified status = %d", notModified.Code)
	}

	missingPart := doRequest(t, handler, http.MethodGet, "/sitemap-2.xml", "", nil)
	if missingPart.Code != http.StatusNotFound {
		t.Fatalf("missing sitemap part status = %d", missingPart.Code)
	}

	robots := doRequest(t, handler, http.MethodGet, "/robots.txt", "", nil)
	if robots.Code != http.StatusOK || robots.Header().Get("Content-Type") != "text/plain; charset=utf-8" {
		t.Fatalf("robots = %d %q", robots.Code, robots.Header().Get("Content-Type"))
	}
}

func TestHandlerRejectsUnknownRoute(t *testing.T) {
	handler := newTestHandler(t, newFakeService(), true)
	response := doRequest(t, handler, http.MethodGet, "/unknown", "", nil)
	if response.Code != http.StatusNotFound {
		t.Fatalf("status = %d", response.Code)
	}
}

func newTestHandler(t *testing.T, service Service, allowed bool) http.Handler {
	t.Helper()
	handler, err := New(Config{
		Service: service,
		Access:  &fakeAccess{allowed: allowed},
		Identity: func(context.Context) (auth.Identity, bool) {
			return auth.Identity{UserID: uuid.New(), Role: auth.RoleAdmin}, true
		},
		CSRF:            CSRFConfig{Disable: true},
		MaxBodyBytes:    4096,
		SitemapCacheTTL: time.Minute,
		RobotsCacheTTL:  time.Minute,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return handler
}

func doRequest(t *testing.T, handler http.Handler, method, path, body string, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	var reader *strings.Reader
	if body == "" {
		reader = strings.NewReader("")
	} else {
		reader = strings.NewReader(body)
	}
	request := httptest.NewRequest(method, path, reader)
	for key, value := range headers {
		request.Header.Set(key, value)
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

type fakeAccess struct {
	allowed bool
}

func (a *fakeAccess) Can(context.Context, auth.Identity, string) (bool, error) {
	return a.allowed, nil
}

func (a *fakeAccess) Require(string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		if a.allowed {
			return next
		}
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			httpx.WriteError(w, r, apperrors.Forbidden("Access denied"))
		})
	}
}

type fakeService struct {
	redirects    map[uuid.UUID]domain.Redirect
	lastID       uuid.UUID
	resolve      application.ResolvedRedirect
	resolveFound bool
	document     application.SitemapDocument
	robots       []byte
	robotsETag   string
}

func newFakeService() *fakeService {
	return &fakeService{redirects: make(map[uuid.UUID]domain.Redirect)}
}

func (s *fakeService) seed(redirect domain.Redirect) domain.Redirect {
	if redirect.ID == uuid.Nil {
		redirect.ID = uuid.New()
	}
	if redirect.Version == 0 {
		redirect.Version = 1
	}
	if redirect.StatusCode == 0 {
		redirect.StatusCode = 301
	}
	if redirect.MatchType == "" {
		redirect.MatchType = domain.MatchTypeExact
	}
	redirect.CreatedAt = time.Now().UTC()
	redirect.UpdatedAt = redirect.CreatedAt
	s.redirects[redirect.ID] = redirect
	return redirect
}

func (s *fakeService) CreateRedirect(_ context.Context, in application.CreateRedirectInput) (domain.Redirect, error) {
	for _, current := range s.redirects {
		if current.MatchType == in.Draft.MatchType && current.FromPath == in.Draft.FromPath {
			return domain.Redirect{}, apperrors.Conflict("SEO redirect for this path already exists")
		}
	}
	redirect := s.seed(domain.Redirect{
		FromPath:   in.Draft.FromPath,
		ToPath:     in.Draft.ToPath,
		MatchType:  in.Draft.MatchType,
		StatusCode: in.Draft.StatusCode,
		Enabled:    in.Draft.Enabled,
	})
	if !strings.HasPrefix(redirect.FromPath, "/") {
		return domain.Redirect{}, apperrors.Validation(apperrors.Detail{Field: "from_path", Code: "invalid"})
	}
	s.lastID = redirect.ID
	return redirect, nil
}

func (s *fakeService) UpdateRedirect(_ context.Context, in application.UpdateRedirectInput) (domain.Redirect, error) {
	current, ok := s.redirects[in.RedirectID]
	if !ok {
		return domain.Redirect{}, apperrors.NotFound("SEO redirect not found")
	}
	if current.Version != in.ExpectedVersion {
		return domain.Redirect{}, apperrors.PreconditionFailed("")
	}
	current.FromPath = in.Draft.FromPath
	current.ToPath = in.Draft.ToPath
	current.MatchType = in.Draft.MatchType
	current.StatusCode = in.Draft.StatusCode
	current.Enabled = in.Draft.Enabled
	current.Version++
	current.UpdatedAt = time.Now().UTC()
	s.redirects[current.ID] = current
	return current, nil
}

func (s *fakeService) DeleteRedirect(_ context.Context, in application.DeleteRedirectInput) error {
	current, ok := s.redirects[in.RedirectID]
	if !ok {
		return apperrors.NotFound("SEO redirect not found")
	}
	if current.Version != in.ExpectedVersion {
		return apperrors.PreconditionFailed("")
	}
	delete(s.redirects, in.RedirectID)
	return nil
}

func (s *fakeService) GetRedirect(_ context.Context, id uuid.UUID) (domain.Redirect, error) {
	redirect, ok := s.redirects[id]
	if !ok {
		return domain.Redirect{}, apperrors.NotFound("SEO redirect not found")
	}
	return redirect, nil
}

func (s *fakeService) ListRedirects(_ context.Context, in application.ListRedirectsInput) (application.ListRedirectsResult, error) {
	result := make([]domain.Redirect, 0, len(s.redirects))
	for _, redirect := range s.redirects {
		result = append(result, redirect)
	}
	return application.ListRedirectsResult{Redirects: result}, nil
}

func (s *fakeService) ResolveRedirect(_ context.Context, rawPath string) (application.ResolvedRedirect, bool, error) {
	if !strings.HasPrefix(rawPath, "/") {
		return application.ResolvedRedirect{}, false, apperrors.Validation(apperrors.Detail{Field: "path", Code: "invalid"})
	}
	return s.resolve, s.resolveFound, nil
}

func (s *fakeService) Sitemap(context.Context) (application.SitemapDocument, error) {
	return s.document, nil
}

func (s *fakeService) Robots() ([]byte, string) {
	return s.robots, s.robotsETag
}
