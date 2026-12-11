package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/core/logger"
	"github.com/Night565/backend_kit/modules/access/internal/application"
	"github.com/Night565/backend_kit/modules/access/internal/domain"
	"github.com/Night565/backend_kit/modules/auth"
)

type fakeService struct {
	rights  application.Rights
	set     application.PermissionSet
	updated application.PermissionSet
	setErr  error
	updErr  error
	last    application.UpdatePermissionsInput
}

func (s *fakeService) Can(context.Context, string, string) (bool, error) {
	return true, nil
}

func (s *fakeService) Rights(context.Context, string) (application.Rights, error) {
	return s.rights, s.setErr
}

func (s *fakeService) PermissionSet(context.Context) (application.PermissionSet, error) {
	return s.set, s.setErr
}

func (s *fakeService) UpdateUserPermissions(_ context.Context, in application.UpdatePermissionsInput) (application.PermissionSet, error) {
	s.last = in
	return s.updated, s.updErr
}

func TestNewValidatesConfig(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*Config)
	}{
		{name: "missing service", mutate: func(cfg *Config) { cfg.Service = nil }},
		{name: "zero body limit", mutate: func(cfg *Config) { cfg.MaxBodyBytes = 0 }},
		{name: "invalid cookie", mutate: func(cfg *Config) { cfg.CSRF = CSRFConfig{CookieName: "bad name"} }},
		{name: "negative max age", mutate: func(cfg *Config) { cfg.CSRF = CSRFConfig{MaxAge: -1} }},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			cfg := baseConfig()
			test.mutate(&cfg)
			if _, err := New(cfg); err == nil {
				t.Fatal("expected a configuration error")
			}
		})
	}
}

func TestMe(t *testing.T) {
	service := &fakeService{rights: application.Rights{Permissions: []domain.Permission{"content.article.read"}}}
	handler := newHandler(t, service, adminIdentity())

	recorder := request(handler, http.MethodGet, "/me", "", nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	var response struct {
		Data rightsResponse `json:"data"`
	}
	decode(t, recorder, &response)
	if response.Data.Superuser {
		t.Fatal("superuser = true, want false")
	}
	if len(response.Data.Permissions) != 1 || response.Data.Permissions[0] != "content.article.read" {
		t.Fatalf("permissions = %v", response.Data.Permissions)
	}
	if got := recorder.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("cache control = %q", got)
	}
}

func TestMeAnonymous(t *testing.T) {
	handler := newHandler(t, &fakeService{}, nil)

	recorder := request(handler, http.MethodGet, "/me", "", nil)
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", recorder.Code)
	}
}

func TestPermissionsRequiresAdmin(t *testing.T) {
	handler := newHandler(t, &fakeService{}, userIdentity())

	recorder := request(handler, http.MethodGet, "/permissions", "", nil)
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", recorder.Code)
	}
}

func TestPermissionsSetsETag(t *testing.T) {
	service := &fakeService{set: application.PermissionSet{
		Role:        domain.RoleUser,
		Version:     3,
		Permissions: []domain.Permission{"content.article.read"},
	}}
	handler := newHandler(t, service, adminIdentity())

	recorder := request(handler, http.MethodGet, "/permissions", "", nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	if got := recorder.Header().Get("ETag"); got != `"3"` {
		t.Fatalf("etag = %q", got)
	}
}

func TestUpdatePermissionsRequiresIfMatch(t *testing.T) {
	handler := newHandler(t, &fakeService{}, adminIdentity())

	recorder := request(handler, http.MethodPut, "/permissions", `{"permissions":[]}`, nil)
	if recorder.Code != http.StatusPreconditionFailed {
		t.Fatalf("status = %d, want 412", recorder.Code)
	}
}

func TestUpdatePermissionsRejectsStaleETag(t *testing.T) {
	service := &fakeService{set: application.PermissionSet{Role: domain.RoleUser, Version: 3}}
	handler := newHandler(t, service, adminIdentity())

	recorder := request(handler, http.MethodPut, "/permissions", `{"permissions":[]}`, map[string]string{
		"If-Match": `"2"`,
	})
	if recorder.Code != http.StatusPreconditionFailed {
		t.Fatalf("status = %d, want 412", recorder.Code)
	}
}

func TestUpdatePermissions(t *testing.T) {
	service := &fakeService{
		set: application.PermissionSet{Role: domain.RoleUser, Version: 3},
		updated: application.PermissionSet{
			Role:        domain.RoleUser,
			Version:     4,
			Permissions: []domain.Permission{"content.article.read"},
		},
	}
	identity := adminIdentity()
	handler := newHandler(t, service, identity)

	recorder := request(handler, http.MethodPut, "/permissions", `{"permissions":["content.article.read"]}`, map[string]string{
		"If-Match": `"3"`,
	})
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	if got := recorder.Header().Get("ETag"); got != `"4"` {
		t.Fatalf("etag = %q", got)
	}
	if service.last.ExpectedVersion != 3 {
		t.Fatalf("expected version = %d, want 3", service.last.ExpectedVersion)
	}
	if service.last.ActorID != identity.UserID {
		t.Fatalf("actor = %s, want %s", service.last.ActorID, identity.UserID)
	}
	if len(service.last.Permissions) != 1 || service.last.Permissions[0] != "content.article.read" {
		t.Fatalf("permissions = %v", service.last.Permissions)
	}
}

func TestUpdatePermissionsRejectsMissingBody(t *testing.T) {
	service := &fakeService{set: application.PermissionSet{Role: domain.RoleUser, Version: 3}}
	handler := newHandler(t, service, adminIdentity())

	recorder := request(handler, http.MethodPut, "/permissions", `{}`, map[string]string{
		"If-Match": `"3"`,
	})
	if recorder.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422", recorder.Code)
	}
}

