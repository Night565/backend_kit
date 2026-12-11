package access_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/core/clock"
	"github.com/Night565/backend_kit/core/database"
	"github.com/Night565/backend_kit/core/logger"
	kitmigrations "github.com/Night565/backend_kit/core/migrations"
	"github.com/Night565/backend_kit/modules/access"
	accessmigrations "github.com/Night565/backend_kit/modules/access/migrations"
	"github.com/Night565/backend_kit/modules/auth"
	authmigrations "github.com/Night565/backend_kit/modules/auth/migrations"
)

type captureAuditor struct {
	mu     sync.Mutex
	events []access.AuditEvent
}

func (a *captureAuditor) Record(_ context.Context, event access.AuditEvent) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.events = append(a.events, event)
}

func (a *captureAuditor) recorded() []access.AuditEvent {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]access.AuditEvent(nil), a.events...)
}

func TestHTTPFlow(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}

	ctx := context.Background()
	adminDB, err := database.OpenSQL(dsn)
	if err != nil {
		t.Fatalf("open admin database: %v", err)
	}
	defer func() { _ = adminDB.Close() }()

	schema := "access_flow_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:16]
	if _, err := adminDB.ExecContext(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatalf("create schema: %v", err)
	}
	defer func() {
		_, _ = adminDB.ExecContext(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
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

	runner, err := kitmigrations.NewMulti(migrationDB, []kitmigrations.Source{
		{Name: "auth", FS: authmigrations.FS},
		{Name: "access", FS: accessmigrations.FS},
	}, kitmigrations.Config{}, logger.Nop())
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

	clk := clock.NewFake(time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC))
	authModule, err := auth.New(auth.Config{
		DB:         pool,
		Logger:     logger.Nop(),
		Clock:      clk,
		BcryptCost: 10,
		CSRF:       auth.CSRFConfig{Disable: true},
		RateLimit:  auth.RateLimitConfig{Disable: true},
	})
	if err != nil {
		t.Fatalf("auth.New() error = %v", err)
	}

	auditor := &captureAuditor{}
	accessModule, err := access.New(access.Config{
		DB:      pool,
		Logger:  logger.Nop(),
		Clock:   clk,
		CSRF:    access.CSRFConfig{Disable: true},
		Auditor: auditor,
	})
	if err != nil {
		t.Fatalf("access.New() error = %v", err)
	}

	password := "password123"
	adminEmail := "admin-" + uuid.NewString() + "@example.com"
	if _, err := authModule.CreateUser(ctx, auth.CreateUserInput{
		Email:    adminEmail,
		Password: password,
		Role:     auth.RoleAdmin,
	}); err != nil {
		t.Fatalf("CreateUser(admin) error = %v", err)
	}

	handler := authModule.Middleware(accessModule.Handler())
	adminCookie := login(t, authModule.Handler(), adminEmail, password)

	recorder := request(handler, http.MethodGet, "/me", "", adminCookie, nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("admin me status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	var me struct {
		Data struct {
			Superuser   bool     `json:"superuser"`
			Permissions []string `json:"permissions"`
		} `json:"data"`
	}
	decode(t, recorder, &me)
	if !me.Data.Superuser {
		t.Fatal("admin superuser = false, want true")
	}

	recorder = request(handler, http.MethodGet, "/permissions", "", adminCookie, nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("get permissions status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	etag := recorder.Header().Get("ETag")
	if etag != `"1"` {
		t.Fatalf("etag = %q, want \"1\"", etag)
	}

	recorder = request(handler, http.MethodPut, "/permissions",
		`{"permissions":["content.article.read","media.asset.upload"]}`,
		adminCookie,
		map[string]string{"If-Match": etag},
	)
	if recorder.Code != http.StatusOK {
		t.Fatalf("update permissions status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	if got := recorder.Header().Get("ETag"); got != `"2"` {
		t.Fatalf("updated etag = %q, want \"2\"", got)
	}

	recorder = request(handler, http.MethodPut, "/permissions",
		`{"permissions":[]}`,
		adminCookie,
		map[string]string{"If-Match": etag},
	)
	if recorder.Code != http.StatusPreconditionFailed {
		t.Fatalf("stale update status = %d, want 412", recorder.Code)
	}

	events := auditor.recorded()
	if len(events) != 1 {
		t.Fatalf("audit events = %d, want 1", len(events))
	}
	if len(events[0].Added) != 2 || events[0].Version != 2 {
		t.Fatalf("audit event = %+v", events[0])
	}

	userEmail := "user-" + uuid.NewString() + "@example.com"
	if _, err := authModule.CreateUser(ctx, auth.CreateUserInput{
		Email:    userEmail,
		Password: password,
	}); err != nil {
		t.Fatalf("CreateUser(user) error = %v", err)
	}
	userCookie := login(t, authModule.Handler(), userEmail, password)

	recorder = request(handler, http.MethodGet, "/me", "", userCookie, nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("user me status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	decode(t, recorder, &me)
	if me.Data.Superuser {
		t.Fatal("user superuser = true, want false")
	}
	if len(me.Data.Permissions) != 2 {
		t.Fatalf("user permissions = %v", me.Data.Permissions)
	}

	recorder = request(handler, http.MethodGet, "/permissions", "", userCookie, nil)
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("user get permissions status = %d, want 403", recorder.Code)
	}

	recorder = request(handler, http.MethodGet, "/me", "", nil, nil)
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous me status = %d, want 401", recorder.Code)
	}
}

func login(t *testing.T, handler http.Handler, email, password string) *http.Cookie {
	t.Helper()

	body := fmt.Sprintf(`{"email":%q,"password":%q}`, email, password)
	recorder := request(handler, http.MethodPost, "/login", body, nil, nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("login status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	return cookie(t, recorder, "auth_session")
}

func request(handler http.Handler, method, target, body string, session *http.Cookie, headers map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	req = req.WithContext(logger.WithLogger(req.Context(), logger.Nop()))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	for key, value := range headers {
		req.Header.Set(key, value)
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

func decode(t *testing.T, recorder *httptest.ResponseRecorder, dst any) {
	t.Helper()

	if err := json.NewDecoder(recorder.Body).Decode(dst); err != nil {
		t.Fatalf("decode response: %v", err)
	}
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
