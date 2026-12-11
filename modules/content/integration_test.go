package content_test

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
	"github.com/Night565/backend_kit/modules/content"
	contentmigrations "github.com/Night565/backend_kit/modules/content/migrations"
)

func TestContentFlow(t *testing.T) {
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

	schema := "content_flow_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:16]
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
		{Name: "content", FS: contentmigrations.FS},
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
	publishedEvents := make(chan content.EntryPublishedEvent, 4)
	unsubscribe, err := bus.Subscribe(content.EventEntryPublished, func(_ context.Context, event events.Event) error {
		published, ok := event.(content.EntryPublishedEvent)
		if ok {
			publishedEvents <- published
		}
		return nil
	})
	if err != nil {
		t.Fatalf("subscribe: %v", err)
	}
	defer unsubscribe()

	contentModule, err := content.New(content.Config{
		DB:        pool,
		Logger:    log,
		Clock:     clk,
		Access:    accessModule,
		Publisher: bus,
		CSRF:      content.CSRFConfig{Disable: false},
	})
	if err != nil {
		t.Fatalf("content.New() error = %v", err)
	}

	router := chi.NewRouter()
	router.Use(authModule.Middleware)
	router.Mount("/api/v1/auth", authModule.Handler())
	router.Mount("/api/v1/access", accessModule.Handler())
	router.Mount("/api/v1/content", contentModule.Handler())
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

	createBody := `{"slug":"about","title":"About","blocks":[{"type":"paragraph","text":"First"}]}`
	created := request(t, client, http.MethodPost, server.URL+"/api/v1/content/pages", csrf, "", createBody)
	if created.StatusCode != http.StatusCreated {
		t.Fatalf("create status = %d, body = %s", created.StatusCode, readBody(t, created))
	}
	var createdEntry struct {
		Data struct {
			ID      string `json:"id"`
			Version int64  `json:"version"`
			Status  string `json:"status"`
		} `json:"data"`
	}
	decodeJSON(t, created, &createdEntry)
	etag := created.Header.Get("ETag")
	_ = created.Body.Close()
	if createdEntry.Data.ID == "" || etag != `"1"` || createdEntry.Data.Status != "draft" {
		t.Fatalf("created = %+v, etag = %q", createdEntry.Data, etag)
	}
	entryID := createdEntry.Data.ID

	public := request(t, client, http.MethodGet, server.URL+"/api/v1/content/public/pages/about", "", "", "")
	if public.StatusCode != http.StatusNotFound {
		t.Fatalf("draft public status = %d, body = %s", public.StatusCode, readBody(t, public))
	}
	_ = public.Body.Close()

	updateBody := `{"slug":"about","title":"About updated","blocks":[{"type":"paragraph","text":"Updated"}]}`
	updated := request(t, client, http.MethodPut, server.URL+"/api/v1/content/pages/"+entryID, csrf, etag, updateBody)
	if updated.StatusCode != http.StatusOK {
		t.Fatalf("update status = %d, body = %s", updated.StatusCode, readBody(t, updated))
	}
	etag = updated.Header.Get("ETag")
	_ = updated.Body.Close()
	if etag != `"2"` {
		t.Fatalf("update etag = %q", etag)
	}

	published := request(t, client, http.MethodPost, server.URL+"/api/v1/content/pages/"+entryID+"/publish", csrf, etag, "")
	if published.StatusCode != http.StatusOK {
		t.Fatalf("publish status = %d, body = %s", published.StatusCode, readBody(t, published))
	}
	var publishedEntry struct {
		Data struct {
			Status    string `json:"status"`
			Published struct {
				Revision int    `json:"revision"`
				Slug     string `json:"slug"`
			} `json:"published"`
		} `json:"data"`
	}
	decodeJSON(t, published, &publishedEntry)
	etag = published.Header.Get("ETag")
	_ = published.Body.Close()
	if publishedEntry.Data.Status != "published" || publishedEntry.Data.Published.Revision != 1 {
		t.Fatalf("published = %+v", publishedEntry.Data)
	}
	select {
	case event := <-publishedEvents:
		if event.Slug != "about" || event.Revision != 1 {
			t.Fatalf("event = %+v", event)
		}
	case <-time.After(time.Second):
		t.Fatal("published event was not emitted")
	}

	public = request(t, client, http.MethodGet, server.URL+"/api/v1/content/public/pages/about", "", "", "")
	if public.StatusCode != http.StatusOK {
		t.Fatalf("public status = %d, body = %s", public.StatusCode, readBody(t, public))
	}
	var publicEntry struct {
		Data struct {
			Title  string `json:"title"`
			Blocks []struct {
				Text string `json:"text"`
			} `json:"blocks"`
		} `json:"data"`
	}
	decodeJSON(t, public, &publicEntry)
	publicETag := public.Header.Get("ETag")
	_ = public.Body.Close()
	if publicEntry.Data.Title != "About updated" || publicETag == "" {
		t.Fatalf("public = %+v, etag = %q", publicEntry.Data, publicETag)
	}

	conditional := requestWithIfNoneMatch(t, client, server.URL+"/api/v1/content/public/pages/about", publicETag)
	if conditional.StatusCode != http.StatusNotModified {
		t.Fatalf("conditional public status = %d", conditional.StatusCode)
	}
	_ = conditional.Body.Close()

	revisions := request(t, client, http.MethodGet, server.URL+"/api/v1/content/pages/"+entryID+"/revisions", "", "", "")
	if revisions.StatusCode != http.StatusOK {
		t.Fatalf("revisions status = %d, body = %s", revisions.StatusCode, readBody(t, revisions))
	}
	var revisionList struct {
		Data struct {
			Revisions []struct {
				ID       string `json:"id"`
				Revision int    `json:"revision"`
			} `json:"revisions"`
		} `json:"data"`
	}
	decodeJSON(t, revisions, &revisionList)
	_ = revisions.Body.Close()
	if len(revisionList.Data.Revisions) != 1 || revisionList.Data.Revisions[0].Revision != 1 {
		t.Fatalf("revisions = %+v", revisionList.Data.Revisions)
	}
	revisionID := revisionList.Data.Revisions[0].ID

	changed := request(t, client, http.MethodPut, server.URL+"/api/v1/content/pages/"+entryID, csrf, etag,
		`{"slug":"about","title":"Changed","blocks":[{"type":"paragraph","text":"Changed"}]}`)
	if changed.StatusCode != http.StatusOK {
		t.Fatalf("update changed status = %d, body = %s", changed.StatusCode, readBody(t, changed))
	}
	etag = changed.Header.Get("ETag")
	_ = changed.Body.Close()

	restored := request(t, client, http.MethodPost,
		server.URL+"/api/v1/content/pages/"+entryID+"/revisions/"+revisionID+"/restore", csrf, etag, "")
	if restored.StatusCode != http.StatusOK {
		t.Fatalf("restore status = %d, body = %s", restored.StatusCode, readBody(t, restored))
	}
	var restoredEntry struct {
		Data struct {
			Title string `json:"title"`
		} `json:"data"`
	}
	decodeJSON(t, restored, &restoredEntry)
	etag = restored.Header.Get("ETag")
	_ = restored.Body.Close()
	if restoredEntry.Data.Title != "About updated" {
		t.Fatalf("restored title = %q", restoredEntry.Data.Title)
	}

	unpublished := request(t, client, http.MethodPost, server.URL+"/api/v1/content/pages/"+entryID+"/unpublish", csrf, etag, "")
	if unpublished.StatusCode != http.StatusOK {
		t.Fatalf("unpublish status = %d, body = %s", unpublished.StatusCode, readBody(t, unpublished))
	}
	etag = unpublished.Header.Get("ETag")
	_ = unpublished.Body.Close()

	public = request(t, client, http.MethodGet, server.URL+"/api/v1/content/public/pages/about", "", "", "")
	if public.StatusCode != http.StatusNotFound {
		t.Fatalf("unpublished public status = %d", public.StatusCode)
	}
	_ = public.Body.Close()

	republished := request(t, client, http.MethodPost, server.URL+"/api/v1/content/pages/"+entryID+"/publish", csrf, etag, "")
	if republished.StatusCode != http.StatusOK {
		t.Fatalf("republish status = %d, body = %s", republished.StatusCode, readBody(t, republished))
	}
	etag = republished.Header.Get("ETag")
	_ = republished.Body.Close()

	archived := request(t, client, http.MethodDelete, server.URL+"/api/v1/content/pages/"+entryID, csrf, etag, "")
	if archived.StatusCode != http.StatusNoContent {
		t.Fatalf("archive status = %d, body = %s", archived.StatusCode, readBody(t, archived))
	}
	_ = archived.Body.Close()

	archivedList := request(t, client, http.MethodGet, server.URL+"/api/v1/content/pages?status=archived", "", "", "")
	if archivedList.StatusCode != http.StatusOK {
		t.Fatalf("archived list status = %d, body = %s", archivedList.StatusCode, readBody(t, archivedList))
	}
	var list struct {
		Data struct {
			Entries []struct {
				Status  string `json:"status"`
				Version int64  `json:"version"`
			} `json:"entries"`
		} `json:"data"`
	}
	decodeJSON(t, archivedList, &list)
	_ = archivedList.Body.Close()
	if len(list.Data.Entries) != 1 || list.Data.Entries[0].Status != "archived" {
		t.Fatalf("archived list = %+v", list.Data.Entries)
	}

	archivedEntry := request(t, client, http.MethodGet, server.URL+"/api/v1/content/pages/"+entryID, "", "", "")
	etag = archivedEntry.Header.Get("ETag")
	_ = archivedEntry.Body.Close()

	unarchived := request(t, client, http.MethodPost, server.URL+"/api/v1/content/pages/"+entryID+"/unarchive", csrf, etag, "")
	if unarchived.StatusCode != http.StatusOK {
		t.Fatalf("unarchive status = %d, body = %s", unarchived.StatusCode, readBody(t, unarchived))
	}
	_ = unarchived.Body.Close()

	cleanup, err := contentModule.Cleanup(ctx, content.CleanupOptions{RevisionsPerEntry: 1})
	if err != nil {
		t.Fatalf("Cleanup() error = %v", err)
	}
	if cleanup.Revisions == 0 {
		t.Fatal("expected revisions to be trimmed")
	}
}

func requestWithIfNoneMatch(t *testing.T, client *http.Client, target, etag string) *http.Response {
	t.Helper()
	request, err := http.NewRequest(http.MethodGet, target, nil)
	if err != nil {
		t.Fatalf("create request: %v", err)
	}
	request.Header.Set("If-None-Match", etag)
	response, err := client.Do(request)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	return response
}

func request(t *testing.T, client *http.Client, method, target, csrf, ifMatch, body string) *http.Response {
	t.Helper()
	request, err := http.NewRequest(method, target, strings.NewReader(body))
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
