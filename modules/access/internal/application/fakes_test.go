package application

import (
	"context"
	"sync"
	"time"

	"github.com/Night565/backend_kit/modules/access/internal/application/ports"
	"github.com/Night565/backend_kit/modules/access/internal/domain"
)

type fakeStore struct {
	mu          sync.Mutex
	info        domain.RoleInfo
	permissions []domain.Permission
	queries     int
	fail        error
	txErr       error
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		info: domain.RoleInfo{
			Name:      domain.RoleUser,
			Version:   1,
			UpdatedAt: time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC),
		},
	}
}

func (s *fakeStore) Permissions() ports.PermissionRepository {
	return fakeRepository{store: s}
}

func (s *fakeStore) InTx(ctx context.Context, fn func(context.Context, ports.Store) error) error {
	if s.txErr != nil {
		return s.txErr
	}
	return fn(ctx, s)
}

type fakeRepository struct {
	store *fakeStore
}

func (r fakeRepository) RolePermissions(context.Context, string) (domain.RoleInfo, []domain.Permission, error) {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()

	r.store.queries++
	if r.store.fail != nil {
		return domain.RoleInfo{}, nil, r.store.fail
	}
	return r.store.info, clonePermissions(r.store.permissions), nil
}

func (r fakeRepository) LockRole(context.Context, string) (domain.RoleInfo, error) {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()

	if r.store.fail != nil {
		return domain.RoleInfo{}, r.store.fail
	}
	return r.store.info, nil
}

func (r fakeRepository) Permissions(context.Context, string) ([]domain.Permission, error) {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()

	r.store.queries++
	if r.store.fail != nil {
		return nil, r.store.fail
	}
	return clonePermissions(r.store.permissions), nil
}

func (r fakeRepository) Replace(_ context.Context, _ string, permissions []domain.Permission) error {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()

	if r.store.fail != nil {
		return r.store.fail
	}
	r.store.permissions = clonePermissions(permissions)
	return nil
}

func (r fakeRepository) BumpVersion(_ context.Context, _ string, at time.Time) (int64, error) {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()

	if r.store.fail != nil {
		return 0, r.store.fail
	}
	r.store.info.Version++
	r.store.info.UpdatedAt = at
	return r.store.info.Version, nil
}

func clonePermissions(permissions []domain.Permission) []domain.Permission {
	clone := make([]domain.Permission, len(permissions))
	copy(clone, permissions)
	return clone
}

type fakeAuditor struct {
	mu     sync.Mutex
	events []ports.AuditEvent
}

func (a *fakeAuditor) Record(_ context.Context, event ports.AuditEvent) {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.events = append(a.events, event)
}

func (a *fakeAuditor) recorded() []ports.AuditEvent {
	a.mu.Lock()
	defer a.mu.Unlock()

	return append([]ports.AuditEvent(nil), a.events...)
}
