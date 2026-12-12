package notifications_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/Night565/backend_kit/core/clock"
	"github.com/Night565/backend_kit/core/database"
	"github.com/Night565/backend_kit/core/events"
	"github.com/Night565/backend_kit/core/logger"
	kitmigrations "github.com/Night565/backend_kit/core/migrations"
	"github.com/Night565/backend_kit/modules/access"
	accessmigrations "github.com/Night565/backend_kit/modules/access/migrations"
	"github.com/Night565/backend_kit/modules/auth"
	authmigrations "github.com/Night565/backend_kit/modules/auth/migrations"
	"github.com/Night565/backend_kit/modules/notifications"
	notificationsmigrations "github.com/Night565/backend_kit/modules/notifications/migrations"
)

type testSender struct {
	mu       sync.Mutex
	fail     bool
	messages []notifications.Message
}

func (s *testSender) Send(_ context.Context, message notifications.Message) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.fail {
		return context.DeadlineExceeded
	}
	s.messages = append(s.messages, message)
	return nil
}

func (s *testSender) setFail(value bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fail = value
}

func (s *testSender) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.messages)
}

type submissionEvent struct {
	FormTitle string         `json:"form_title"`
	Data      map[string]any `json:"data"`
}

func (submissionEvent) EventName() string { return "forms.submission.created" }

