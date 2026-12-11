package ports

import (
	"context"
	stderrors "errors"
	"time"

	"github.com/Night565/backend_kit/modules/access/internal/domain"
)

var (
	ErrNotFound = stderrors.New("not found")
	ErrConflict = stderrors.New("conflict")
)

type PermissionRepository interface {
	RolePermissions(ctx context.Context, name string) (domain.RoleInfo, []domain.Permission, error)
	LockRole(ctx context.Context, name string) (domain.RoleInfo, error)
	Permissions(ctx context.Context, role string) ([]domain.Permission, error)
	Replace(ctx context.Context, role string, permissions []domain.Permission) error
	BumpVersion(ctx context.Context, role string, at time.Time) (int64, error)
}

type Store interface {
	Permissions() PermissionRepository
	InTx(ctx context.Context, fn func(ctx context.Context, store Store) error) error
}
