package access

import (
	"context"

	"github.com/Night565/backend_kit/modules/access/internal/application"
	"github.com/Night565/backend_kit/modules/access/internal/domain"
	"github.com/Night565/backend_kit/modules/auth"
)

type Rights struct {
	Superuser   bool
	Permissions []string
}

func (m *Module) Can(ctx context.Context, identity auth.Identity, permission string) (bool, error) {
	return m.service.Can(ctx, string(identity.Role), permission)
}

func (m *Module) Rights(ctx context.Context, identity auth.Identity) (Rights, error) {
	rights, err := m.service.Rights(ctx, string(identity.Role))
	if err != nil {
		return Rights{}, err
	}
	return Rights{
		Superuser:   rights.Superuser,
		Permissions: domain.PermissionStrings(rights.Permissions),
	}, nil
}

func (m *Module) SetRolePermissions(ctx context.Context, role string, permissions []string) (Rights, error) {
	result, err := m.service.SetRolePermissions(ctx, application.SetRolePermissionsInput{
		Role:        role,
		Permissions: permissions,
	})
	if err != nil {
		return Rights{}, err
	}
	return Rights{
		Superuser:   result.Role == domain.RoleAdmin,
		Permissions: domain.PermissionStrings(result.Permissions),
	}, nil
}
