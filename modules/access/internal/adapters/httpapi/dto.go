package httpapi

import (
	"time"

	"github.com/Night565/backend_kit/modules/access/internal/application"
	"github.com/Night565/backend_kit/modules/access/internal/domain"
)

type rightsResponse struct {
	Superuser   bool     `json:"superuser"`
	Permissions []string `json:"permissions"`
}

type permissionSetResponse struct {
	Role        string    `json:"role"`
	Version     int64     `json:"version"`
	Permissions []string  `json:"permissions"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type updatePermissionsRequest struct {
	Permissions *[]string `json:"permissions"`
}

func rightsToResponse(rights application.Rights) rightsResponse {
	return rightsResponse{
		Superuser:   rights.Superuser,
		Permissions: permissionStrings(rights.Permissions),
	}
}

func permissionSetToResponse(set application.PermissionSet) permissionSetResponse {
	return permissionSetResponse{
		Role:        set.Role,
		Version:     set.Version,
		Permissions: permissionStrings(set.Permissions),
		UpdatedAt:   set.UpdatedAt,
	}
}

func permissionStrings(permissions []domain.Permission) []string {
	return domain.PermissionStrings(permissions)
}
