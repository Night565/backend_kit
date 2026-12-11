package auth_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/core/clock"
	"github.com/Night565/backend_kit/core/database"
	"github.com/Night565/backend_kit/core/logger"
	kitmigrations "github.com/Night565/backend_kit/core/migrations"
	"github.com/Night565/backend_kit/modules/auth"
	authmigrations "github.com/Night565/backend_kit/modules/auth/migrations"
)

func TestHTTPFlow(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}

	ctx := context.Background()
	admin, err := database.OpenSQL(dsn)
	if err != nil {
		t.Fatalf("open admin database: %v", err)
	}
	defer func() { _ = admin.Close() }()

	schema := "auth_flow_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:16]
	if _, err := admin.ExecContext(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatalf("create schema: %v", err)
	}
	defer func() {
		_, _ = admin.ExecContext(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
	}()

	testDSN, err := dsnWithSearchPath(dsn, schema)
	if err != nil {
		t.Fatalf("build dsn: %v", err)
	}

	migrationDB, err := database.OpenSQL(testDSN)
	if err != nil {
		t.Fatalf("open migration database: %v", err)
	}
	defer func() { _ = migrationDB.Close() }()

	runner, err := kitmigrations.New(migrationDB, authmigrations.FS, kitmigrations.Config{}, logger.Nop())
	if err != nil {
		t.Fatalf("create migration runner: %v", err)
	}
	if _, err := runner.Up(ctx); err != nil {
		t.Fatalf("apply migrations: %v", err)
	}

	pool, err := database.Open(ctx, database.Config{DSN: testDSN})
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}
	defer pool.Close()

	module, err := auth.New(auth.Config{
		DB:           pool,
		Logger:       logger.Nop(),
		Clock:        clock.New(),
		Registration: auth.RegistrationOpen,
		BcryptCost:   10,
		CSRF:         auth.CSRFConfig{Disable: true},
		RateLimit:    auth.RateLimitConfig{Disable: true},
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	handler := module.Handler()

	email := "flow-" + uuid.NewString() + "@example.com"
	password := "password123"
	newPassword := "newpassword123"

	recorder := request(t, handler, http.MethodPost, "/register", credentials(email, password), nil)
	if recorder.Code != http.StatusCreated {
		t.Fatalf("register status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	registerCookie := cookie(t, recorder, "auth_session")

	recorder = request(t, handler, http.MethodGet, "/me", "", registerCookie)
	if recorder.Code != http.StatusOK {
		t.Fatalf("me status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	if got := decodeEmail(t, recorder); got != email {
		t.Fatalf("me email = %q, want %q", got, email)
	}

	recorder = request(t, handler, http.MethodPost, "/login", credentials(email, password), nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("login status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	loginCookie := cookie(t, recorder, "auth_session")

	changeBody := fmt.Sprintf(`{"current_password":%q,"new_password":%q}`, password, newPassword)
	recorder = request(t, handler, http.MethodPost, "/password/change", changeBody, loginCookie)
	if recorder.Code != http.StatusNoContent {
		t.Fatalf("password change status = %d, body = %s", recorder.Code, recorder.Body.String())
	}

	recorder = request(t, handler, http.MethodPost, "/login", credentials(email, password), nil)
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("old password status = %d, want 401", recorder.Code)
	}

	recorder = request(t, handler, http.MethodPost, "/login", credentials(email, newPassword), nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("new password status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	newPasswordCookie := cookie(t, recorder, "auth_session")

	expectedIdentity, err := module.AuthenticateToken(ctx, loginCookie.Value)
	if err != nil {
		t.Fatalf("AuthenticateToken() error = %v", err)
	}

	protected := module.Middleware(module.RequireAuth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		current, ok := auth.IdentityFromContext(r.Context())
		if !ok {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		_, _ = fmt.Fprintf(w, "%s|%s|%s", current.UserID, current.SessionID, current.Role)
	})))

	recorder = request(t, protected, http.MethodGet, "/", "", loginCookie)
	if recorder.Code != http.StatusOK {
		t.Fatalf("protected status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	expectedBody := fmt.Sprintf("%s|%s|%s", expectedIdentity.UserID, expectedIdentity.SessionID, expectedIdentity.Role)
	if recorder.Body.String() != expectedBody {
		t.Fatalf("identity = %q, want %q", recorder.Body.String(), expectedBody)
	}

	recorder = request(t, protected, http.MethodGet, "/", "", nil)
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous protected status = %d, want 401", recorder.Code)
	}

	recorder = request(t, handler, http.MethodPost, "/logout-all", "", newPasswordCookie)
	if recorder.Code != http.StatusNoContent {
		t.Fatalf("logout-all status = %d", recorder.Code)
	}

	recorder = request(t, handler, http.MethodGet, "/me", "", newPasswordCookie)
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("me after logout-all status = %d, want 401", recorder.Code)
	}

	adminEmail := "admin-" + uuid.NewString() + "@example.com"
	adminUser, err := module.CreateUser(ctx, auth.CreateUserInput{
		Email:    adminEmail,
		Password: password,
		Role:     auth.RoleAdmin,
	})
	if err != nil {
		t.Fatalf("CreateUser() error = %v", err)
	}
	if adminUser.Role != auth.RoleAdmin {
		t.Fatalf("admin role = %q, want %q", adminUser.Role, auth.RoleAdmin)
	}

	recorder = request(t, handler, http.MethodPost, "/login", credentials(adminEmail, password), nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("admin login status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
}

func credentials(email, password string) string {
	return fmt.Sprintf(`{"email":%q,"password":%q}`, email, password)
}

func request(t *testing.T, handler http.Handler, method, target, body string, session *http.Cookie) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequest(method, target, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if session != nil {
		req.AddCookie(session)
	}

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, req)
	return recorder
}

func cookie(t *testing.T, recorder *httptest.ResponseRecorder, name string) *http.Cookie {
	t.Helper()

	for _, candidate := range recorder.Result().Cookies() {
		if candidate.Name == name {
			return candidate
		}
	}
	t.Fatalf("cookie %q is missing", name)
	return nil
}

func decodeEmail(t *testing.T, recorder *httptest.ResponseRecorder) string {
	t.Helper()

	var body struct {
		Data struct {
			User struct {
				Email string `json:"email"`
			} `json:"user"`
		} `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	return body.Data.User.Email
}

func dsnWithSearchPath(dsn, schema string) (string, error) {
	parsed, err := url.Parse(dsn)
	if err != nil {
		return "", err
	}
	query := parsed.Query()
	query.Set("search_path", schema)
	parsed.RawQuery = query.Encode()
	return parsed.String(), nil
}
