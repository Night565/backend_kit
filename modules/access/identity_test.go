package access

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/core/logger"
	"github.com/Night565/backend_kit/modules/access/internal/application"
	"github.com/Night565/backend_kit/modules/access/internal/domain"
	"github.com/Night565/backend_kit/modules/auth"
)

type fakeAuthorizer struct {
	allowed bool
	err     error
	rights  application.Rights
	calls   int
}

func (f *fakeAuthorizer) Can(context.Context, string, string) (bool, error) {
	f.calls++
	return f.allowed, f.err
}

func (f *fakeAuthorizer) Rights(context.Context, string) (application.Rights, error) {
	f.calls++
	return f.rights, f.err
}

func (f *fakeAuthorizer) SetRolePermissions(context.Context, application.SetRolePermissionsInput) (application.PermissionSet, error) {
	f.calls++
	return application.PermissionSet{}, f.err
}

func TestRequireAnonymous(t *testing.T) {
	module := &Module{service: &fakeAuthorizer{allowed: true}}
	handler := module.require("content.article.read", staticAuth(nil))(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Fatal("next handler must not be called")
	}))

	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req = req.WithContext(logger.WithLogger(req.Context(), logger.Nop()))
	handler.ServeHTTP(recorder, req)
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", recorder.Code)
	}
}

func TestRequireDenied(t *testing.T) {
	module := &Module{service: &fakeAuthorizer{allowed: false}}
	handler := module.require("content.article.read", staticAuth(userIdentity()))(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Fatal("next handler must not be called")
	}))

	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req = req.WithContext(logger.WithLogger(req.Context(), logger.Nop()))
	handler.ServeHTTP(recorder, req)
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", recorder.Code)
	}
}

func TestRequireAllowed(t *testing.T) {
	module := &Module{service: &fakeAuthorizer{allowed: true}}
	called := false
	handler := module.require("content.article.read", staticAuth(userIdentity()))(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusNoContent)
	}))

	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req = req.WithContext(logger.WithLogger(req.Context(), logger.Nop()))
	handler.ServeHTTP(recorder, req)
	if !called {
		t.Fatal("next handler was not called")
	}
	if recorder.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204", recorder.Code)
	}
}

func TestRequireStoreError(t *testing.T) {
	module := &Module{service: &fakeAuthorizer{err: apperrors.Internal(context.Canceled)}}
	handler := module.require("content.article.read", staticAuth(userIdentity()))(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Fatal("next handler must not be called")
	}))

	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req = req.WithContext(logger.WithLogger(req.Context(), logger.Nop()))
	handler.ServeHTTP(recorder, req)
	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", recorder.Code)
	}
}

func TestCanAndRights(t *testing.T) {
	authorizer := &fakeAuthorizer{
		allowed: true,
		rights: application.Rights{
			Permissions: []domain.Permission{"content.article.read"},
		},
	}
	module := &Module{service: authorizer}
	identity := auth.Identity{UserID: uuid.New(), Role: auth.RoleUser}

	allowed, err := module.Can(context.Background(), identity, "content.article.read")
	if err != nil {
		t.Fatalf("Can() error = %v", err)
	}
	if !allowed {
		t.Fatal("Can() = false, want true")
	}

	rights, err := module.Rights(context.Background(), identity)
	if err != nil {
		t.Fatalf("Rights() error = %v", err)
	}
	if rights.Superuser || len(rights.Permissions) != 1 {
		t.Fatalf("rights = %+v", rights)
	}
}

func userIdentity() *auth.Identity {
	return &auth.Identity{UserID: uuid.New(), Role: auth.RoleUser}
}

func staticAuth(identity *auth.Identity) func(context.Context) (auth.Identity, bool) {
	return func(context.Context) (auth.Identity, bool) {
		if identity == nil {
			return auth.Identity{}, false
		}
		return *identity, true
	}
}
