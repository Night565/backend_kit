package httpapi

import (
	"context"
	"encoding/json"
	stderrors "errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/core/clock"
	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/core/logger"
	"github.com/Night565/backend_kit/modules/auth/internal/application"
	"github.com/Night565/backend_kit/modules/auth/internal/domain"
	"github.com/Night565/backend_kit/modules/auth/internal/domain/values"
	"github.com/Night565/backend_kit/modules/auth/internal/identity"
)

var (
	testNow       = time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	testUserID    = uuid.MustParse("11111111-1111-7111-8111-111111111111")
	testSessionID = uuid.MustParse("22222222-2222-7222-8222-222222222222")
)

type fakeService struct {
	registerFn             func(context.Context, application.RegisterInput) (application.AuthResult, error)
	loginFn                func(context.Context, application.LoginInput) (application.AuthResult, error)
	authenticateFn         func(context.Context, string) (application.AuthResult, error)
	logoutFn               func(context.Context, string) error
	logoutAllFn            func(context.Context, uuid.UUID) error
	changePasswordFn       func(context.Context, application.ChangePasswordInput) error
	requestPasswordResetFn func(context.Context, application.RequestPasswordResetInput) error
	resetPasswordFn        func(context.Context, application.ResetPasswordInput) error
	listSessionsFn         func(context.Context, uuid.UUID, uuid.UUID) ([]application.SessionInfo, error)
	revokeSessionFn        func(context.Context, uuid.UUID, uuid.UUID) error
}

func (f *fakeService) Register(ctx context.Context, in application.RegisterInput) (application.AuthResult, error) {
	if f.registerFn == nil {
		return application.AuthResult{}, stderrors.New("unexpected Register call")
	}
	return f.registerFn(ctx, in)
}

func (f *fakeService) Login(ctx context.Context, in application.LoginInput) (application.AuthResult, error) {
	if f.loginFn == nil {
		return application.AuthResult{}, stderrors.New("unexpected Login call")
	}
	return f.loginFn(ctx, in)
}

func (f *fakeService) Authenticate(ctx context.Context, rawToken string) (application.AuthResult, error) {
	if f.authenticateFn == nil {
		return application.AuthResult{}, stderrors.New("unexpected Authenticate call")
	}
	return f.authenticateFn(ctx, rawToken)
}

func (f *fakeService) Logout(ctx context.Context, rawToken string) error {
	if f.logoutFn == nil {
		return stderrors.New("unexpected Logout call")
	}
	return f.logoutFn(ctx, rawToken)
}

func (f *fakeService) LogoutAll(ctx context.Context, userID uuid.UUID) error {
	if f.logoutAllFn == nil {
		return stderrors.New("unexpected LogoutAll call")
	}
	return f.logoutAllFn(ctx, userID)
}

func (f *fakeService) ChangePassword(ctx context.Context, in application.ChangePasswordInput) error {
	if f.changePasswordFn == nil {
		return stderrors.New("unexpected ChangePassword call")
	}
	return f.changePasswordFn(ctx, in)
}

func (f *fakeService) RequestPasswordReset(ctx context.Context, in application.RequestPasswordResetInput) error {
	if f.requestPasswordResetFn == nil {
		return stderrors.New("unexpected RequestPasswordReset call")
	}
	return f.requestPasswordResetFn(ctx, in)
}

func (f *fakeService) ResetPassword(ctx context.Context, in application.ResetPasswordInput) error {
	if f.resetPasswordFn == nil {
		return stderrors.New("unexpected ResetPassword call")
	}
	return f.resetPasswordFn(ctx, in)
}

func (f *fakeService) ListSessions(ctx context.Context, userID, currentSessionID uuid.UUID) ([]application.SessionInfo, error) {
	if f.listSessionsFn == nil {
		return nil, stderrors.New("unexpected ListSessions call")
	}
	return f.listSessionsFn(ctx, userID, currentSessionID)
}

func (f *fakeService) RevokeSession(ctx context.Context, userID, sessionID uuid.UUID) error {
	if f.revokeSessionFn == nil {
		return stderrors.New("unexpected RevokeSession call")
	}
	return f.revokeSessionFn(ctx, userID, sessionID)
}