func TestNotificationsFlow(t *testing.T) {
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

	schema := "notifications_flow_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:16]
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
		{Name: "notifications", FS: notificationsmigrations.FS},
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

	log := logger.Nop()
	clk := clock.New()
	authModule, err := auth.New(auth.Config{
		DB:           pool,
		Logger:       log,
		Clock:        clk,
		Registration: auth.RegistrationClosed,
		BcryptCost:   10,
		CSRF:         auth.CSRFConfig{Disable: true},
		RateLimit:    auth.RateLimitConfig{Disable: true},
		MaxBodyBytes: 8192,
	})
	if err != nil {
		t.Fatalf("auth.New() error = %v", err)
	}
	accessModule, err := access.New(access.Config{
		DB:     pool,
		Logger: log,
		Clock:  clk,
		CSRF:   access.CSRFConfig{Disable: true},
	})
	if err != nil {
		t.Fatalf("access.New() error = %v", err)
	}

	bus := events.NewBus(log)
	sender := &testSender{}
	module, err := notifications.New(notifications.Config{
		DB:     pool,
		Logger: log,
		Clock:  clk,
		Access: accessModule,
		Bus:    bus,
		Events: []string{"forms.submission.created"},
		Sender: sender,
		From:   "no-reply@example.com",
		Worker: notifications.WorkerConfig{
			Disable:     true,
			MaxAttempts: 1,
		},
		CSRF: notifications.CSRFConfig{Disable: true},
	})
	if err != nil {
		t.Fatalf("notifications.New() error = %v", err)
	}
	defer func() {
		if err := module.Close(); err != nil {
			t.Errorf("Close() error = %v", err)
		}
	}()

	router := chi.NewRouter()
	router.Use(authModule.Middleware)
	router.Mount("/api/v1/auth", authModule.Handler())
	router.Mount("/api/v1/access", accessModule.Handler())
	router.Mount("/api/v1/notifications", module.Handler())
	server := httptest.NewServer(router)
	defer server.Close()

	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("create cookie jar: %v", err)
	}
	client := &http.Client{Jar: jar, Timeout: 10 * time.Second}

	const email = "admin@example.com"
	const password = "password123"
	if _, err := authModule.CreateUser(ctx, auth.CreateUserInput{
		Email:    email,
		Password: password,
		Role:     auth.RoleAdmin,
	}); err != nil {
		t.Fatalf("CreateUser() error = %v", err)
	}
	login(t, client, server.URL, email, password)

	templateBody := `{
		"key":"forms.contact",
		"name":"Contact",
		"subject":"New submission: {{ .form_title }}",
		"text_body":"Email: {{ .data.email }}\nName: {{ .data.name }}",
		"html_body":"<p>{{ .data.name }}</p>"
	}`
	templateResponse := request(t, client, http.MethodPost, server.URL+"/api/v1/notifications/templates", templateBody)
	if templateResponse.StatusCode != http.StatusCreated {
		t.Fatalf("create template status = %d, body = %s", templateResponse.StatusCode, readBody(t, templateResponse))
	}
	templateETag := templateResponse.Header.Get("ETag")
	var createdTemplate struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	decodeJSON(t, templateResponse, &createdTemplate)
	_ = templateResponse.Body.Close()
	if templateETag == "" || createdTemplate.Data.ID == "" {
		t.Fatalf("template = %+v, etag = %q", createdTemplate.Data, templateETag)
	}

	ruleBody := `{
		"name":"Contact admin",
		"event_name":"forms.submission.created",
		"template_key":"forms.contact",
		"recipients":{"static":["ops@example.com"],"event_paths":["data.email"]}
	}`
	ruleResponse := request(t, client, http.MethodPost, server.URL+"/api/v1/notifications/rules", ruleBody)
	if ruleResponse.StatusCode != http.StatusCreated {
		t.Fatalf("create rule status = %d, body = %s", ruleResponse.StatusCode, readBody(t, ruleResponse))
	}
	_ = ruleResponse.Body.Close()

	if err := bus.Publish(ctx, submissionEvent{
		FormTitle: "Contact",
		Data:      map[string]any{"email": "alice@example.com", "name": "Alice"},
	}); err != nil {
		t.Fatalf("Publish() error = %v", err)
	}

	result, err := module.ProcessOnce(ctx)
	if err != nil {
		t.Fatalf("ProcessOnce() error = %v", err)
	}
	if result.Sent != 2 || sender.count() != 2 {
		t.Fatalf("result = %+v, sent = %d", result, sender.count())
	}

	listResponse := request(t, client, http.MethodGet, server.URL+"/api/v1/notifications/deliveries?status=sent&limit=10", "")
	if listResponse.StatusCode != http.StatusOK {
		t.Fatalf("list status = %d, body = %s", listResponse.StatusCode, readBody(t, listResponse))
	}
	var listed struct {
		Data struct {
			Deliveries []struct {
				ID     string `json:"id"`
				Status string `json:"status"`
			} `json:"deliveries"`
		} `json:"data"`
	}
	decodeJSON(t, listResponse, &listed)
	_ = listResponse.Body.Close()
	if len(listed.Data.Deliveries) != 2 {
		t.Fatalf("deliveries = %+v", listed.Data.Deliveries)
	}

	pageResponse := request(t, client, http.MethodGet,
		server.URL+"/api/v1/notifications/deliveries?status=sent&limit=1", "")
	if pageResponse.StatusCode != http.StatusOK {
		t.Fatalf("page status = %d, body = %s", pageResponse.StatusCode, readBody(t, pageResponse))
	}
	var page struct {
		Data       json.RawMessage `json:"data"`
		Pagination struct {
			NextCursor *string `json:"next_cursor"`
		} `json:"pagination"`
	}
	decodeJSON(t, pageResponse, &page)
	_ = pageResponse.Body.Close()
	if page.Pagination.NextCursor == nil || *page.Pagination.NextCursor == "" {
		t.Fatal("next_cursor is empty")
	}
	nextResponse := request(t, client, http.MethodGet,
		server.URL+"/api/v1/notifications/deliveries?status=sent&limit=1&cursor="+url.QueryEscape(*page.Pagination.NextCursor), "")
	if nextResponse.StatusCode != http.StatusOK {
		t.Fatalf("next page status = %d, body = %s", nextResponse.StatusCode, readBody(t, nextResponse))
	}
	var next struct {
		Data struct {
			Deliveries []struct {
				ID string `json:"id"`
			} `json:"deliveries"`
		} `json:"data"`
	}
	decodeJSON(t, nextResponse, &next)
	_ = nextResponse.Body.Close()
	if len(next.Data.Deliveries) != 1 {
		t.Fatalf("next page deliveries = %+v", next.Data.Deliveries)
	}

	detailResponse := request(t, client, http.MethodGet,
		server.URL+"/api/v1/notifications/deliveries/"+listed.Data.Deliveries[0].ID, "")
	if detailResponse.StatusCode != http.StatusOK {
		t.Fatalf("detail status = %d, body = %s", detailResponse.StatusCode, readBody(t, detailResponse))
	}
	var detail struct {
		Data struct {
			Subject string `json:"subject"`
			Text    string `json:"text"`
		} `json:"data"`
	}
	decodeJSON(t, detailResponse, &detail)
	_ = detailResponse.Body.Close()
	if !strings.Contains(detail.Data.Subject, "New submission: Contact") {
		t.Fatalf("subject = %q", detail.Data.Subject)
	}
	if !strings.Contains(detail.Data.Text, "alice@example.com") {
		t.Fatalf("text = %q", detail.Data.Text)
	}

	sender.setFail(true)
	if err := bus.Publish(ctx, submissionEvent{
		FormTitle: "Contact",
		Data:      map[string]any{"email": "bob@example.com", "name": "Bob"},
	}); err != nil {
		t.Fatalf("Publish() failed event error = %v", err)
	}
	result, err = module.ProcessOnce(ctx)
	if err != nil {
		t.Fatalf("failed ProcessOnce() error = %v", err)
	}
	if result.Failed != 2 {
		t.Fatalf("failed result = %+v", result)
	}

	failedResponse := request(t, client, http.MethodGet,
		server.URL+"/api/v1/notifications/deliveries?status=failed&limit=10", "")
	if failedResponse.StatusCode != http.StatusOK {
		t.Fatalf("failed list status = %d, body = %s", failedResponse.StatusCode, readBody(t, failedResponse))
	}
	var failed struct {
		Data struct {
			Deliveries []struct {
				ID string `json:"id"`
			} `json:"deliveries"`
		} `json:"data"`
	}
	decodeJSON(t, failedResponse, &failed)
	_ = failedResponse.Body.Close()
	if len(failed.Data.Deliveries) != 2 {
		t.Fatalf("failed deliveries = %+v", failed.Data.Deliveries)
	}

	retryResponse := request(t, client, http.MethodPost,
		server.URL+"/api/v1/notifications/deliveries/"+failed.Data.Deliveries[0].ID+"/retry", "")
	if retryResponse.StatusCode != http.StatusOK {
		t.Fatalf("retry status = %d, body = %s", retryResponse.StatusCode, readBody(t, retryResponse))
	}
	_ = retryResponse.Body.Close()

	sender.setFail(false)
	result, err = module.ProcessOnce(ctx)
	if err != nil {
		t.Fatalf("retry ProcessOnce() error = %v", err)
	}
	if result.Sent != 1 {
		t.Fatalf("retry result = %+v", result)
	}

	updateBody := `{
		"name":"Contact updated",
		"subject":"Updated: {{ .form_title }}",
		"text_body":"Updated {{ .data.email }}"
	}`
	updateResponse := requestWithETag(t, client, http.MethodPut,
		server.URL+"/api/v1/notifications/templates/"+createdTemplate.Data.ID, updateBody, templateETag)
	if updateResponse.StatusCode != http.StatusOK {
		t.Fatalf("update template status = %d, body = %s", updateResponse.StatusCode, readBody(t, updateResponse))
	}
	_ = updateResponse.Body.Close()

	staleResponse := requestWithETag(t, client, http.MethodPut,
		server.URL+"/api/v1/notifications/templates/"+createdTemplate.Data.ID, updateBody, templateETag)
	if staleResponse.StatusCode != http.StatusPreconditionFailed {
		t.Fatalf("stale update status = %d, want 412", staleResponse.StatusCode)
	}
	_ = staleResponse.Body.Close()

	cleanup, err := module.Cleanup(ctx, notifications.CleanupOptions{
		Batch:     100,
		Retention: time.Nanosecond,
	})
	if err != nil {
		t.Fatalf("Cleanup() error = %v", err)
	}
	if cleanup.Deliveries != 4 {
		t.Fatalf("cleanup = %+v", cleanup)
	}

	ids, err := module.Enqueue(ctx, notifications.EnqueueRequest{
		TemplateKey: "forms.contact",
		To:          []notifications.Address{{Email: "carol@example.com"}},
		Data: map[string]any{
			"form_title": "Contact",
			"data":       map[string]any{"email": "carol@example.com"},
		},
	})
	if err != nil {
		t.Fatalf("Enqueue() error = %v", err)
	}
	if len(ids) != 1 {
		t.Fatalf("ids = %v", ids)
	}
	if _, err := module.ProcessOnce(ctx); err != nil {
		t.Fatalf("ProcessOnce() direct error = %v", err)
	}

	cleanup, err = notifications.Cleanup(ctx, notifications.CleanupConfig{
		DB:        pool,
		Logger:    log,
		Clock:     clk,
		Retention: time.Nanosecond,
	}, notifications.CleanupOptions{Batch: 100})
	if err != nil {
		t.Fatalf("top-level Cleanup() error = %v", err)
	}
	if cleanup.Deliveries != 1 {
		t.Fatalf("top-level cleanup = %+v", cleanup)
	}

	resetTemplateResponse := request(t, client, http.MethodPost, server.URL+"/api/v1/notifications/templates", `{
		"key":"auth.password_reset",
		"name":"Password reset",
		"subject":"Reset your password",
		"text_body":"Open {{ .reset_url }}",
		"html_body":"<a href=\"{{ .reset_url }}\">reset</a>"
	}`)
	if resetTemplateResponse.StatusCode != http.StatusCreated {
		t.Fatalf("reset template status = %d, body = %s", resetTemplateResponse.StatusCode, readBody(t, resetTemplateResponse))
	}
	_ = resetTemplateResponse.Body.Close()

	const rawResetToken = "raw-reset-token-should-not-be-persisted"
	if err := module.SendDirect(ctx, notifications.EnqueueRequest{
		TemplateKey: "auth.password_reset",
		To:          []notifications.Address{{Email: "user@example.com"}},
		EventName:   "auth.password_reset.requested",
		Data:        map[string]any{"reset_url": "https://example.com/reset?token=" + rawResetToken},
	}); err != nil {
		t.Fatalf("SendDirect() error = %v", err)
	}

	var leaked int
	if err := pool.QueryRow(ctx, `
		SELECT count(*)
		FROM notifications_deliveries
		WHERE body_text LIKE '%' || $1 || '%' OR body_html LIKE '%' || $1 || '%'`,
		rawResetToken).Scan(&leaked); err != nil {
		t.Fatalf("query reset token: %v", err)
	}
	if leaked != 0 {
		t.Fatalf("reset token leaked into %d deliveries", leaked)
	}
}

