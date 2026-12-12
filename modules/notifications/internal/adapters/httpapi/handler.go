package httpapi

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/core/httpx"
	"github.com/Night565/backend_kit/core/validation"
	"github.com/Night565/backend_kit/modules/auth"
	"github.com/Night565/backend_kit/modules/notifications/internal/domain"
)

type Handler struct {
	chi.Router
	service      Service
	access       Authorizer
	identity     IdentityFunc
	validator    *validation.Validator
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

	handler := &Handler{
		service:      cfg.Service,
		access:       cfg.Access,
		identity:     cfg.Identity,
		validator:    validation.New(),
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

	router.Group(func(router chi.Router) {
		router.Use(h.noStore)
		router.Use(httpx.MaxBodyBytes(h.maxBodyBytes))
		if h.csrf != nil {
			router.Use(h.csrf)
		}

		router.With(h.access.Require(domain.PermissionTemplateRead)).Get("/templates", h.listTemplates)
		router.With(h.access.Require(domain.PermissionTemplateManage)).Post("/templates", h.createTemplate)
		router.With(h.access.Require(domain.PermissionTemplateRead)).Get("/templates/{templateID}", h.getTemplate)
		router.With(h.access.Require(domain.PermissionTemplateManage)).Put("/templates/{templateID}", h.updateTemplate)
		router.With(h.access.Require(domain.PermissionTemplateManage)).Delete("/templates/{templateID}", h.deleteTemplate)
		router.With(h.access.Require(domain.PermissionTemplateRead)).Post("/templates/{templateID}/preview", h.previewTemplate)
		router.With(h.access.Require(domain.PermissionDeliveryManage)).Post("/templates/{templateID}/test", h.testTemplate)

		router.With(h.access.Require(domain.PermissionRuleRead)).Get("/rules", h.listRules)
		router.With(h.access.Require(domain.PermissionRuleManage)).Post("/rules", h.createRule)
		router.With(h.access.Require(domain.PermissionRuleRead)).Get("/rules/{ruleID}", h.getRule)
		router.With(h.access.Require(domain.PermissionRuleManage)).Put("/rules/{ruleID}", h.updateRule)
		router.With(h.access.Require(domain.PermissionRuleManage)).Delete("/rules/{ruleID}", h.deleteRule)

		router.With(h.access.Require(domain.PermissionDeliveryRead)).Get("/deliveries", h.listDeliveries)
		router.With(h.access.Require(domain.PermissionDeliveryRead)).Get("/deliveries/{deliveryID}", h.getDelivery)
		router.With(h.access.Require(domain.PermissionDeliveryManage)).Post("/deliveries/{deliveryID}/retry", h.retryDelivery)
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

func parseTimeQuery(value, field string) (*time.Time, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}
	if parsed, err := time.Parse(time.RFC3339, value); err == nil {
		return &parsed, nil
	}
	if parsed, err := time.Parse("2006-01-02", value); err == nil {
		return &parsed, nil
	}
	return nil, apperrors.Validation(apperrors.Detail{Field: field, Code: "date"})
}