func TestRegister(t *testing.T) {
	var input application.RegisterInput
	service := &fakeService{registerFn: func(_ context.Context, in application.RegisterInput) (application.AuthResult, error) {
		input = in
		return testAuthResult(), nil
	}}
	handler := newTestHandler(t, service, nil)

	request := httptest.NewRequest(http.MethodPost, "/register", strings.NewReader(`{"email":" User@Example.COM ","password":"password123"}`))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("User-Agent", "test-agent")
	recorder := serve(handler, request)

	if recorder.Code != http.StatusCreated {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	if input.Email != "User@Example.COM" || input.Password != "password123" {
		t.Fatalf("input = %+v", input)
	}
	if input.UserAgent != "test-agent" {
		t.Fatalf("user agent = %q", input.UserAgent)
	}
	if input.IP != "192.0.2.1" {
		t.Fatalf("IP = %q, want 192.0.2.1", input.IP)
	}

	cookie := responseCookie(t, recorder, "auth_session")
	if cookie.Value != testAuthResult().RawToken {
		t.Fatalf("cookie value = %q", cookie.Value)
	}
	if !cookie.HttpOnly || cookie.Path != "/" || cookie.SameSite != http.SameSiteLaxMode {
		t.Fatalf("cookie attributes = %+v", cookie)
	}
	if cookie.MaxAge != int(time.Hour.Seconds()) {
		t.Fatalf("cookie max age = %d", cookie.MaxAge)
	}

	body := decodeBody[userEnvelope](t, recorder)
	if body.Data.User.Email != "user@example.com" || body.Data.User.Role != "user" {
		t.Fatalf("user response = %+v", body.Data.User)
	}
}

func TestRegisterValidation(t *testing.T) {
	tests := []struct {
		name  string
		body  string
		field string
		code  string
	}{
		{name: "invalid email", body: `{"email":"bad","password":"password123"}`, field: "email", code: "email"},
		{name: "short password", body: `{"email":"user@example.com","password":"short"}`, field: "password", code: "min"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			handler := newTestHandler(t, &fakeService{}, nil)
			recorder := serve(handler, jsonRequest(http.MethodPost, "/register", test.body))

			if recorder.Code != http.StatusUnprocessableEntity {
				t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
			}
			body := decodeBody[errorEnvelope](t, recorder)
			if body.Error.Code != "validation_failed" {
				t.Fatalf("error code = %q", body.Error.Code)
			}
			if !hasDetail(body.Error.Details, test.field, test.code) {
				t.Fatalf("details = %+v", body.Error.Details)
			}
		})
	}
}

func TestLogin(t *testing.T) {
	var input application.LoginInput
	service := &fakeService{loginFn: func(_ context.Context, in application.LoginInput) (application.AuthResult, error) {
		input = in
		return testAuthResult(), nil
	}}
	handler := newTestHandler(t, service, nil)

	recorder := serve(handler, jsonRequest(http.MethodPost, "/login", `{"email":"user@example.com","password":"password123"}`))
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	if input.Email != "user@example.com" {
		t.Fatalf("email = %q", input.Email)
	}
	if responseCookie(t, recorder, "auth_session").Value == "" {
		t.Fatal("session cookie is missing")
	}

	body := decodeBody[userEnvelope](t, recorder)
	if body.Data.User.ID != testUserID.String() {
		t.Fatalf("user ID = %q", body.Data.User.ID)
	}
	for _, sensitive := range []string{"password_hash", "token_hash", "raw_token", "session_token"} {
		if strings.Contains(recorder.Body.String(), sensitive) {
			t.Fatalf("response leaked %q: %s", sensitive, recorder.Body.String())
		}
	}
}

func TestLoginUnauthorized(t *testing.T) {
	service := &fakeService{loginFn: func(context.Context, application.LoginInput) (application.AuthResult, error) {
		return application.AuthResult{}, apperrors.Unauthorized("Invalid email or password")
	}}
	handler := newTestHandler(t, service, nil)

	recorder := serve(handler, jsonRequest(http.MethodPost, "/login", `{"email":"user@example.com","password":"wrong"}`))
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d", recorder.Code)
	}
	body := decodeBody[errorEnvelope](t, recorder)
	if body.Error.Code != "unauthorized" {
		t.Fatalf("error code = %q", body.Error.Code)
	}
	if cookie := responseCookie(t, recorder, "auth_session"); cookie != nil {
		t.Fatalf("unexpected auth cookie: %+v", cookie)
	}
}

func TestMe(t *testing.T) {
	var rawToken string
	service := &fakeService{authenticateFn: func(_ context.Context, token string) (application.AuthResult, error) {
		rawToken = token
		return testAuthResult(), nil
	}}
	handler := newTestHandler(t, service, nil)

	recorder := serve(handler, withCookie(httptest.NewRequest(http.MethodGet, "/me", nil), "auth_session", "raw-token"))
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	if rawToken != "raw-token" {
		t.Fatalf("raw token = %q", rawToken)
	}
	body := decodeBody[userEnvelope](t, recorder)
	if body.Data.User.Email != "user@example.com" {
		t.Fatalf("email = %q", body.Data.User.Email)
	}
}

