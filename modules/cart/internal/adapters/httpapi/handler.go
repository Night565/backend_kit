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
	"github.com/Night565/backend_kit/modules/cart/internal/application"
)

type Handler struct {
	chi.Router
	service            Service
	identity           IdentityFunc
	validator          *validation.Validator
	csrf               func(http.Handler) http.Handler
	cookie             CookieConfig
	maxBodyBytes       int64
	maxItems           int
	maxQuantityPerLine int
	mutationLimit      func(http.Handler) http.Handler
}

func New(cfg Config) (*Handler, error) {
	if err := cfg.validate(); err != nil {
		return nil, err
	}
	if cfg.Identity == nil {
		cfg.Identity = auth.IdentityFromContext
	}
	if cfg.Cookie.Name == "" {
		if cfg.Cookie.Secure && cfg.Cookie.Domain == "" {
			cfg.Cookie.Name = "__Host-cart_token"
		} else {
			cfg.Cookie.Name = "cart_token"
		}
	}
	if err := httpx.ValidateCookieName(cfg.Cookie.Name, cfg.Cookie.Secure, cfg.Cookie.Domain); err != nil {
		return nil, err
	}
	if cfg.Cookie.SameSite == 0 {
		cfg.Cookie.SameSite = http.SameSiteLaxMode
	}

	handler := &Handler{
		service:            cfg.Service,
		identity:           cfg.Identity,
		validator:          validation.New(),
		cookie:             cfg.Cookie,
		maxBodyBytes:       cfg.MaxBodyBytes,
		maxItems:           cfg.MaxItems,
		maxQuantityPerLine: cfg.MaxQuantityPerLine,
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

	mutationLimit, err := newMutationRateLimit(cfg.RateLimit, cfg.Identity)
	if err != nil {
		return nil, err
	}
	handler.mutationLimit = mutationLimit
	handler.Router = handler.routes()
	return handler, nil
}

func (h *Handler) routes() chi.Router {
	router := chi.NewRouter()
	router.NotFound(httpx.NotFound)
	router.MethodNotAllowed(httpx.MethodNotAllowedFor(router))

	router.Use(h.noStore)
	router.Use(httpx.MaxBodyBytes(h.maxBodyBytes))
	if h.csrf != nil {
		router.Use(h.csrf)
	}

	router.Get("/", h.getCart)
	router.With(h.mutationLimit).Post("/items", h.addItem)
	router.With(h.mutationLimit).Patch("/items/{itemID}", h.updateItem)
	router.With(h.mutationLimit).Delete("/items/{itemID}", h.removeItem)
	router.With(h.mutationLimit).Delete("/", h.clearCart)
	return router
}

func (h *Handler) noStore(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Pragma", "no-cache")
		w.Header().Add("Vary", "Cookie")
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

func (h *Handler) identityOf(ctx context.Context) application.Identity {
	identity := application.Identity{}
	if current, ok := h.identity(ctx); ok {
		identity.UserID = current.UserID
	}
	return identity
}

func (h *Handler) identityFromRequest(r *http.Request) application.Identity {
	identity := h.identityOf(r.Context())
	identity.GuestToken = h.guestToken(r)
	return identity
}

func (h *Handler) guestToken(r *http.Request) string {
	cookie, err := r.Cookie(h.cookie.Name)
	if err != nil {
		return ""
	}
	return cookie.Value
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

func parseIfMatchVersion(r *http.Request) (int64, error) {
	raw := strings.TrimSpace(r.Header.Get(httpx.IfMatchHeader))
	if raw == "" {
		return 0, apperrors.PreconditionFailed("If-Match header is required")
	}
	if len(raw) < 3 || raw[0] != '"' || raw[len(raw)-1] != '"' {
		return 0, apperrors.InvalidRequest("If-Match header is invalid")
	}
	version, err := strconv.ParseInt(raw[1:len(raw)-1], 10, 64)
	if err != nil || version <= 0 {
		return 0, apperrors.InvalidRequest("If-Match header is invalid")
	}
	return version, nil
}

func maxAgeSeconds(duration time.Duration) int {
	return int(duration / time.Second)
}