func TestUpdatePermissionsRejectsTooMany(t *testing.T) {
	service := &fakeService{set: application.PermissionSet{Role: domain.RoleUser, Version: 3}}
	handler := newHandler(t, service, adminIdentity())

	permissions := make([]string, 201)
	for i := range permissions {
		permissions[i] = fmt.Sprintf("content.item%d.read", i)
	}
	body, err := json.Marshal(map[string]any{"permissions": permissions})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	recorder := request(handler, http.MethodPut, "/permissions", string(body), map[string]string{
		"If-Match": `"3"`,
	})
	if recorder.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422", recorder.Code)
	}
}

func TestUpdatePermissionsReturnsServiceError(t *testing.T) {
	service := &fakeService{
		set:    application.PermissionSet{Role: domain.RoleUser, Version: 3},
		updErr: apperrors.Validation(apperrors.Detail{Field: "permissions", Code: "invalid"}),
	}
	handler := newHandler(t, service, adminIdentity())

	recorder := request(handler, http.MethodPut, "/permissions", `{"permissions":["admin"]}`, map[string]string{
		"If-Match": `"3"`,
	})
	if recorder.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422", recorder.Code)
	}
}

func TestUpdatePermissionsRequiresCSRF(t *testing.T) {
	service := &fakeService{
		set:     application.PermissionSet{Role: domain.RoleUser, Version: 3},
		updated: application.PermissionSet{Role: domain.RoleUser, Version: 4},
	}
	identity := adminIdentity()
	handler, err := New(Config{
		Service:      service,
		Identity:     staticIdentity(identity),
		MaxBodyBytes: 64 << 10,
		CSRF:         CSRFConfig{CookieName: "csrf_token", HeaderName: "X-CSRF-Token"},
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	csrfRecorder := request(handler, http.MethodGet, "/permissions", "", nil)
	if csrfRecorder.Code != http.StatusOK {
		t.Fatalf("csrf bootstrap status = %d", csrfRecorder.Code)
	}
	csrf := cookie(t, csrfRecorder, "csrf_token")

	recorder := requestWithCookie(handler, http.MethodPut, "/permissions", `{"permissions":[]}`, map[string]string{
		"If-Match": `"3"`,
	}, nil)
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status without header = %d, want 403", recorder.Code)
	}

	recorder = requestWithCookie(handler, http.MethodPut, "/permissions", `{"permissions":[]}`, map[string]string{
		"If-Match":     `"3"`,
		"X-CSRF-Token": csrf.Value,
	}, csrf)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status with header = %d, body = %s", recorder.Code, recorder.Body.String())
	}
}

func baseConfig() Config {
	return Config{
		Service:      &fakeService{},
		MaxBodyBytes: 64 << 10,
		CSRF:         CSRFConfig{Disable: true},
	}
}

func newHandler(t *testing.T, service Service, identity *auth.Identity) *Handler {
	t.Helper()

	cfg := baseConfig()
	cfg.Service = service
	cfg.Identity = staticIdentity(identity)
	handler, err := New(cfg)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	return handler
}

func staticIdentity(identity *auth.Identity) IdentityFunc {
	return func(context.Context) (auth.Identity, bool) {
		if identity == nil {
			return auth.Identity{}, false
		}
		return *identity, true
	}
}

func adminIdentity() *auth.Identity {
	return &auth.Identity{UserID: uuid.New(), Role: auth.RoleAdmin}
}

func userIdentity() *auth.Identity {
	return &auth.Identity{UserID: uuid.New(), Role: auth.RoleUser}
}

func request(handler http.Handler, method, path, body string, headers map[string]string) *httptest.ResponseRecorder {
	return requestWithCookie(handler, method, path, body, headers, nil)
}

func requestWithCookie(handler http.Handler, method, path, body string, headers map[string]string, cookie *http.Cookie) *httptest.ResponseRecorder {
	var reader *strings.Reader
	if body == "" {
		reader = strings.NewReader("")
	} else {
		reader = strings.NewReader(body)
	}

	req := httptest.NewRequest(method, path, reader)
	req = req.WithContext(logger.WithLogger(req.Context(), logger.Nop()))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, req)
	return recorder
}

func cookie(t *testing.T, recorder *httptest.ResponseRecorder, name string) *http.Cookie {
	t.Helper()

	for _, value := range recorder.Result().Cookies() {
		if value.Name == name {
			return value
		}
	}
	t.Fatalf("cookie %q is missing", name)
	return nil
}

func decode(t *testing.T, recorder *httptest.ResponseRecorder, dst any) {
	t.Helper()

	if err := json.NewDecoder(recorder.Body).Decode(dst); err != nil {
		t.Fatalf("decode response: %v", err)
	}
}