func TestMeWithoutSession(t *testing.T) {
	handler := newTestHandler(t, &fakeService{}, nil)
	recorder := serve(handler, httptest.NewRequest(http.MethodGet, "/me", nil))

	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d", recorder.Code)
	}
	cookie := responseCookie(t, recorder, "auth_session")
	if cookie == nil || cookie.MaxAge != -1 {
		t.Fatalf("cookie = %+v, want cleared session cookie", cookie)
	}
}

func TestMeInvalidSession(t *testing.T) {
	service := &fakeService{authenticateFn: func(context.Context, string) (application.AuthResult, error) {
		return application.AuthResult{}, apperrors.Unauthorized("Authentication required")
	}}
	handler := newTestHandler(t, service, nil)

	recorder := serve(handler, withCookie(httptest.NewRequest(http.MethodGet, "/me", nil), "auth_session", "stale"))
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d", recorder.Code)
	}
	cookie := responseCookie(t, recorder, "auth_session")
	if cookie == nil || cookie.MaxAge != -1 {
		t.Fatalf("cookie = %+v, want cleared session cookie", cookie)
	}
}

func TestLogout(t *testing.T) {
	var gotToken string
	service := &fakeService{logoutFn: func(_ context.Context, token string) error {
		gotToken = token
		return nil
	}}
	handler := newTestHandler(t, service, nil)

	recorder := serve(handler, withCookie(httptest.NewRequest(http.MethodPost, "/logout", nil), "auth_session", "raw-token"))
	if recorder.Code != http.StatusNoContent {
		t.Fatalf("status = %d", recorder.Code)
	}
	if gotToken != "raw-token" {
		t.Fatalf("token = %q", gotToken)
	}
	cookie := responseCookie(t, recorder, "auth_session")
	if cookie == nil || cookie.MaxAge != -1 {
		t.Fatalf("cookie = %+v, want cleared session cookie", cookie)
	}
}

func TestLogoutWithoutSession(t *testing.T) {
	handler := newTestHandler(t, &fakeService{}, nil)
	recorder := serve(handler, httptest.NewRequest(http.MethodPost, "/logout", nil))

	if recorder.Code != http.StatusNoContent {
		t.Fatalf("status = %d", recorder.Code)
	}
	if cookie := responseCookie(t, recorder, "auth_session"); cookie == nil || cookie.MaxAge != -1 {
		t.Fatalf("cookie = %+v, want cleared session cookie", cookie)
	}
}

func TestLogoutAll(t *testing.T) {
	var gotUserID uuid.UUID
	service := &fakeService{
		authenticateFn: func(context.Context, string) (application.AuthResult, error) {
			return testAuthResult(), nil
		},
		logoutAllFn: func(_ context.Context, userID uuid.UUID) error {
			gotUserID = userID
			return nil
		},
	}
	handler := newTestHandler(t, service, nil)

	recorder := serve(handler, withCookie(httptest.NewRequest(http.MethodPost, "/logout-all", nil), "auth_session", "raw-token"))
	if recorder.Code != http.StatusNoContent {
		t.Fatalf("status = %d", recorder.Code)
	}
	if gotUserID != testUserID {
		t.Fatalf("user ID = %v", gotUserID)
	}
	if cookie := responseCookie(t, recorder, "auth_session"); cookie == nil || cookie.MaxAge != -1 {
		t.Fatalf("cookie = %+v, want cleared session cookie", cookie)
	}
}

func TestChangePassword(t *testing.T) {
	var input application.ChangePasswordInput
	service := &fakeService{
		authenticateFn: func(context.Context, string) (application.AuthResult, error) {
			return testAuthResult(), nil
		},
		changePasswordFn: func(_ context.Context, in application.ChangePasswordInput) error {
			input = in
			return nil
		},
	}
	handler := newTestHandler(t, service, nil)

	recorder := serve(handler, withCookie(
		jsonRequest(http.MethodPost, "/password/change", `{"current_password":"password123","new_password":"newpassword123"}`),
		"auth_session", "raw-token",
	))
	if recorder.Code != http.StatusNoContent {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	if input.UserID != testUserID || input.SessionID != testSessionID {
		t.Fatalf("identity = %v/%v", input.UserID, input.SessionID)
	}
	if input.CurrentPassword != "password123" || input.NewPassword != "newpassword123" {
		t.Fatalf("passwords = %q/%q", input.CurrentPassword, input.NewPassword)
	}
}

func TestChangePasswordValidation(t *testing.T) {
	service := &fakeService{authenticateFn: func(context.Context, string) (application.AuthResult, error) {
		return testAuthResult(), nil
	}}
	handler := newTestHandler(t, service, nil)

	recorder := serve(handler, withCookie(
		jsonRequest(http.MethodPost, "/password/change", `{"current_password":"password123","new_password":"short"}`),
		"auth_session", "raw-token",
	))
	if recorder.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d", recorder.Code)
	}
	body := decodeBody[errorEnvelope](t, recorder)
	if !hasDetail(body.Error.Details, "new_password", "min") {
		t.Fatalf("details = %+v", body.Error.Details)
	}
}

