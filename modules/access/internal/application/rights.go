package application

import (
	"context"
	"slices"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/modules/access/internal/domain"
)

func (s *Service) Can(ctx context.Context, rawRole, rawPermission string) (bool, error) {
	permission, err := domain.NewPermission(rawPermission)
	if err != nil {
		return false, apperrors.Internal(err)
	}

	rights, err := s.Rights(ctx, rawRole)
	if err != nil {
		return false, err
	}
	if rights.Superuser {
		return true, nil
	}
	return slices.Contains(rights.Permissions, permission), nil
}

func (s *Service) Rights(ctx context.Context, rawRole string) (Rights, error) {
	role := domain.NormalizeRole(rawRole)
	if role == "" {
		return Rights{}, nil
	}

	if cache := cacheFrom(ctx); cache != nil {
		if rights, ok := cache.get(role); ok {
			return rights, nil
		}
	}

	rights, err := s.loadRights(ctx, role)
	if err != nil {
		return Rights{}, err
	}
	if cache := cacheFrom(ctx); cache != nil {
		cache.put(role, rights)
	}
	return rights, nil
}

func (s *Service) loadRights(ctx context.Context, role string) (Rights, error) {
	if role == domain.RoleAdmin {
		return Rights{Superuser: true}, nil
	}

	permissions, err := s.store.Permissions().Permissions(ctx, role)
	if err != nil {
		return Rights{}, apperrors.Internal(err)
	}
	return Rights{Permissions: permissions}, nil
}

func (s *Service) PermissionSet(ctx context.Context) (PermissionSet, error) {
	info, permissions, err := s.store.Permissions().RolePermissions(ctx, domain.RoleUser)
	if err != nil {
		return PermissionSet{}, apperrors.Internal(err)
	}

	return PermissionSet{
		Role:        info.Name,
		Version:     info.Version,
		Permissions: permissions,
		UpdatedAt:   info.UpdatedAt,
	}, nil
}
