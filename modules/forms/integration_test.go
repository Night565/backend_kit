package forms_test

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
	"github.com/Night565/backend_kit/modules/forms"
	formsmigrations "github.com/Night565/backend_kit/modules/forms/migrations"
)

func TestFormsFlow(t *testing.T) {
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

	schema := "forms_flow_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:16]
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
		{Name: "forms", FS: formsmigrations.FS},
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
		CSRF:         auth.CSRFConfig{Disable: false},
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
		CSRF:   access.CSRFConfig{Disable: false},
	})
	if err != nil {
		t.Fatalf("access.New() error = %v", err)
	}

	bus := events.NewBus(log)
	created := make(chan forms.SubmissionCreatedEvent, 2)
	unsubscribe, err := bus.Subscribe(forms.EventSubmissionCreated, func(_ context.Context, event events.Event) error {
		submission, ok := event.(forms.SubmissionCreatedEvent)
		if ok {
			created <- submission
		}
		return nil
	})
	if err != nil {
		t.Fatalf("subscribe: %v", err)
	}
	defer unsubscribe()

	formsModule, err := forms.New(forms.Config{
		DB:        pool,
		Logger:    log,
		Clock:     clk,
		Access:    accessModule,
		Publisher: bus,
		CSRF:      forms.CSRFConfig{Disable: false},
		RateLimit: forms.RateLimitConfig{Disable: true},
	})
	if err != nil {
		t.Fatalf("forms.New() error = %v", err)
	}

	router := chi.NewRouter()
	router.Use(authModule.Middleware)
	router.Mount("/api/v1/auth", authModule.Handler())
	router.Mount("/api/v1/access", accessModule.Handler())
	router.Mount("/api/v1/forms", formsModule.Handler())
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

	csrf := fetchCSRF(t, client, server.URL)
	login(t, client, server.URL, csrf, email, password)

	formBody := `{
		"slug":"contact",
		"title":"Contact",
		"status":"active",
		"fields":[
			{"key":"name","type":"text","label":"Name","required":true},
			{"key":"email","type":"email","label":"Email","required":true}
		],
		"settings":{"honeypot_field":"_hp","success_message":"Thanks"}
	}`
	createResponse := request(t, client, http.MethodPost, server.URL+"/api/v1/forms", csrf, "", formBody)
	if createResponse.StatusCode != http.StatusCreated {
		t.Fatalf("create form status = %d, body = %s", createResponse.StatusCode, readBody(t, createResponse))
	}
	var createdForm struct {
		Data struct {
			ID      string `json:"id"`
			Version int64  `json:"version"`
		} `json:"data"`
	}
	decodeJSON(t, createResponse, &createdForm)
	_ = createResponse.Body.Close()
	formETag := createResponse.Header.Get("ETag")
	formID := createdForm.Data.ID
	if formID == "" || formETag == "" {
		t.Fatalf("created form = %+v, etag = %q", createdForm.Data, formETag)
	}

	publicResponse := request(t, client, http.MethodGet, server.URL+"/api/v1/forms/public/contact", "", "", "")
	if publicResponse.StatusCode != http.StatusOK {
		t.Fatalf("public form status = %d, body = %s", publicResponse.StatusCode, readBody(t, publicResponse))
	}
	_ = publicResponse.Body.Close()

	submitBody := `{"data":{"name":"Alice","email":"alice@example.com"}}`
	submitResponse := request(t, client, http.MethodPost, server.URL+"/api/v1/forms/public/contact/submissions", "", "", submitBody)
	if submitResponse.StatusCode != http.StatusCreated {
		t.Fatalf("submit status = %d, body = %s", submitResponse.StatusCode, readBody(t, submitResponse))
	}
	var submitted struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	decodeJSON(t, submitResponse, &submitted)
	_ = submitResponse.Body.Close()
	if submitted.Data.ID == "" {
		t.Fatal("submission id is empty")
	}

	select {
	case event := <-created:
		if event.SubmissionID.String() != submitted.Data.ID || event.FormSlug != "contact" {
			t.Fatalf("event = %+v", event)
		}
	case <-time.After(time.Second):
		t.Fatal("submission event was not published")
	}

	spamBody := `{"data":{"_hp":"bot","name":"Bot","email":"bot@example.com"}}`
	spamResponse := request(t, client, http.MethodPost, server.URL+"/api/v1/forms/public/contact/submissions", "", "", spamBody)
	if spamResponse.StatusCode != http.StatusCreated {
		t.Fatalf("spam status = %d, body = %s", spamResponse.StatusCode, readBody(t, spamResponse))
	}
	_ = spamResponse.Body.Close()
	select {
	case event := <-created:
		t.Fatalf("unexpected event for spam: %+v", event)
	case <-time.After(50 * time.Millisecond):
	}

	listResponse := request(t, client, http.MethodGet, server.URL+"/api/v1/forms/"+formID+"/submissions?limit=10", "", "", "")
	if listResponse.StatusCode != http.StatusOK {
		t.Fatalf("list submissions status = %d, body = %s", listResponse.StatusCode, readBody(t, listResponse))
	}
	var listed struct {
		Data struct {
			Submissions []struct {
				ID     string `json:"id"`
				Status string `json:"status"`
			} `json:"submissions"`
		} `json:"data"`
	}
	decodeJSON(t, listResponse, &listed)
	_ = listResponse.Body.Close()
	if len(listed.Data.Submissions) != 2 {
		t.Fatalf("submissions = %+v", listed.Data.Submissions)
	}

	detailResponse := request(t, client, http.MethodGet,
		server.URL+"/api/v1/forms/"+formID+"/submissions/"+submitted.Data.ID, "", "", "")
	if detailResponse.StatusCode != http.StatusOK {
		t.Fatalf("submission detail status = %d, body = %s", detailResponse.StatusCode, readBody(t, detailResponse))
	}
	submissionETag := detailResponse.Header.Get("ETag")
	_ = detailResponse.Body.Close()
	if submissionETag == "" {
		t.Fatal("submission ETag is empty")
	}

	patchResponse := request(t, client, http.MethodPatch,
		server.URL+"/api/v1/forms/"+formID+"/submissions/"+submitted.Data.ID,
		csrf, submissionETag, `{"status":"processed"}`)
	if patchResponse.StatusCode != http.StatusOK {
		t.Fatalf("patch status = %d, body = %s", patchResponse.StatusCode, readBody(t, patchResponse))
	}
	processedETag := patchResponse.Header.Get("ETag")
	_ = patchResponse.Body.Close()

	deleteResponse := request(t, client, http.MethodDelete,
		server.URL+"/api/v1/forms/"+formID+"/submissions/"+submitted.Data.ID,
		csrf, processedETag, "")
	if deleteResponse.StatusCode != http.StatusNoContent {
		t.Fatalf("delete submission status = %d, body = %s", deleteResponse.StatusCode, readBody(t, deleteResponse))
	}
	_ = deleteResponse.Body.Close()

	missingResponse := request(t, client, http.MethodGet,
		server.URL+"/api/v1/forms/"+formID+"/submissions/"+submitted.Data.ID, "", "", "")
	if missingResponse.StatusCode != http.StatusNotFound {
		t.Fatalf("deleted submission status = %d", missingResponse.StatusCode)
	}
	_ = missingResponse.Body.Close()

	cleanup, err := formsModule.Cleanup(ctx, forms.CleanupOptions{Batch: 10, SpamRetention: time.Nanosecond})
	if err != nil {
		t.Fatalf("Cleanup() error = %v", err)
	}
	if cleanup.Spam != 1 {
		t.Fatalf("cleanup = %+v", cleanup)
	}

	archiveResponse := request(t, client, http.MethodDelete, server.URL+"/api/v1/forms/"+formID, csrf, formETag, "")
	if archiveResponse.StatusCode != http.StatusNoContent {
		t.Fatalf("archive status = %d, body = %s", archiveResponse.StatusCode, readBody(t, archiveResponse))
	}
	_ = archiveResponse.Body.Close()

	hiddenResponse := request(t, client, http.MethodGet, server.URL+"/api/v1/forms/public/contact", "", "", "")
	if hiddenResponse.StatusCode != http.StatusNotFound {
		t.Fatalf("archived public form status = %d", hiddenResponse.StatusCode)
	}
	_ = hiddenResponse.Body.Close()
}