func TestPasswordResetRoutesDisabled(t *testing.T) {
	handler := newTestHandler(t, &fakeService{}, nil)

	recorder := serve(handler, jsonRequest(http.MethodPost, "/password/forgot", `{"email":"user@example.com"}`))
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("forgot status = %d, want 404", recorder.Code)
	}
	recorder = serve(handler, jsonRequest(http.MethodPost, "/password/reset", `{"token":"token","new_password":"password123"}`))
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("reset status = %d, want 404", recorder.Code)
	}
}

func TestForgotPassword(t *testing.T) {
	var input application.RequestPasswordResetInput
	service := &fakeService{
		requestPasswordResetFn: func(_ context.Context, in application.RequestPasswordResetInput) error {
			input = in
			return nil
		},
	}
	handler := newTestHandler(t, service, func(cfg *Config) {
		cfg.PasswordResetEnabled = true
	})

	request := jsonRequest(http.MethodPost, "/password/forgot", `{"email":" User@Example.COM "}`)
	request.Header.Set("User-Agent", "test-agent")
	recorder := serve(handler, request)
	if recorder.Code != http.StatusAccepted {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	if input.Email != "User@Example.COM" {
		t.Fatalf("email = %q", input.Email)
	}
	if input.UserAgent != "test-agent" || input.IP != "192.0.2.1" {
		t.Fatalf("meta = %q/%q", input.UserAgent, input.IP)
	}
	body := decodeBody[struct {
		Data messageData `json:"data"`
	}](t, recorder)
	if body.Data.Message == "" {
		t.Fatal("message is empty")
	}
}

func TestForgotPasswordValidation(t *testing.T) {
	handler := newTestHandler(t, &fakeService{}, func(cfg *Config) {
		cfg.PasswordResetEnabled = true
	})
	recorder := serve(handler, jsonRequest(http.MethodPost, "/password/forgot", `{"email":"bad"}`))
	if recorder.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d", recorder.Code)
	}
}

func TestResetPassword(t *testing.T) {
	var input application.ResetPasswordInput
	service := &fakeService{
		resetPasswordFn: func(_ context.Context, in application.ResetPasswordInput) error {
			input = in
			return nil
		},
	}
	handler := newTestHandler(t, service, func(cfg *Config) {
		cfg.PasswordResetEnabled = true
	})

	recorder := serve(handler, jsonRequest(http.MethodPost, "/password/reset", `{"token":" reset-token ","new_password":"newpassword123"}`))
	if recorder.Code != http.StatusNoContent {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	if input.Token != "reset-token" || input.NewPassword != "newpassword123" {
		t.Fatalf("input = %+v", input)
	}
	if cookie := responseCookie(t, recorder, "auth_session"); cookie == nil || cookie.MaxAge != -1 {
		t.Fatalf("cookie = %+v, want cleared session cookie", cookie)
	}
}

func TestResetPasswordInvalidToken(t *testing.T) {
	service := &fakeService{
		resetPasswordFn: func(context.Context, application.ResetPasswordInput) error {
			return apperrors.InvalidRequest("Invalid or expired password reset token")
		},
	}
	handler := newTestHandler(t, service, func(cfg *Config) {
		cfg.PasswordResetEnabled = true
	})

	recorder := serve(handler, jsonRequest(http.MethodPost, "/password/reset", `{"token":"token","new_password":"newpassword123"}`))
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d", recorder.Code)
	}
	body := decodeBody[errorEnvelope](t, recorder)
	if body.Error.Code != "invalid_request" {
		t.Fatalf("code = %q", body.Error.Code)
	}
}

func TestSessions(t *testing.T) {
	lastUsed := testNow.Add(-time.Minute)
	service := &fakeService{
		authenticateFn: func(context.Context, string) (application.AuthResult, error) {
			return testAuthResult(), nil
		},
		listSessionsFn: func(_ context.Context, userID, currentSessionID uuid.UUID) ([]application.SessionInfo, error) {
			if userID != testUserID || currentSessionID != testSessionID {
				t.Fatalf("identity = %v/%v", userID, currentSessionID)
			}
			return []application.SessionInfo{
				{ID: testSessionID, CreatedAt: testNow, LastUsedAt: &lastUsed, UserAgent: "agent", IP: "203.0.113.10", Current: true},
				{ID: uuid.MustParse("33333333-3333-7333-8333-333333333333"), CreatedAt: testNow.Add(-time.Hour)},
			}, nil
		},
	}
	handler := newTestHandler(t, service, nil)

	recorder := serve(handler, withCookie(httptest.NewRequest(http.MethodGet, "/sessions", nil), "auth_session", "raw-token"))
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d", recorder.Code)
	}
	body := decodeBody[sessionsEnvelope](t, recorder)
	if len(body.Data.Sessions) != 2 {
		t.Fatalf("sessions = %d", len(body.Data.Sessions))
	}
	if !body.Data.Sessions[0].Current || body.Data.Sessions[0].LastUsedAt == nil {
		t.Fatalf("first session = %+v", body.Data.Sessions[0])
	}
	if body.Data.Sessions[1].LastUsedAt != nil {
		t.Fatalf("second session last_used_at = %v, want null", body.Data.Sessions[1].LastUsedAt)
	}
}

