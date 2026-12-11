package application

import (
	"context"
	stderrors "errors"

	"github.com/google/uuid"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/modules/access/internal/application/ports"
	"github.com/Night565/backend_kit/modules/access/internal/domain"
)

type UpdatePermissionsInput struct {
	ActorID         uuid.UUID
	ExpectedVersion int64
	Permissions     []string
}

func (s *Service) UpdateUserPermissions(ctx context.Context, in UpdatePermissionsInput) (PermissionSet, error) {
	if in.ExpectedVersion <= 0 {
		return PermissionSet{}, apperrors.PreconditionFailed("If-Match header is required")
	}

	permissions, err := domain.ParsePermissions(in.Permissions)
	if err != nil {
		return PermissionSet{}, permissionValidation(err)
	}

	now := s.clock.Now()
	var (
		result  PermissionSet
		added   []domain.Permission
		removed []domain.Permission
	)

	err = s.store.InTx(ctx, func(ctx context.Context, store ports.Store) error {
		info, err := store.Permissions().LockRole(ctx, domain.RoleUser)
		if err != nil {
			return apperrors.Internal(err)
		}
		if info.Version != in.ExpectedVersion {
			return ports.ErrConflict
		}

		current, err := store.Permissions().Permissions(ctx, domain.RoleUser)
		if err != nil {
			return apperrors.Internal(err)
		}

		added, removed = diffPermissions(current, permissions)
		if len(added) == 0 && len(removed) == 0 {
			result = PermissionSet{
				Role:        info.Name,
				Version:     info.Version,
				Permissions: current,
				UpdatedAt:   info.UpdatedAt,
			}
			return nil
		}

		if err := store.Permissions().Replace(ctx, domain.RoleUser, permissions); err != nil {
			return apperrors.Internal(err)
		}
		version, err := store.Permissions().BumpVersion(ctx, domain.RoleUser, now)
		if err != nil {
			return apperrors.Internal(err)
		}

		result = PermissionSet{
			Role:        info.Name,
			Version:     version,
			Permissions: permissions,
			UpdatedAt:   now,
		}
		return nil
	})
	if err != nil {
		if stderrors.Is(err, ports.ErrConflict) {
			return PermissionSet{}, apperrors.PreconditionFailed("")
		}
		if appErr, ok := apperrors.From(err); ok {
			return PermissionSet{}, appErr
		}
		return PermissionSet{}, apperrors.Internal(err)
	}

	if len(added) > 0 || len(removed) > 0 {
		s.auditor.Record(ctx, ports.AuditEvent{
			Action:  ports.ActionPermissionsUpdated,
			Outcome: ports.AuditOutcomeSuccess,
			ActorID: in.ActorID,
			Added:   domain.PermissionStrings(added),
			Removed: domain.PermissionStrings(removed),
			Version: result.Version,
		})
	}

	return result, nil
}

func diffPermissions(current, next []domain.Permission) (added, removed []domain.Permission) {
	currentSet := make(map[domain.Permission]struct{}, len(current))
	for _, permission := range current {
		currentSet[permission] = struct{}{}
	}
	nextSet := make(map[domain.Permission]struct{}, len(next))
	for _, permission := range next {
		nextSet[permission] = struct{}{}
	}

	for _, permission := range next {
		if _, ok := currentSet[permission]; !ok {
			added = append(added, permission)
		}
	}
	for _, permission := range current {
		if _, ok := nextSet[permission]; !ok {
			removed = append(removed, permission)
		}
	}
	return added, removed
}
