package media_test

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"mime/multipart"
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
	"github.com/Night565/backend_kit/core/logger"
	kitmigrations "github.com/Night565/backend_kit/core/migrations"
	"github.com/Night565/backend_kit/modules/access"
	accessmigrations "github.com/Night565/backend_kit/modules/access/migrations"
	"github.com/Night565/backend_kit/modules/auth"
	authmigrations "github.com/Night565/backend_kit/modules/auth/migrations"
	"github.com/Night565/backend_kit/modules/media"
	mediamigrations "github.com/Night565/backend_kit/modules/media/migrations"
)

func TestUploadAndDeliveryFlow(t *testing.T) {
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

	schema := "media_flow_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:16]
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
		{Name: "media", FS: mediamigrations.FS},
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
	mediaModule, err := media.New(media.Config{
		DB:         pool,
		Logger:     log,
		Clock:      clk,
		Access:     accessModule,
		StorageDir: t.TempDir(),
		CSRF:       media.CSRFConfig{Disable: false},
		RateLimit:  media.RateLimitConfig{Disable: true},
	})
	if err != nil {
		t.Fatalf("media.New() error = %v", err)
	}

	const email = "admin@example.com"
	const password = "password123"
	user, err := authModule.CreateUser(ctx, auth.CreateUserInput{
		Email:    email,
		Password: password,
		Role:     auth.RoleAdmin,
	})
	if err != nil {
		t.Fatalf("CreateUser() error = %v", err)
	}
	if user.Role != auth.RoleAdmin {
		t.Fatalf("role = %q", user.Role)
	}

	router := chi.NewRouter()
	router.Use(authModule.Middleware)
	router.Mount("/api/v1/auth", authModule.Handler())
	router.Mount("/api/v1/access", accessModule.Handler())
	router.Mount("/api/v1/media", mediaModule.Handler())
	server := httptest.NewServer(router)
	defer server.Close()

	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("create cookie jar: %v", err)
	}
	client := &http.Client{Jar: jar, Timeout: 10 * time.Second}

	csrf := fetchCSRF(t, client, server.URL)
	login(t, client, server.URL, csrf, email, password)

	uploadBody, contentType := uploadForm(t, "cover.png", encodePNG(t))
	request, err := http.NewRequest(http.MethodPost, server.URL+"/api/v1/media/assets", uploadBody)
	if err != nil {
		t.Fatalf("create upload request: %v", err)
	}
	request.Header.Set("Content-Type", contentType)
	request.Header.Set("X-CSRF-Token", csrf)
	response, err := client.Do(request)
	if err != nil {
		t.Fatalf("upload request: %v", err)
	}
	if response.StatusCode != http.StatusCreated {
		t.Fatalf("upload status = %d, body = %s", response.StatusCode, readBody(t, response))
	}
	var uploaded struct {
		Data struct {
			ID       string `json:"id"`
			MIME     string `json:"mime"`
			Width    int    `json:"width"`
			Height   int    `json:"height"`
			Variants []struct {
				Name string `json:"name"`
			} `json:"variants"`
		} `json:"data"`
	}
	if err := json.NewDecoder(response.Body).Decode(&uploaded); err != nil {
		t.Fatalf("decode upload: %v", err)
	}
	_ = response.Body.Close()
	if uploaded.Data.MIME != "image/png" || uploaded.Data.Width != 20 || uploaded.Data.Height != 10 {
		t.Fatalf("uploaded = %+v", uploaded.Data)
	}
	if len(uploaded.Data.Variants) != 3 {
		t.Fatalf("variants = %d, want 3", len(uploaded.Data.Variants))
	}
	assetID := uploaded.Data.ID
	if assetID == "" {
		t.Fatal("empty asset id")
	}

	fileResponse, err := client.Get(server.URL + "/api/v1/media/files/" + assetID + "/original")
	if err != nil {
		t.Fatalf("file request: %v", err)
	}
	if fileResponse.StatusCode != http.StatusOK {
		t.Fatalf("file status = %d", fileResponse.StatusCode)
	}
	if fileResponse.Header.Get("ETag") == "" || fileResponse.Header.Get("Content-Type") != "image/png" {
		t.Fatalf("file headers = %+v", fileResponse.Header)
	}
	_ = fileResponse.Body.Close()

	metadataResponse, err := client.Get(server.URL + "/api/v1/media/assets/" + assetID)
	if err != nil {
		t.Fatalf("metadata request: %v", err)
	}
	if metadataResponse.StatusCode != http.StatusOK {
		t.Fatalf("metadata status = %d", metadataResponse.StatusCode)
	}
	etag := metadataResponse.Header.Get("ETag")
	_ = metadataResponse.Body.Close()
	if etag == "" {
		t.Fatal("metadata ETag is empty")
	}

	patchBody := strings.NewReader(`{"alt":"new alt","visibility":"public"}`)
	patchRequest, err := http.NewRequest(http.MethodPatch, server.URL+"/api/v1/media/assets/"+assetID, patchBody)
	if err != nil {
		t.Fatalf("create patch request: %v", err)
	}
	patchRequest.Header.Set("Content-Type", "application/json")
	patchRequest.Header.Set("X-CSRF-Token", csrf)
	patchRequest.Header.Set("If-Match", etag)
	patchResponse, err := client.Do(patchRequest)
	if err != nil {
		t.Fatalf("patch request: %v", err)
	}
	if patchResponse.StatusCode != http.StatusOK {
		t.Fatalf("patch status = %d, body = %s", patchResponse.StatusCode, readBody(t, patchResponse))
	}
	_ = patchResponse.Body.Close()

	deleteRequest, err := http.NewRequest(http.MethodDelete, server.URL+"/api/v1/media/assets/"+assetID, nil)
	if err != nil {
		t.Fatalf("create delete request: %v", err)
	}
	deleteRequest.Header.Set("X-CSRF-Token", csrf)
	deleteResponse, err := client.Do(deleteRequest)
	if err != nil {
		t.Fatalf("delete request: %v", err)
	}
	if deleteResponse.StatusCode != http.StatusNoContent {
		t.Fatalf("delete status = %d, body = %s", deleteResponse.StatusCode, readBody(t, deleteResponse))
	}
	_ = deleteResponse.Body.Close()

	missing, err := client.Get(server.URL + "/api/v1/media/assets/" + assetID)
	if err != nil {
		t.Fatalf("get deleted asset: %v", err)
	}
	if missing.StatusCode != http.StatusNotFound {
		t.Fatalf("deleted asset status = %d", missing.StatusCode)
	}
	_ = missing.Body.Close()

	result, err := mediaModule.Cleanup(ctx, media.CleanupOptions{Batch: 10, Retention: time.Nanosecond})
	if err != nil {
		t.Fatalf("Cleanup() error = %v", err)
	}
	if result.Assets != 1 {
		t.Fatalf("cleanup assets = %d, want 1", result.Assets)
	}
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

func uploadForm(t *testing.T, filename string, data []byte) (*bytes.Buffer, string) {
	t.Helper()
	var buffer bytes.Buffer
	writer := multipart.NewWriter(&buffer)
	part, err := writer.CreateFormFile("file", filename)
	if err != nil {
		t.Fatalf("create form file: %v", err)
	}
	if _, err := part.Write(data); err != nil {
		t.Fatalf("write file: %v", err)
	}
	if err := writer.WriteField("visibility", "public"); err != nil {
		t.Fatalf("write visibility: %v", err)
	}
	if err := writer.WriteField("alt", "cover"); err != nil {
		t.Fatalf("write alt: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close multipart: %v", err)
	}
	return &buffer, writer.FormDataContentType()
}

func encodePNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 20, 10))
	for y := 0; y < 10; y++ {
		for x := 0; x < 20; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: 20, G: 120, B: 200, A: 255})
		}
	}
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buffer.Bytes()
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