func TestRevokeSession(t *testing.T) {
	otherID := uuid.MustParse("33333333-3333-7333-8333-333333333333")
	var revoked uuid.UUID
	service := &fakeService{
		authenticateFn: func(context.Context, string) (application.AuthResult, error) {
			return testAuthResult(), nil
		},
		revokeSessionFn: func(_ context.Context, userID, sessionID uuid.UUID) error {
			if userID != testUserID {
				t.Fatalf("user ID = %v", userID)
			}
			revoked = sessionID
			return nil
		},
	}
	handler := newTestHandler(t, service, nil)

	recorder := serve(handler, withCookie(
		httptest.NewRequest(http.MethodDelete, "/sessions/"+otherID.String(), nil),
		"auth_session", "raw-token",
	))
	if recorder.Code != http.StatusNoContent {
		t.Fatalf("status = %d", recorder.Code)
	}
	if revoked != otherID {
		t.Fatalf("revoked = %v", revoked)
	}
	if cookie := responseCookie(t, recorder, "auth_session"); cookie != nil {
		t.Fatalf("unexpected cleared cookie: %+v", cookie)
	}
}

func TestRevokeCurrentSessionClearsCookie(t *testing.T) {
	service := &fakeService{
		authenticateFn: func(context.Context, string) (application.AuthResult, error) {
			return testAuthResult(), nil
		},
		revokeSessionFn: func(context.Context, uuid.UUID, uuid.UUID) error {
			return nil
		},
	}
	handler := newTestHandler(t, service, nil)

	recorder := serve(handler, withCookie(
		httptest.NewRequest(http.MethodDelete, "/sessions/"+testSessionID.String(), nil),
		"auth_session", "raw-token",
	))
	if recorder.Code != http.StatusNoContent {
		t.Fatalf("status = %d", recorder.Code)
	}
	if cookie := responseCookie(t, recorder, "auth_session"); cookie == nil || cookie.MaxAge != -1 {
		t.Fatalf("cookie = %+v, want cleared session cookie", cookie)
	}
}

func TestRevokeSessionInvalidID(t *testing.T) {
	handler := newTestHandler(t, &fakeService{
		authenticateFn: func(context.Context, string) (application.AuthResult, error) {
			return testAuthResult(), nil
		},
	}, nil)

	recorder := serve(handler, withCookie(
		httptest.NewRequest(http.MethodDelete, "/sessions/not-a-uuid", nil),
		"auth_session", "raw-token",
	))
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d", recorder.Code)
	}
	body := decodeBody[errorEnvelope](t, recorder)
	if body.Error.Code != "not_found" {
		t.Fatalf("error code = %q", body.Error.Code)
	}
}

func TestCSRF(t *testing.T) {
	service := &fakeService{loginFn: func(context.Context, application.LoginInput) (application.AuthResult, error) {
		return testAuthResult(), nil
	}}
	handler := newTestHandler(t, service, func(cfg *Config) {
		cfg.CSRF = CSRFConfig{HeaderName: "X-CSRF-Token", CookieName: "csrf_token"}
	})

	recorder := serve(handler, httptest.NewRequest(http.MethodGet, "/csrf", nil))
	if recorder.Code != http.StatusNoContent {
		t.Fatalf("status = %d", recorder.Code)
	}
	csrf := responseCookie(t, recorder, "csrf_token")
	if csrf == nil {
		t.Fatal("csrf cookie is missing")
	}

	withoutHeader := jsonRequest(http.MethodPost, "/login", `{"email":"user@example.com","password":"password123"}`)
	withoutHeader.AddCookie(csrf)
	recorder = serve(handler, withoutHeader)
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status without header = %d", recorder.Code)
	}

	withHeader := jsonRequest(http.MethodPost, "/login", `{"email":"user@example.com","password":"password123"}`)
	withHeader.AddCookie(csrf)
	withHeader.Header.Set("X-CSRF-Token", csrf.Value)
	recorder = serve(handler, withHeader)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status with header = %d, body = %s", recorder.Code, recorder.Body.String())
	}
}

