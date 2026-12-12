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
	"github.com/Night565/backend_kit/modules/content/internal/domain"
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
		router.Get("/pages", h.listPublished(domain.EntryTypePage))
		router.Get("/pages/{slug}", h.getPublished(domain.EntryTypePage))
		router.Get("/articles", h.listPublished(domain.EntryTypeArticle))
		router.Get("/articles/{slug}", h.getPublished(domain.EntryTypeArticle))
	})

	router.Group(func(router chi.Router) {
		router.Use(h.noStore)
		router.Use(httpx.MaxBodyBytes(h.maxBodyBytes))
		if h.csrf != nil {
			router.Use(h.csrf)
		}

		h.mountEntries(router, "/pages", domain.EntryTypePage, domain.PermissionPageRead, domain.PermissionPageManage)
		h.mountEntries(router, "/articles", domain.EntryTypeArticle, domain.PermissionArticleRead, domain.PermissionArticleManage)
	})

	return router
}

func (h *Handler) mountEntries(router chi.Router, segment string, entryType domain.EntryType, readPermission, managePermission string) {
	router.Route(segment, func(router chi.Router) {
		router.With(h.access.Require(readPermission)).Get("/", h.listEntries(entryType))
		router.With(h.access.Require(managePermission)).Post("/", h.createEntry(entryType))
		router.With(h.access.Require(readPermission)).Get("/{entryID}", h.getEntry(entryType))
		router.With(h.access.Require(managePermission)).Put("/{entryID}", h.updateEntry(entryType))
		router.With(h.access.Require(managePermission)).Delete("/{entryID}", h.archiveEntry(entryType))
		router.With(h.access.Require(managePermission)).Post("/{entryID}/publish", h.publishEntry(entryType))
		router.With(h.access.Require(managePermission)).Post("/{entryID}/unpublish", h.unpublishEntry(entryType))
		router.With(h.access.Require(managePermission)).Post("/{entryID}/unarchive", h.unarchiveEntry(entryType))
		router.With(h.access.Require(readPermission)).Get("/{entryID}/revisions", h.listRevisions(entryType))
		router.With(h.access.Require(readPermission)).Get("/{entryID}/revisions/{revisionID}", h.getRevision(entryType))
		router.With(h.access.Require(managePermission)).Post("/{entryID}/revisions/{revisionID}/restore", h.restoreRevision(entryType))
	})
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

func parseFeatured(raw string) (*bool, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return nil, nil
	}
	parsed, err := strconv.ParseBool(value)
	if err != nil {
		return nil, apperrors.Validation(apperrors.Detail{Field: "featured", Code: "boolean"})
	}
	return &parsed, nil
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
