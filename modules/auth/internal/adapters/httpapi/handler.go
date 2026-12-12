package httpapi

import (
	"fmt"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/Night565/backend_kit/core/clock"
	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/core/httpx"
	"github.com/Night565/backend_kit/core/validation"
	"github.com/Night565/backend_kit/modules/auth/internal/application"
	"github.com/Night565/backend_kit/modules/auth/internal/identity"
)

type Handler struct {
	chi.Router
	service              Service
	validator            *validation.Validator
	cookies              *cookies
	csrf                 func(http.Handler) http.Handler
	registerRate         func(http.Handler) http.Handler
	loginRate            func(http.Handler) http.Handler
	passwordRate         func(http.Handler) http.Handler
	passwordForgotRate   func(http.Handler) http.Handler
	passwordResetRate    func(http.Handler) http.Handler
	passwordResetEnabled bool
	maxBodyBytes         int64
}

func New(cfg Config) (*Handler, error) {
	if cfg.Service == nil {
		return nil, fmt.Errorf("httpapi: service is required")
	}
	if cfg.Clock == nil {
		cfg.Clock = clock.New()
	}
	if cfg.SessionTTL <= 0 {
		return nil, fmt.Errorf("httpapi: session TTL must be positive")
	}
	if cfg.MaxBodyBytes <= 0 {
		return nil, fmt.Errorf("httpapi: max body bytes must be positive")
	}

	cookieStore, err := newCookies(cfg.Cookie, cfg.SessionTTL, cfg.Clock)
	if err != nil {
		return nil, err
	}

	registerRate, err := newRateLimit("register", cfg.RateLimit.Register, cfg.RateLimit.Limiter, cfg.RateLimit.LimiterFactory, cfg.RateLimit.Disable)
	if err != nil {
		return nil, err
	}
	loginRate, err := newRateLimit("login", cfg.RateLimit.Login, cfg.RateLimit.Limiter, cfg.RateLimit.LimiterFactory, cfg.RateLimit.Disable)
	if err != nil {
		return nil, err
	}
	passwordRate, err := newRateLimit("password", cfg.RateLimit.PasswordChange, cfg.RateLimit.Limiter, cfg.RateLimit.LimiterFactory, cfg.RateLimit.Disable)
	if err != nil {
		return nil, err
	}
	passwordForgotRate := passThrough
	passwordResetRate := passThrough
	if cfg.PasswordResetEnabled {
		passwordForgotRate, err = newRateLimit("password_forgot", cfg.RateLimit.PasswordForgot, cfg.RateLimit.Limiter, cfg.RateLimit.LimiterFactory, cfg.RateLimit.Disable)
		if err != nil {
			return nil, err
		}
		passwordResetRate, err = newRateLimit("password_reset", cfg.RateLimit.PasswordReset, cfg.RateLimit.Limiter, cfg.RateLimit.LimiterFactory, cfg.RateLimit.Disable)
		if err != nil {
			return nil, err
		}
	}

	handler := &Handler{
		service:              cfg.Service,
		validator:            validation.New(),
		cookies:              cookieStore,
		registerRate:         registerRate,
		loginRate:            loginRate,
		passwordRate:         passwordRate,
		passwordForgotRate:   passwordForgotRate,
		passwordResetRate:    passwordResetRate,
		passwordResetEnabled: cfg.PasswordResetEnabled,
		maxBodyBytes:         cfg.MaxBodyBytes,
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

		handler.csrf, err = httpx.CSRF(httpx.CSRFConfig{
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

	router.Get("/csrf", h.csrfToken)
	router.With(h.registerRate).Post("/register", h.register)
	router.With(h.loginRate).Post("/login", h.login)
	router.Post("/logout", h.logout)
	if h.passwordResetEnabled {
		router.With(h.passwordForgotRate).Post("/password/forgot", h.forgotPassword)
		router.With(h.passwordResetRate).Post("/password/reset", h.resetPassword)
	}

	router.Group(func(router chi.Router) {
		router.Use(h.RequireAuth)
		router.Get("/me", h.me)
		router.Post("/logout-all", h.logoutAll)
		router.With(h.passwordRate).Post("/password/change", h.changePassword)
		router.Get("/sessions", h.sessions)
		router.Delete("/sessions/{sessionID}", h.revokeSession)
	})

	return router
}

func (h *Handler) csrfToken(w http.ResponseWriter, _ *http.Request) {
	httpx.NoContent(w)
}

func (h *Handler) register(w http.ResponseWriter, r *http.Request) {
	var request registerRequest
	if !h.decode(w, r, &request) {
		return
	}

	userAgent, ip := requestMeta(r)
	result, err := h.service.Register(r.Context(), application.RegisterInput{
		Email:     request.Email,
		Password:  request.Password,
		UserAgent: userAgent,
		IP:        ip,
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	h.cookies.set(w, result.RawToken)
	httpx.WriteJSON(w, http.StatusCreated, userData{User: userToResponse(result.User)})
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	var request loginRequest
	if !h.decode(w, r, &request) {
		return
	}

	userAgent, ip := requestMeta(r)
	result, err := h.service.Login(r.Context(), application.LoginInput{
		Email:     request.Email,
		Password:  request.Password,
		UserAgent: userAgent,
		IP:        ip,
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	h.cookies.set(w, result.RawToken)
	httpx.WriteJSON(w, http.StatusOK, userData{User: userToResponse(result.User)})
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	if rawToken := h.cookies.read(r); rawToken != "" {
		if err := h.service.Logout(r.Context(), rawToken); err != nil {
			h.cookies.clear(w)
			httpx.WriteError(w, r, err)
			return
		}
	}
	h.cookies.clear(w)
	httpx.NoContent(w)
}

func (h *Handler) me(w http.ResponseWriter, r *http.Request) {
	current, ok := identity.From(r.Context())
	if !ok {
		httpx.WriteError(w, r, apperrors.Unauthorized("Authentication required"))
		return
	}
	httpx.WriteJSON(w, http.StatusOK, userData{User: userToResponse(current.User)})
}

func (h *Handler) logoutAll(w http.ResponseWriter, r *http.Request) {
	current, ok := identity.From(r.Context())
	if !ok {
		httpx.WriteError(w, r, apperrors.Unauthorized("Authentication required"))
		return
	}

	if err := h.service.LogoutAll(r.Context(), current.User.ID); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	h.cookies.clear(w)
	httpx.NoContent(w)
}

func (h *Handler) changePassword(w http.ResponseWriter, r *http.Request) {
	current, ok := identity.From(r.Context())
	if !ok {
		httpx.WriteError(w, r, apperrors.Unauthorized("Authentication required"))
		return
	}

	var request changePasswordRequest
	if !h.decode(w, r, &request) {
		return
	}

	if err := h.service.ChangePassword(r.Context(), application.ChangePasswordInput{
		UserID:          current.User.ID,
		SessionID:       current.Session.ID,
		CurrentPassword: request.CurrentPassword,
		NewPassword:     request.NewPassword,
	}); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.NoContent(w)
}

func (h *Handler) forgotPassword(w http.ResponseWriter, r *http.Request) {
	var request forgotPasswordRequest
	if !h.decode(w, r, &request) {
		return
	}

	userAgent, ip := requestMeta(r)
	if err := h.service.RequestPasswordReset(r.Context(), application.RequestPasswordResetInput{
		Email:     request.Email,
		IP:        ip,
		UserAgent: userAgent,
	}); err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	httpx.WriteJSON(w, http.StatusAccepted, messageData{
		Message: "If the account exists, a password reset email has been sent",
	})
}

func (h *Handler) resetPassword(w http.ResponseWriter, r *http.Request) {
	var request resetPasswordRequest
	if !h.decode(w, r, &request) {
		return
	}

	userAgent, ip := requestMeta(r)
	if err := h.service.ResetPassword(r.Context(), application.ResetPasswordInput{
		Token:       request.Token,
		NewPassword: request.NewPassword,
		IP:          ip,
		UserAgent:   userAgent,
	}); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	h.cookies.clear(w)
	httpx.NoContent(w)
}

func (h *Handler) sessions(w http.ResponseWriter, r *http.Request) {
	current, ok := identity.From(r.Context())
	if !ok {
		httpx.WriteError(w, r, apperrors.Unauthorized("Authentication required"))
		return
	}

	sessions, err := h.service.ListSessions(r.Context(), current.User.ID, current.Session.ID)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, sessionsToResponse(sessions))
}

func (h *Handler) revokeSession(w http.ResponseWriter, r *http.Request) {
	current, ok := identity.From(r.Context())
	if !ok {
		httpx.WriteError(w, r, apperrors.Unauthorized("Authentication required"))
		return
	}

	sessionID, err := uuid.Parse(chi.URLParam(r, "sessionID"))
	if err != nil {
		httpx.WriteError(w, r, apperrors.NotFound("Session not found"))
		return
	}

	if err := h.service.RevokeSession(r.Context(), current.User.ID, sessionID); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if sessionID == current.Session.ID {
		h.cookies.clear(w)
	}
	httpx.NoContent(w)
}

func (h *Handler) decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	if err := httpx.DecodeJSON(w, r, dst); err != nil {
		httpx.WriteError(w, r, err)
		return false
	}
	if normalizer, ok := dst.(interface{ Normalize() }); ok {
		normalizer.Normalize()
	}
	if err := h.validator.Struct(dst); err != nil {
		httpx.WriteError(w, r, err)
		return false
	}
	return true
}

func requestMeta(r *http.Request) (string, string) {
	return truncateRunes(r.UserAgent(), maxUserAgentRunes), sanitizeIP(httpx.RequestIP(r))
}