func TestRateLimit(t *testing.T) {
	service := &fakeService{loginFn: func(context.Context, application.LoginInput) (application.AuthResult, error) {
		return application.AuthResult{}, apperrors.Unauthorized("Invalid email or password")
	}}
	handler := newTestHandler(t, service, func(cfg *Config) {
		cfg.RateLimit = RateLimitConfig{
			Login:          RateLimitRule{PerMinute: 1, Burst: 1},
			Register:       RateLimitRule{PerMinute: 1, Burst: 1},
			PasswordChange: RateLimitRule{PerMinute: 1, Burst: 1},
		}
	})

	first := serve(handler, jsonRequest(http.MethodPost, "/login", `{"email":"user@example.com","password":"wrong"}`))
	if first.Code != http.StatusUnauthorized {
		t.Fatalf("first status = %d", first.Code)
	}

	second := serve(handler, jsonRequest(http.MethodPost, "/login", `{"email":"user@example.com","password":"wrong"}`))
	if second.Code != http.StatusTooManyRequests {
		t.Fatalf("second status = %d", second.Code)
	}
	if second.Header().Get("Retry-After") == "" {
		t.Fatal("Retry-After header is missing")
	}
}

func TestBodyLimit(t *testing.T) {
	handler := newTestHandler(t, &fakeService{}, func(cfg *Config) {
		cfg.MaxBodyBytes = 16
	})

	recorder := serve(handler, jsonRequest(http.MethodPost, "/login", `{"email":"user@example.com","password":"password123"}`))
	if recorder.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	body := decodeBody[errorEnvelope](t, recorder)
	if body.Error.Code != "payload_too_large" {
		t.Fatalf("error code = %q", body.Error.Code)
	}
}

func TestUnsupportedMediaType(t *testing.T) {
	handler := newTestHandler(t, &fakeService{}, nil)
	request := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(`{"email":"user@example.com"}`))
	request.Header.Set("Content-Type", "text/plain")

	recorder := serve(handler, request)
	if recorder.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("status = %d", recorder.Code)
	}
	body := decodeBody[errorEnvelope](t, recorder)
	if body.Error.Code != "unsupported_media_type" {
		t.Fatalf("error code = %q", body.Error.Code)
	}
}

func TestNotFoundAndMethodNotAllowed(t *testing.T) {
	handler := newTestHandler(t, &fakeService{}, nil)

	notFound := serve(handler, httptest.NewRequest(http.MethodGet, "/missing", nil))
	if notFound.Code != http.StatusNotFound {
		t.Fatalf("not found status = %d", notFound.Code)
	}
	if body := decodeBody[errorEnvelope](t, notFound); body.Error.Code != "not_found" {
		t.Fatalf("not found code = %q", body.Error.Code)
	}

	notAllowed := serve(handler, httptest.NewRequest(http.MethodPut, "/login", nil))
	if notAllowed.Code != http.StatusMethodNotAllowed {
		t.Fatalf("method not allowed status = %d", notAllowed.Code)
	}
	if body := decodeBody[errorEnvelope](t, notAllowed); body.Error.Code != "method_not_allowed" {
		t.Fatalf("method not allowed code = %q", body.Error.Code)
	}
}

func TestNoStoreHeader(t *testing.T) {
	handler := newTestHandler(t, &fakeService{}, nil)
	recorder := serve(handler, httptest.NewRequest(http.MethodGet, "/csrf", nil))

	if got := recorder.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}
}

func TestSecureHostCookie(t *testing.T) {
	service := &fakeService{loginFn: func(context.Context, application.LoginInput) (application.AuthResult, error) {
		return testAuthResult(), nil
	}}
	handler := newTestHandler(t, service, func(cfg *Config) {
		cfg.Cookie = CookieConfig{Secure: true}
	})

	recorder := serve(handler, jsonRequest(http.MethodPost, "/login", `{"email":"user@example.com","password":"password123"}`))
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d", recorder.Code)
	}
	cookie := responseCookie(t, recorder, "__Host-auth_session")
	if cookie == nil {
		t.Fatal("__Host-auth_session cookie is missing")
	}
	if !cookie.Secure || !cookie.HttpOnly {
		t.Fatalf("cookie attributes = %+v", cookie)
	}
}