func request(t *testing.T, client *http.Client, method, target, csrf, ifMatch, body string) *http.Response {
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
	if csrf != "" {
		request.Header.Set("X-CSRF-Token", csrf)
	}
	if ifMatch != "" {
		request.Header.Set("If-Match", ifMatch)
	}
	response, err := client.Do(request)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	return response
}

func fetchCSRF(t *testing.T, client *http.Client, baseURL string) string {
	t.Helper()
	response, err := client.Get(baseURL + "/api/v1/auth/csrf")
	if err != nil {
		t.Fatalf("csrf request: %v", err)
	}
	if response.StatusCode != http.StatusNoContent {
		t.Fatalf("csrf status = %d", response.StatusCode)
	}
	_ = response.Body.Close()

	parsed, err := url.Parse(baseURL)
	if err != nil {
		t.Fatalf("parse base url: %v", err)
	}
	for _, cookie := range client.Jar.Cookies(parsed) {
		if cookie.Name == "csrf_token" {
			return cookie.Value
		}
	}
	t.Fatal("csrf cookie not found")
	return ""
}

func login(t *testing.T, client *http.Client, baseURL, csrf, email, password string) {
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
	request.Header.Set("X-CSRF-Token", csrf)
	response, err := client.Do(request)
	if err != nil {
		t.Fatalf("login request: %v", err)
	}
	if response.StatusCode != http.StatusOK {
		t.Fatalf("login status = %d, body = %s", response.StatusCode, readBody(t, response))
	}
	_ = response.Body.Close()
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
