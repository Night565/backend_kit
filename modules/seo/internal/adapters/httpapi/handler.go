package httpapi

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/Night565/backend_kit/core/httpx"
	"github.com/Night565/backend_kit/core/validation"
	"github.com/Night565/backend_kit/modules/auth"
	"github.com/Night565/backend_kit/modules/seo/internal/domain"
)

type Handler struct {
	chi.Router
	service         Service
	access          Authorizer
	identity        IdentityFunc
	validator       *validation.Validator
	csrf            func(http.Handler) http.Handler
	maxBodyBytes    int64
	sitemapCacheTTL int
	robotsCacheTTL  int
}

func New(cfg Config) (*Handler, error) {
	if err := cfg.validate(); err != nil {
		return nil, err
	}
	if cfg.Identity == nil {
		cfg.Identity = auth.IdentityFromContext
	}
	if cfg.SitemapCacheTTL == 0 {
		cfg.SitemapCacheTTL = 5 * 60 * time.Second
	}
	if cfg.RobotsCacheTTL == 0 {
		cfg.RobotsCacheTTL = time.Hour
	}

	handler := &Handler{
		service:         cfg.Service,
		access:          cfg.Access,
		identity:        cfg.Identity,
		validator:       validation.New(),
		maxBodyBytes:    cfg.MaxBodyBytes,
		sitemapCacheTTL: int(cfg.SitemapCacheTTL.Seconds()),
		robotsCacheTTL:  int(cfg.RobotsCacheTTL.Seconds()),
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

	router.Get("/resolve", h.resolveRedirect)
	router.Get("/sitemap.xml", h.SitemapHandler().ServeHTTP)
	router.Get("/sitemap-{part}.xml", h.SitemapHandler().ServeHTTP)
	router.Get("/robots.txt", h.RobotsHandler().ServeHTTP)

	router.Group(func(router chi.Router) {
		router.Use(h.noStore)
		router.Use(httpx.MaxBodyBytes(h.maxBodyBytes))
		if h.csrf != nil {
			router.Use(h.csrf)
		}

		router.With(h.access.Require(domain.PermissionRedirectRead)).Get("/redirects", h.listRedirects)
		router.With(h.access.Require(domain.PermissionRedirectManage)).Post("/redirects", h.createRedirect)
		router.With(h.access.Require(domain.PermissionRedirectRead)).Get("/redirects/{redirectID}", h.getRedirect)
		router.With(h.access.Require(domain.PermissionRedirectManage)).Put("/redirects/{redirectID}", h.updateRedirect)
		router.With(h.access.Require(domain.PermissionRedirectManage)).Delete("/redirects/{redirectID}", h.deleteRedirect)
	})

	return router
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
