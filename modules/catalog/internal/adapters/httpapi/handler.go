package httpapi

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/Night565/backend_kit/core/clock"
	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/core/httpx"
	"github.com/Night565/backend_kit/core/validation"
	"github.com/Night565/backend_kit/modules/auth"
	"github.com/Night565/backend_kit/modules/catalog/internal/domain"
)

type Handler struct {
	chi.Router
	service      Service
	access       Authorizer
	identity     IdentityFunc
	validator    *validation.Validator
	now          clock.Clock
	csrf         func(http.Handler) http.Handler
	maxBodyBytes int64
}

func New(cfg Config) (*Handler, error) {
	if err := cfg.validate(); err != nil {
		return nil, err
	}
	if cfg.Identity == nil {
		cfg.Identity = auth.IdentityFromContext
	}
	if cfg.Clock == nil {
		cfg.Clock = clock.New()
	}

	handler := &Handler{
		service:      cfg.Service,
		access:       cfg.Access,
		identity:     cfg.Identity,
		validator:    validation.New(),
		now:          cfg.Clock,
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
	router.NotFound(httpx.NotFound)
	router.MethodNotAllowed(httpx.MethodNotAllowedFor(router))

	router.Route("/public", func(router chi.Router) {
		router.Use(h.publicCache)
		router.Get("/categories", h.publicCategoryTree)
		router.Get("/categories/{slug}", h.getPublicCategory)
		router.Get("/products", h.publicListProducts)
		router.Get("/products/{slug}", h.getPublicProduct)
	})

	router.Group(func(router chi.Router) {
		router.Use(h.noStore)
		router.Use(httpx.MaxBodyBytes(h.maxBodyBytes))
		if h.csrf != nil {
			router.Use(h.csrf)
		}

		router.With(h.access.Require(domain.PermissionProductRead)).Get("/schema", h.getSchema)

		router.Route("/categories", func(router chi.Router) {
			router.With(h.access.Require(domain.PermissionCategoryRead)).Get("/", h.listCategories)
			router.With(h.access.Require(domain.PermissionCategoryManage)).Post("/", h.createCategory)
			router.With(h.access.Require(domain.PermissionCategoryRead)).Get("/{categoryID}", h.getCategory)
			router.With(h.access.Require(domain.PermissionCategoryManage)).Put("/{categoryID}", h.updateCategory)
			router.With(h.access.Require(domain.PermissionCategoryManage)).Delete("/{categoryID}", h.archiveCategory)
			router.With(h.access.Require(domain.PermissionCategoryManage)).Post("/{categoryID}/unarchive", h.unarchiveCategory)
		})

		router.Route("/products", func(router chi.Router) {
			router.With(h.access.Require(domain.PermissionProductRead)).Get("/", h.listProducts)
			router.With(h.access.Require(domain.PermissionProductManage)).Post("/", h.createProduct)
			router.With(h.access.Require(domain.PermissionProductRead)).Get("/{productID}", h.getProduct)
			router.With(h.access.Require(domain.PermissionProductManage)).Put("/{productID}", h.updateProduct)
			router.With(h.access.Require(domain.PermissionProductManage)).Delete("/{productID}", h.archiveProduct)
			router.With(h.access.Require(domain.PermissionProductManage)).Post("/{productID}/publish", h.publishProduct)
			router.With(h.access.Require(domain.PermissionProductManage)).Post("/{productID}/unpublish", h.unpublishProduct)
			router.With(h.access.Require(domain.PermissionProductManage)).Post("/{productID}/unarchive", h.unarchiveProduct)
		})
	})

	return router
}

func (h *Handler) publicCache(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		next.ServeHTTP(w, r)
	})
}

func (h *Handler) noStore(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Pragma", "no-cache")
		next.ServeHTTP(w, r)
	})
}

func (h *Handler) decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	if err := httpx.DecodeJSONWithLimit(w, r, dst, h.maxBodyBytes); err != nil {
		httpx.WriteError(w, r, err)
		return false
	}
	if err := h.validator.Struct(dst); err != nil {
		httpx.WriteError(w, r, err)
		return false
	}
	return true
}

func (h *Handler) decodeOptional(w http.ResponseWriter, r *http.Request, dst any) bool {
	if r.Body == nil || r.ContentLength == 0 {
		return true
	}
	return h.decode(w, r, dst)
}

func (h *Handler) actor(ctx context.Context) (auth.Identity, bool) {
	return h.identity(ctx)
}

func parseID(r *http.Request, name string) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, name))
	if err != nil {
		return uuid.Nil, false
	}
	return id, true
}

func etagForVersion(version int64) (string, error) {
	return httpx.ETagFromVersion(strconv.FormatInt(version, 10))
}

func parseOptionalBoolQuery(r *http.Request, name string) (*bool, error) {
	raw := strings.TrimSpace(r.URL.Query().Get(name))
	if raw == "" {
		return nil, nil
	}
	value, err := strconv.ParseBool(raw)
	if err != nil {
		return nil, apperrors.Validation(apperrors.Detail{Field: name, Code: "boolean"})
	}
	return &value, nil
}

func parseOptionalInt64Query(r *http.Request, name string) (*int64, error) {
	raw := strings.TrimSpace(r.URL.Query().Get(name))
	if raw == "" {
		return nil, nil
	}
	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return nil, apperrors.Validation(apperrors.Detail{Field: name, Code: "integer"})
	}
	return &value, nil
}

func parsePublishedAt(raw *string) (*time.Time, error) {
	if raw == nil || strings.TrimSpace(*raw) == "" {
		return nil, nil
	}
	value := strings.TrimSpace(*raw)
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return nil, apperrors.Validation(apperrors.Detail{Field: "published_at", Code: "date"})
	}
	return &parsed, nil
}