func TestNewValidatesConfig(t *testing.T) {
	base := func() Config {
		return Config{
			Service:      &fakeService{},
			Clock:        clock.NewFake(testNow),
			Cookie:       CookieConfig{Name: "auth_session"},
			CSRF:         CSRFConfig{Disable: true},
			RateLimit:    RateLimitConfig{Disable: true},
			SessionTTL:   time.Hour,
			MaxBodyBytes: 1024,
		}
	}

	tests := []struct {
		name   string
		mutate func(*Config)
	}{
		{name: "missing service", mutate: func(cfg *Config) { cfg.Service = nil }},
		{name: "zero session TTL", mutate: func(cfg *Config) { cfg.SessionTTL = 0 }},
		{name: "zero body limit", mutate: func(cfg *Config) { cfg.MaxBodyBytes = 0 }},
		{name: "invalid cookie name", mutate: func(cfg *Config) { cfg.Cookie.Name = "bad name" }},
		{name: "host cookie without secure", mutate: func(cfg *Config) { cfg.Cookie = CookieConfig{Name: "__Host-auth_session"} }},
		{name: "same-site none without secure", mutate: func(cfg *Config) { cfg.Cookie.SameSite = http.SameSiteNoneMode }},
		{name: "invalid rate rule", mutate: func(cfg *Config) {
			cfg.RateLimit = RateLimitConfig{Login: RateLimitRule{PerMinute: 0, Burst: 0}}
		}},
		{name: "negative csrf max age", mutate: func(cfg *Config) {
			cfg.CSRF = CSRFConfig{CookieName: "csrf_token", MaxAge: -time.Second}
		}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			cfg := base()
			test.mutate(&cfg)
			if _, err := New(cfg); err == nil {
				t.Fatal("expected configuration error")
			}
		})
	}
}

func TestOptionalMiddleware(t *testing.T) {
	var calls int
	service := &fakeService{authenticateFn: func(context.Context, string) (application.AuthResult, error) {
		calls++
		return testAuthResult(), nil
	}}
	handler := newTestHandler(t, service, nil)
	middleware := handler.Middleware(identityTestHandler())

	anonymous := serve(middleware, httptest.NewRequest(http.MethodGet, "/", nil))
	if anonymous.Code != http.StatusNoContent {
		t.Fatalf("anonymous status = %d", anonymous.Code)
	}
	if calls != 0 {
		t.Fatalf("Authenticate calls = %d, want 0", calls)
	}

	authenticated := serve(middleware, withCookie(httptest.NewRequest(http.MethodGet, "/", nil), "auth_session", "raw-token"))
	if authenticated.Code != http.StatusOK {
		t.Fatalf("authenticated status = %d", authenticated.Code)
	}
	if got := authenticated.Header().Get("X-User-ID"); got != testUserID.String() {
		t.Fatalf("user ID = %q", got)
	}
	if calls != 1 {
		t.Fatalf("Authenticate calls = %d, want 1", calls)
	}
}

func TestOptionalMiddlewareInvalidTokenIsAnonymous(t *testing.T) {
	service := &fakeService{authenticateFn: func(context.Context, string) (application.AuthResult, error) {
		return application.AuthResult{}, apperrors.Unauthorized("Authentication required")
	}}
	handler := newTestHandler(t, service, nil)

	recorder := serve(
		handler.Middleware(identityTestHandler()),
		withCookie(httptest.NewRequest(http.MethodGet, "/", nil), "auth_session", "stale"),
	)
	if recorder.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want anonymous 204", recorder.Code)
	}
	cookie := responseCookie(t, recorder, "auth_session")
	if cookie == nil || cookie.MaxAge != -1 {
		t.Fatalf("cookie = %+v, want cleared session cookie", cookie)
	}
}

func TestOptionalMiddlewareInternalErrorIsAnonymous(t *testing.T) {
	service := &fakeService{authenticateFn: func(context.Context, string) (application.AuthResult, error) {
		return application.AuthResult{}, stderrors.New("database failed")
	}}
	handler := newTestHandler(t, service, nil)

	recorder := serve(
		handler.Middleware(identityTestHandler()),
		withCookie(httptest.NewRequest(http.MethodGet, "/", nil), "auth_session", "raw-token").WithContext(logger.WithLogger(context.Background(), logger.Nop())),
	)
	if recorder.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want anonymous 204", recorder.Code)
	}
}

func TestRequireAuth(t *testing.T) {
	var calls int
	service := &fakeService{authenticateFn: func(context.Context, string) (application.AuthResult, error) {
		calls++
		return testAuthResult(), nil
	}}
	handler := newTestHandler(t, service, nil)
	required := handler.RequireAuth(identityTestHandler())

	anonymous := serve(required, httptest.NewRequest(http.MethodGet, "/", nil))
	if anonymous.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous status = %d", anonymous.Code)
	}
	if cookie := responseCookie(t, anonymous, "auth_session"); cookie == nil || cookie.MaxAge != -1 {
		t.Fatalf("cookie = %+v, want cleared session cookie", cookie)
	}
	if calls != 0 {
		t.Fatalf("Authenticate calls = %d, want 0", calls)
	}

	authenticated := serve(required, withCookie(httptest.NewRequest(http.MethodGet, "/", nil), "auth_session", "raw-token"))
	if authenticated.Code != http.StatusOK {
		t.Fatalf("authenticated status = %d", authenticated.Code)
	}
	if got := authenticated.Header().Get("X-User-ID"); got != testUserID.String() {
		t.Fatalf("user ID = %q", got)
	}
}

