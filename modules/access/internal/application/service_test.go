package application

import (
	"context"
	stderrors "errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/core/clock"
	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/modules/access/internal/application/ports"
	"github.com/Night565/backend_kit/modules/access/internal/domain"
)

func TestNewRequiresStore(t *testing.T) {
	if _, err := New(Config{}); err == nil {
		t.Fatal("expected an error for missing store")
	}
}

func TestCanAdmin(t *testing.T) {
	service := newService(t, newFakeStore())

	allowed, err := service.Can(context.Background(), domain.RoleAdmin, "content.article.read")
	if err != nil {
		t.Fatalf("Can() error = %v", err)
	}
	if !allowed {
		t.Fatal("admin must be allowed")
	}
}

func TestCanUser(t *testing.T) {
	store := newFakeStore()
	store.permissions = []domain.Permission{"content.article.read"}
	service := newService(t, store)

	allowed, err := service.Can(context.Background(), domain.RoleUser, "content.article.read")
	if err != nil {
		t.Fatalf("Can() error = %v", err)
	}
	if !allowed {
		t.Fatal("user must be allowed")
	}

	allowed, err = service.Can(context.Background(), domain.RoleUser, "content.article.update")
	if err != nil {
		t.Fatalf("Can() error = %v", err)
	}
	if allowed {
		t.Fatal("user must be denied")
	}
}

func TestCanUnknownRole(t *testing.T) {
	service := newService(t, newFakeStore())

	allowed, err := service.Can(context.Background(), "editor", "content.article.read")
	if err != nil {
		t.Fatalf("Can() error = %v", err)
	}
	if allowed {
		t.Fatal("unknown role must be denied")
	}
}

func TestCanRejectsInvalidPermission(t *testing.T) {
	service := newService(t, newFakeStore())

	_, err := service.Can(context.Background(), domain.RoleUser, "admin")
	if !apperrors.IsCode(err, apperrors.CodeInternal) {
		t.Fatalf("error = %v, want internal", err)
	}
}

func TestRightsAreCachedPerContext(t *testing.T) {
	store := newFakeStore()
	store.permissions = []domain.Permission{"content.article.read"}
	service := newService(t, store)
	ctx := WithCache(context.Background())

	for i := 0; i < 3; i++ {
		rights, err := service.Rights(ctx, domain.RoleUser)
		if err != nil {
			t.Fatalf("Rights() error = %v", err)
		}
		if len(rights.Permissions) != 1 {
			t.Fatalf("permissions = %v", rights.Permissions)
		}
	}
	if store.queries != 1 {
		t.Fatalf("queries = %d, want 1", store.queries)
	}
}

func TestUpdatePermissionsRejectsStaleVersion(t *testing.T) {
	service := newService(t, newFakeStore())

	_, err := service.UpdateUserPermissions(context.Background(), UpdatePermissionsInput{
		ExpectedVersion: 2,
		Permissions:     []string{"content.article.read"},
	})
	if !apperrors.IsCode(err, apperrors.CodePreconditionFailed) {
		t.Fatalf("error = %v, want precondition failed", err)
	}
}

func TestUpdatePermissionsRequiresVersion(t *testing.T) {
	service := newService(t, newFakeStore())

	_, err := service.UpdateUserPermissions(context.Background(), UpdatePermissionsInput{
		Permissions: []string{"content.article.read"},
	})
	if !apperrors.IsCode(err, apperrors.CodePreconditionFailed) {
		t.Fatalf("error = %v, want precondition failed", err)
	}
}