func login(t *testing.T, client *http.Client, baseURL, email, password string) {
	t.Helper()
	payload, err := json.Marshal(map[string]string{"email": email, "password": password})
	if err != nil {
		t.Fatalf("encode login: %v", err)
	}
	request, err := http.NewRequest(http.MethodPost, baseURL+"/api/v1/auth/login", bytes.NewReader(payload))
	if err != nil {
		t.Fatalf("create login request: %v", err)
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := client.Do(request)
	if err != nil {
		t.Fatalf("login request: %v", err)
	}
	if response.StatusCode != http.StatusOK {
		t.Fatalf("login status = %d, body = %s", response.StatusCode, readBody(t, response))
	}
	_ = response.Body.Close()
}

func request(t *testing.T, client *http.Client, method, target, body string) *http.Response {
	t.Helper()
	return requestWithETag(t, client, method, target, body, "")
}

func requestWithETag(t *testing.T, client *http.Client, method, target, body, etag string) *http.Response {
	t.Helper()
	var reader *strings.Reader
	if body == "" {
		reader = strings.NewReader("")
	} else {
		reader = strings.NewReader(body)
	}
	request, err := http.NewRequest(method, target, reader)
	if err != nil {
		t.Fatalf("create request: %v", err)
	}
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	if etag != "" {
		request.Header.Set("If-Match", etag)
	}
	response, err := client.Do(request)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	return response
}

func decodeJSON(t *testing.T, response *http.Response, dst any) {
	t.Helper()
	defer func() { _ = response.Body.Close() }()
	if err := json.NewDecoder(response.Body).Decode(dst); err != nil {
		t.Fatalf("decode response: %v", err)
	}
}

func readBody(t *testing.T, response *http.Response) string {
	t.Helper()
	defer func() { _ = response.Body.Close() }()
	var buffer bytes.Buffer
	if _, err := buffer.ReadFrom(response.Body); err != nil {
		t.Fatalf("read body: %v", err)
	}
	return buffer.String()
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