func TestRequireAuthUsesResolvedIdentity(t *testing.T) {
	var calls int
	service := &fakeService{authenticateFn: func(context.Context, string) (application.AuthResult, error) {
		calls++
		return testAuthResult(), nil
	}}
	handler := newTestHandler(t, service, nil)
	wrapped := handler.Middleware(handler.RequireAuth(identityTestHandler()))

	recorder := serve(wrapped, withCookie(httptest.NewRequest(http.MethodGet, "/", nil), "auth_session", "raw-token"))
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d", recorder.Code)
	}
	if calls != 1 {
		t.Fatalf("Authenticate calls = %d, want 1", calls)
	}
}

func TestRequireAuthInvalidToken(t *testing.T) {
	service := &fakeService{authenticateFn: func(context.Context, string) (application.AuthResult, error) {
		return application.AuthResult{}, apperrors.Unauthorized("Authentication required")
	}}
	handler := newTestHandler(t, service, nil)

	recorder := serve(
		handler.RequireAuth(identityTestHandler()),
		withCookie(httptest.NewRequest(http.MethodGet, "/", nil), "auth_session", "stale"),
	)
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d", recorder.Code)
	}
	if cookie := responseCookie(t, recorder, "auth_session"); cookie == nil || cookie.MaxAge != -1 {
		t.Fatalf("cookie = %+v, want cleared session cookie", cookie)
	}
}

func identityTestHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		current, ok := identity.From(r.Context())
		if !ok {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		w.Header().Set("X-User-ID", current.User.ID.String())
		w.WriteHeader(http.StatusOK)
	})
}

func newTestHandler(t *testing.T, service Service, mutate func(*Config)) *Handler {
	t.Helper()

	cfg := Config{
		Service:      service,
		Clock:        clock.NewFake(testNow),
		Cookie:       CookieConfig{Name: "auth_session", SameSite: http.SameSiteLaxMode},
		CSRF:         CSRFConfig{Disable: true},
		RateLimit:    RateLimitConfig{Disable: true},
		SessionTTL:   time.Hour,
		MaxBodyBytes: 1024,
	}
	if mutate != nil {
		mutate(&cfg)
	}

	handler, err := New(cfg)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	return handler
}

func testAuthResult() application.AuthResult {
	email, err := values.NewEmail("user@example.com")
	if err != nil {
		panic("test: invalid email: " + err.Error())
	}

	return application.AuthResult{
		User: domain.User{
			ID:        testUserID,
			Email:     email,
			Role:      domain.RoleUser,
			Status:    domain.UserStatusActive,
			CreatedAt: testNow,
		},
		Session:  domain.Session{ID: testSessionID, UserID: testUserID},
		RawToken: "raw-token",
	}
}

func jsonRequest(method, target, body string) *http.Request {
	request := httptest.NewRequest(method, target, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	return request
}

func withCookie(request *http.Request, name, value string) *http.Request {
	request.AddCookie(&http.Cookie{Name: name, Value: value})
	return request
}

func serve(handler http.Handler, request *http.Request) *httptest.ResponseRecorder {
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

func responseCookie(t *testing.T, recorder *httptest.ResponseRecorder, name string) *http.Cookie {
	t.Helper()

	for _, cookie := range recorder.Result().Cookies() {
		if cookie.Name == name {
			return cookie
		}
	}
	return nil
}

func decodeBody[T any](t *testing.T, recorder *httptest.ResponseRecorder) T {
	t.Helper()

	var value T
	if err := json.Unmarshal(recorder.Body.Bytes(), &value); err != nil {
		t.Fatalf("decode response: %v (body: %s)", err, recorder.Body.String())
	}
	return value
}

func hasDetail(details []errorDetail, field, code string) bool {
	for _, detail := range details {
		if detail.Field == field && detail.Code == code {
			return true
		}
	}
	return false
}

type userEnvelope struct {
	Data userData `json:"data"`
}

type sessionsEnvelope struct {
	Data sessionsData `json:"data"`
}

type errorEnvelope struct {
	Error struct {
		Code    string        `json:"code"`
		Message string        `json:"message"`
		Details []errorDetail `json:"details"`
	} `json:"error"`
}

type errorDetail struct {
	Field string `json:"field"`
	Code  string `json:"code"`
}
