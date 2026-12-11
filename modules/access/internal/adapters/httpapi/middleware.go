package httpapi

import (
	"net/http"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/core/httpx"
	"github.com/Night565/backend_kit/core/logger"
	"github.com/Night565/backend_kit/modules/auth"
)

func (h *Handler) noStore(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Pragma", "no-cache")
		next.ServeHTTP(w, r)
	})
}

func (h *Handler) requireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		current, ok := h.identity(r.Context())
		if !ok {
			httpx.WriteError(w, r, apperrors.Unauthorized("Authentication required"))
			return
		}
		if current.Role != auth.RoleAdmin {
			logger.FromContext(r.Context()).Warn("access admin check denied",
				"user_id", current.UserID.String(),
				"role", string(current.Role),
			)
			httpx.WriteError(w, r, apperrors.Forbidden("Access denied"))
			return
		}
		next.ServeHTTP(w, r)
	})
}
