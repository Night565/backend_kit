package httpapi

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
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
	"github.com/Night565/backend_kit/modules/orders/internal/domain"
)

type Handler struct {
	chi.Router
	service       Service
	access        Authorizer
	identity      IdentityFunc
	guestToken    GuestTokenFunc
	validator     *validation.Validator
	csrf          func(http.Handler) http.Handler
	idempotency   func(http.Handler) http.Handler
	checkoutLimit func(http.Handler) http.Handler
	quoteLimit    func(http.Handler) http.Handler
	lookupLimit   func(http.Handler) http.Handler
	maxBodyBytes  int64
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
		guestToken:   cfg.GuestToken,
		validator:    validation.New(),
		csrf:         passThrough,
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

	idempotency, err := httpx.Idempotency(httpx.IdempotencyConfig{
		Store:           cfg.IdempotencyStore,
		TTL:             cfg.IdempotencyTTL,
		RequireKey:      true,
		Methods:         map[string]bool{http.MethodPost: true},
		MaxRequestBody:  cfg.MaxBodyBytes,
		MaxResponseBody: 1 << 20,
		KeyFunc: func(r *http.Request, key string) string {
			scope := "ip:" + httpx.RequestIP(r)
			if current, ok := cfg.Identity(r.Context()); ok {
				scope = "user:" + current.UserID.String()
			} else if guest := cfg.GuestToken(r); guest != "" {
				guestSum := sha256.Sum256([]byte(guest))
				scope = "guest:" + hex.EncodeToString(guestSum[:])
			}
			csrfHeader := cfg.CSRF.HeaderName
			if csrfHeader == "" {
				csrfHeader = "X-CSRF-Token"
			}
			fingerprint := key + "\n" + r.Header.Get(httpx.IfMatchHeader) + "\n" + r.Header.Get(csrfHeader)
			sum := sha256.Sum256([]byte(fingerprint))
			return "orders:" + scope + ":" + hex.EncodeToString(sum[:])
		},
	})
	if err != nil {
		return nil, err
	}
	handler.idempotency = idempotency

	handler.checkoutLimit, err = newRateLimit(cfg.RateLimit, cfg.RateLimit.Checkout, DefaultCheckoutPerMinute, DefaultCheckoutBurst, "checkout", true, cfg.Identity)
	if err != nil {
		return nil, err
	}
	handler.quoteLimit, err = newRateLimit(cfg.RateLimit, cfg.RateLimit.Quote, DefaultQuotePerMinute, DefaultQuoteBurst, "quote", true, cfg.Identity)
	if err != nil {
		return nil, err
	}
	handler.lookupLimit, err = newRateLimit(cfg.RateLimit, cfg.RateLimit.Lookup, DefaultLookupPerMinute, DefaultLookupBurst, "lookup", false, cfg.Identity)
	if err != nil {
		return nil, err
	}

	handler.Router = handler.routes()
	return handler, nil
}

const (
	DefaultCheckoutPerMinute = 10
	DefaultCheckoutBurst     = 5
	DefaultQuotePerMinute    = 30
	DefaultQuoteBurst        = 10
	DefaultLookupPerMinute   = 5
	DefaultLookupBurst       = 5
)

func (h *Handler) routes() chi.Router {
	router := chi.NewRouter()
	router.NotFound(httpx.NotFound)
	router.MethodNotAllowed(httpx.MethodNotAllowed)

	router.Use(h.noStore)
	router.Use(httpx.MaxBodyBytes(h.maxBodyBytes))

	router.With(h.lookupLimit).Post("/lookup", h.lookup)

	router.Group(func(router chi.Router) {
		router.Use(h.csrf)
		router.With(h.quoteLimit).Post("/quote", h.quote)
		router.With(h.checkoutLimit, h.idempotency).Post("/", h.checkout)
		router.Get("/", h.listMine)
		router.With(h.quoteLimit).Post("/{orderID}/cancel", h.cancelMine)
		router.Get("/{orderID}", h.getMine)

		router.Route("/admin", func(router chi.Router) {
			router.With(h.access.Require(domain.PermissionOrderRead)).Get("/", h.adminList)
			router.With(h.access.Require(domain.PermissionOrderRead)).Get("/{orderID}", h.adminGet)
			router.With(h.access.Require(domain.PermissionOrderManage)).Patch("/{orderID}", h.adminUpdate)
			router.With(h.access.Require(domain.PermissionOrderManage)).Post("/{orderID}/cancel", h.adminCancel)
		})
	})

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

func (h *Handler) currentIdentity(ctx context.Context) (auth.Identity, bool) {
	return h.identity(ctx)
}

func (h *Handler) cartIdentity(r *http.Request) cartIdentity {
	result := cartIdentity{}
	if current, ok := h.currentIdentity(r.Context()); ok {
		result.UserID = current.UserID
	}
	result.GuestToken = h.guestToken(r)
	return result
}

type cartIdentity struct {
	UserID     uuid.UUID
	GuestToken string
}

func requireUser(w http.ResponseWriter, r *http.Request, current auth.Identity, ok bool) bool {
	if !ok || current.UserID == uuid.Nil {
		httpx.WriteError(w, r, apperrors.Unauthorized("Authentication required"))
		return false
	}
	return true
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
