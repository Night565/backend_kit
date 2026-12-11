package access

import (
	"context"
	"net/http"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/core/httpx"
	"github.com/Night565/backend_kit/core/logger"
	"github.com/Night565/backend_kit/modules/access/internal/application"
	"github.com/Night565/backend_kit/modules/auth"
)

func (m *Module) Require(permission string) func(http.Handler) http.Handler {
	return m.require(permission, auth.IdentityFromContext)
}

func (m *Module) require(permission string, resolve func(context.Context) (auth.Identity, bool)) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			current, ok := resolve(r.Context())
			if !ok {
				httpx.WriteError(w, r, apperrors.Unauthorized("Authentication required"))
				return
			}

			ctx := application.WithCache(r.Context())
			allowed, err := m.service.Can(ctx, string(current.Role), permission)
			if err != nil {
				httpx.WriteError(w, r, err)
				return
			}
			if !allowed {
				logger.FromContext(ctx).Warn("access denied",
					"user_id", current.UserID.String(),
					"permission", permission,
				)
				httpx.WriteError(w, r, apperrors.Forbidden("Access denied"))
				return
			}

			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}