func TestUpdatePermissionsReplacesAndAudits(t *testing.T) {
	store := newFakeStore()
	store.permissions = []domain.Permission{"content.article.read", "media.asset.upload"}
	auditor := &fakeAuditor{}
	actor := uuid.New()
	service := newServiceWithAuditor(t, store, auditor)

	result, err := service.UpdateUserPermissions(context.Background(), UpdatePermissionsInput{
		ActorID:         actor,
		ExpectedVersion: 1,
		Permissions:     []string{"content.article.update", "media.asset.upload"},
	})
	if err != nil {
		t.Fatalf("UpdateUserPermissions() error = %v", err)
	}
	if result.Version != 2 {
		t.Fatalf("version = %d, want 2", result.Version)
	}
	if len(result.Permissions) != 2 || result.Permissions[0] != "content.article.update" {
		t.Fatalf("permissions = %v", result.Permissions)
	}

	events := auditor.recorded()
	if len(events) != 1 {
		t.Fatalf("audit events = %d, want 1", len(events))
	}
	if events[0].ActorID != actor {
		t.Fatalf("actor = %s, want %s", events[0].ActorID, actor)
	}
	if len(events[0].Added) != 1 || events[0].Added[0] != "content.article.update" {
		t.Fatalf("added = %v", events[0].Added)
	}
	if len(events[0].Removed) != 1 || events[0].Removed[0] != "content.article.read" {
		t.Fatalf("removed = %v", events[0].Removed)
	}
}

func TestUpdatePermissionsNoChangeDoesNotBumpVersion(t *testing.T) {
	store := newFakeStore()
	store.permissions = []domain.Permission{"content.article.read"}
	auditor := &fakeAuditor{}
	service := newServiceWithAuditor(t, store, auditor)

	result, err := service.UpdateUserPermissions(context.Background(), UpdatePermissionsInput{
		ExpectedVersion: 1,
		Permissions:     []string{"content.article.read"},
	})
	if err != nil {
		t.Fatalf("UpdateUserPermissions() error = %v", err)
	}
	if result.Version != 1 {
		t.Fatalf("version = %d, want 1", result.Version)
	}
	if len(auditor.recorded()) != 0 {
		t.Fatal("unchanged permissions must not be audited")
	}
}

func TestUpdatePermissionsValidatesInput(t *testing.T) {
	service := newService(t, newFakeStore())

	tests := []struct {
		name        string
		permissions []string
		code        string
	}{
		{name: "invalid", permissions: []string{"admin"}, code: "invalid"},
		{name: "duplicate", permissions: []string{"content.article.read", "content.article.read"}, code: "duplicate"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := service.UpdateUserPermissions(context.Background(), UpdatePermissionsInput{
				ExpectedVersion: 1,
				Permissions:     test.permissions,
			})
			appErr, ok := apperrors.From(err)
			if !ok {
				t.Fatalf("error = %v, want application error", err)
			}
			if appErr.Code != apperrors.CodeValidation {
				t.Fatalf("code = %s, want validation", appErr.Code)
			}
			if len(appErr.Details) != 1 || appErr.Details[0].Code != test.code {
				t.Fatalf("details = %+v", appErr.Details)
			}
		})
	}
}

func TestUpdatePermissionsReturnsStoreError(t *testing.T) {
	store := newFakeStore()
	store.txErr = stderrors.New("database is down")
	service := newService(t, store)

	_, err := service.UpdateUserPermissions(context.Background(), UpdatePermissionsInput{
		ExpectedVersion: 1,
		Permissions:     []string{"content.article.read"},
	})
	if !apperrors.IsCode(err, apperrors.CodeInternal) {
		t.Fatalf("error = %v, want internal", err)
	}
}

func TestRightsReturnsStoreError(t *testing.T) {
	store := newFakeStore()
	store.fail = stderrors.New("database is down")
	service := newService(t, store)

	_, err := service.Rights(context.Background(), domain.RoleUser)
	if !apperrors.IsCode(err, apperrors.CodeInternal) {
		t.Fatalf("error = %v, want internal", err)
	}
}

func newService(t *testing.T, store ports.Store) *Service {
	t.Helper()
	return newServiceWithAuditor(t, store, nil)
}

func newServiceWithAuditor(t *testing.T, store ports.Store, auditor ports.Auditor) *Service {
	t.Helper()

	service, err := New(Config{
		Store:   store,
		Clock:   clock.NewFake(time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)),
		Auditor: auditor,
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	return service
}
