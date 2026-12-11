package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/Night565/backend_kit/core/database"
	"github.com/Night565/backend_kit/modules/access/internal/application/ports"
	"github.com/Night565/backend_kit/modules/access/internal/domain"
)

type permissionRepository struct {
	db database.DBTX
}

func (r *permissionRepository) RolePermissions(ctx context.Context, name string) (domain.RoleInfo, []domain.Permission, error) {
	row := r.db.QueryRow(ctx, `
		SELECT r.name, r.version, r.updated_at,
		       COALESCE(
		           array_agg(p.permission ORDER BY p.permission) FILTER (WHERE p.permission IS NOT NULL),
		           ARRAY[]::text[]
		       )
		FROM access_roles r
		LEFT JOIN access_role_permissions p ON p.role = r.name
		WHERE r.name = $1
		GROUP BY r.name, r.version, r.updated_at`, name)

	var (
		info     domain.RoleInfo
		rawPerms []string
	)
	if err := row.Scan(&info.Name, &info.Version, &info.UpdatedAt, &rawPerms); err != nil {
		if database.IsNotFound(err) {
			return domain.RoleInfo{}, nil, ports.ErrNotFound
		}
		return domain.RoleInfo{}, nil, fmt.Errorf("postgres: read access role permissions: %w", err)
	}

	permissions := make([]domain.Permission, 0, len(rawPerms))
	for _, raw := range rawPerms {
		permissions = append(permissions, domain.Permission(raw))
	}
	return info, permissions, nil
}

func (r *permissionRepository) LockRole(ctx context.Context, name string) (domain.RoleInfo, error) {
	row := r.db.QueryRow(ctx, `
		SELECT name, version, updated_at
		FROM access_roles
		WHERE name = $1
		FOR UPDATE`, name)

	var info domain.RoleInfo
	if err := row.Scan(&info.Name, &info.Version, &info.UpdatedAt); err != nil {
		if database.IsNotFound(err) {
			return domain.RoleInfo{}, ports.ErrNotFound
		}
		return domain.RoleInfo{}, fmt.Errorf("postgres: lock access role: %w", err)
	}
	return info, nil
}

func (r *permissionRepository) Permissions(ctx context.Context, role string) ([]domain.Permission, error) {
	rows, err := r.db.Query(ctx, `
		SELECT permission
		FROM access_role_permissions
		WHERE role = $1
		ORDER BY permission`, role)
	if err != nil {
		return nil, fmt.Errorf("postgres: list role permissions: %w", err)
	}
	defer rows.Close()

	permissions := make([]domain.Permission, 0, 16)
	for rows.Next() {
		var permission string
		if err := rows.Scan(&permission); err != nil {
			return nil, fmt.Errorf("postgres: scan role permission: %w", err)
		}
		permissions = append(permissions, domain.Permission(permission))
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres: iterate role permissions: %w", err)
	}
	return permissions, nil
}

func (r *permissionRepository) Replace(ctx context.Context, role string, permissions []domain.Permission) error {
	if _, err := r.db.Exec(ctx, `DELETE FROM access_role_permissions WHERE role = $1`, role); err != nil {
		return fmt.Errorf("postgres: clear role permissions: %w", err)
	}
	if len(permissions) == 0 {
		return nil
	}

	values := make([]string, 0, len(permissions))
	for _, permission := range permissions {
		values = append(values, permission.String())
	}
	if _, err := r.db.Exec(ctx, `
		INSERT INTO access_role_permissions (role, permission)
		SELECT $1, unnest($2::text[])`, role, values); err != nil {
		return fmt.Errorf("postgres: insert role permissions: %w", err)
	}
	return nil
}

func (r *permissionRepository) BumpVersion(ctx context.Context, role string, at time.Time) (int64, error) {
	var version int64
	err := r.db.QueryRow(ctx, `
		UPDATE access_roles
		SET version = version + 1, updated_at = $2
		WHERE name = $1
		RETURNING version`, role, at).Scan(&version)
	if err != nil {
		if database.IsNotFound(err) {
			return 0, ports.ErrNotFound
		}
		return 0, fmt.Errorf("postgres: bump access role version: %w", err)
	}
	return version, nil
}
