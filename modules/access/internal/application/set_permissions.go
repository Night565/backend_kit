package application

import (
	"context"
	stderrors "errors"

	"github.com/google/uuid"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/modules/access/internal/application/ports"
	"github.com/Night565/backend_kit/modules/access/internal/domain"
)

type SetRolePermissionsInput struct {
	Role        string
	Permissions []string
}

func (s *Service) SetRolePermissions(ctx context.Context, in SetRolePermissionsInput) (PermissionSet, error) {
	role := domain.NormalizeRole(in.Role)
	if role == "" {
		return PermissionSet{}, apperrors.Validation(apperrors.Detail{Field: "role", Code: "oneof"})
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
		info, err := store.Permissions().LockRole(ctx, role)
		if err != nil {
			return portError(err)
		}

		current, err := store.Permissions().Permissions(ctx, role)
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

		if err := store.Permissions().Replace(ctx, role, permissions); err != nil {
			return apperrors.Internal(err)
		}
		version, err := store.Permissions().BumpVersion(ctx, role, now)
		if err != nil {
			return apperrors.Internal(err)
		}

		result = PermissionSet{
			Role:        role,
			Version:     version,
			Permissions: permissions,
			UpdatedAt:   now,
		}
		return nil
	})
	if err != nil {
		if stderrors.Is(err, ports.ErrNotFound) {
			return PermissionSet{}, apperrors.NotFound("Role not found")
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
			ActorID: uuid.Nil,
			Added:   domain.PermissionStrings(added),
			Removed: domain.PermissionStrings(removed),
			Version: result.Version,
		})
	}

	return result, nil
}

func portError(err error) error {
	if stderrors.Is(err, ports.ErrNotFound) {
		return err
	}
	return apperrors.Internal(err)
}
