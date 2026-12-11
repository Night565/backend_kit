package httpapi

import (
	"context"
	"time"

	"github.com/Night565/backend_kit/modules/access/internal/application"
	"github.com/Night565/backend_kit/modules/auth"
)

type Service interface {
	Can(ctx context.Context, role, permission string) (bool, error)
	Rights(ctx context.Context, role string) (application.Rights, error)
	PermissionSet(ctx context.Context) (application.PermissionSet, error)
	UpdateUserPermissions(ctx context.Context, in application.UpdatePermissionsInput) (application.PermissionSet, error)
}

type IdentityFunc func(context.Context) (auth.Identity, bool)

type Config struct {
	Service      Service
	Identity     IdentityFunc
	CSRF         CSRFConfig
	MaxBodyBytes int64
}

type CSRFConfig struct {
	Disable    bool
	CookieName string
	HeaderName string
	Domain     string
	Secure     bool
	MaxAge     time.Duration
}

var _ Service = (*application.Service)(nil)
