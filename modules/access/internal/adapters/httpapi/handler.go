package httpapi

import (
	"fmt"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/core/httpx"
	"github.com/Night565/backend_kit/core/validation"
	"github.com/Night565/backend_kit/modules/access/internal/application"
	"github.com/Night565/backend_kit/modules/auth"
)

type Handler struct {
	chi.Router
	service      Service
	validator    *validation.Validator
	identity     IdentityFunc
	csrf         func(http.Handler) http.Handler
	maxBodyBytes int64
}

func New(cfg Config) (*Handler, error) {
	if cfg.Service == nil {
		return nil, fmt.Errorf("httpapi: service is required")
	}
	if cfg.Identity == nil {
		cfg.Identity = auth.IdentityFromContext
	}
	if cfg.MaxBodyBytes <= 0 {
		return nil, fmt.Errorf("httpapi: max body bytes must be positive")
	}

	handler := &Handler{
		service:      cfg.Service,
		validator:    validation.New(),
		identity:     cfg.Identity,
		maxBodyBytes: cfg.MaxBodyBytes,
	}

	if !cfg.CSRF.Disable {
		csrfName := cfg.CSRF.CookieName
		if csrfName == "" {
			if cfg.CSRF.Secure && cfg.CSRF.Domain == "" {
				csrfName = "__Host-csrf_token"
			} else {
				csrfName = "csrf_token"
			}
		}
		if err := httpx.ValidateCookieName(csrfName, cfg.CSRF.Secure, cfg.CSRF.Domain); err != nil {
			return nil, err
		}

		csrf, err := httpx.CSRF(httpx.CSRFConfig{
			CookieName: csrfName,
			HeaderName: cfg.CSRF.HeaderName,
			Path:       "/",
			Domain:     cfg.CSRF.Domain,
			Secure:     cfg.CSRF.Secure,
			SameSite:   http.SameSiteLaxMode,
			MaxAge:     cfg.CSRF.MaxAge,
		})
		if err != nil {
			return nil, err
		}
		handler.csrf = csrf
	}

	handler.Router = handler.routes()
	return handler, nil
}

func (h *Handler) routes() chi.Router {
	router := chi.NewRouter()
	router.Use(h.noStore)
	router.Use(httpx.MaxBodyBytes(h.maxBodyBytes))
	if h.csrf != nil {
		router.Use(h.csrf)
	}
	router.NotFound(httpx.NotFound)
	router.MethodNotAllowed(httpx.MethodNotAllowedFor(router))

	router.Get("/me", h.me)
	router.Group(func(router chi.Router) {
		router.Use(h.requireAdmin)
		router.Get("/permissions", h.permissions)
		router.Put("/permissions", h.updatePermissions)
	})

	return router
}

func (h *Handler) me(w http.ResponseWriter, r *http.Request) {
	current, ok := h.identity(r.Context())
	if !ok {
		httpx.WriteError(w, r, apperrors.Unauthorized("Authentication required"))
		return
	}

	rights, err := h.service.Rights(r.Context(), string(current.Role))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, rightsToResponse(rights))
}

func (h *Handler) permissions(w http.ResponseWriter, r *http.Request) {
	set, err := h.service.PermissionSet(r.Context())
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	etag, err := etagFor(set.Version)
	if err != nil {
		httpx.WriteError(w, r, apperrors.Internal(err))
		return
	}
	httpx.SetETag(w, etag)
	httpx.WriteJSON(w, http.StatusOK, permissionSetToResponse(set))
}

func (h *Handler) updatePermissions(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get(httpx.IfMatchHeader) == "" {
		httpx.WriteError(w, r, apperrors.PreconditionFailed("If-Match header is required"))
		return
	}

	current, err := h.service.PermissionSet(r.Context())
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	etag, err := etagFor(current.Version)
	if err != nil {
		httpx.WriteError(w, r, apperrors.Internal(err))
		return
	}
	if err := httpx.CheckIfMatch(r, etag); err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	var request updatePermissionsRequest
	if !h.decode(w, r, &request) {
		return
	}
	if request.Permissions == nil {
		httpx.WriteError(w, r, apperrors.Validation(apperrors.Detail{Field: "permissions", Code: "required"}))
		return
	}
	if err := h.validator.Var("permissions", *request.Permissions, "max=200"); err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	actor, ok := h.identity(r.Context())
	if !ok {
		httpx.WriteError(w, r, apperrors.Unauthorized("Authentication required"))
		return
	}

	result, err := h.service.UpdateUserPermissions(r.Context(), application.UpdatePermissionsInput{
		ActorID:         actor.UserID,
		ExpectedVersion: current.Version,
		Permissions:     *request.Permissions,
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	newETag, err := etagFor(result.Version)
	if err != nil {
		httpx.WriteError(w, r, apperrors.Internal(err))
		return
	}
	httpx.SetETag(w, newETag)
	httpx.WriteJSON(w, http.StatusOK, permissionSetToResponse(result))
}

func (h *Handler) decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	if err := httpx.DecodeJSON(w, r, dst); err != nil {
		httpx.WriteError(w, r, err)
		return false
	}
	if err := h.validator.Struct(dst); err != nil {
		httpx.WriteError(w, r, err)
		return false
	}
	return true
}

func etagFor(version int64) (string, error) {
	return httpx.ETagFromVersion(strconv.FormatInt(version, 10))
}
