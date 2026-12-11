package httpapi

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/core/httpx"
	"github.com/Night565/backend_kit/modules/auth"
	"github.com/Night565/backend_kit/modules/media/internal/application"
	"github.com/Night565/backend_kit/modules/media/internal/domain"
)

var (
	testOwner    = uuid.MustParse("11111111-1111-7111-8111-111111111111")
	testOther    = uuid.MustParse("22222222-2222-7222-8222-222222222222")
	testAssetID  = uuid.MustParse("33333333-3333-7333-8333-333333333333")
	testNow      = time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	testIdentity = auth.Identity{UserID: testOwner, SessionID: uuid.MustParse("44444444-4444-7444-8444-444444444444"), Role: auth.RoleUser}
)

type fakeService struct {
	upload  func(context.Context, application.UploadInput) (domain.Asset, error)
	update  func(context.Context, application.UpdateInput) (domain.Asset, error)
	delete  func(context.Context, application.DeleteInput) error
	list    func(context.Context, application.ListInput) (application.ListResult, error)
	get     func(context.Context, uuid.UUID) (domain.Asset, error)
	open    func(context.Context, string) (io.ReadSeekCloser, error)
	uploads []application.UploadInput
}

func (s *fakeService) Upload(ctx context.Context, in application.UploadInput) (domain.Asset, error) {
	s.uploads = append(s.uploads, in)
	if s.upload != nil {
		return s.upload(ctx, in)
	}
	return domain.Asset{}, apperrors.NotFound("")
}

func (s *fakeService) Update(ctx context.Context, in application.UpdateInput) (domain.Asset, error) {
	if s.update != nil {
		return s.update(ctx, in)
	}
	return domain.Asset{}, apperrors.NotFound("")
}

func (s *fakeService) Delete(ctx context.Context, in application.DeleteInput) error {
	if s.delete != nil {
		return s.delete(ctx, in)
	}
	return apperrors.NotFound("")
}

func (s *fakeService) List(ctx context.Context, in application.ListInput) (application.ListResult, error) {
	if s.list != nil {
		return s.list(ctx, in)
	}
	return application.ListResult{}, nil
}

func (s *fakeService) Get(ctx context.Context, id uuid.UUID) (domain.Asset, error) {
	if s.get != nil {
		return s.get(ctx, id)
	}
	return domain.Asset{}, apperrors.NotFound("")
}

func (s *fakeService) Open(ctx context.Context, key string) (io.ReadSeekCloser, error) {
	if s.open != nil {
		return s.open(ctx, key)
	}
	return nil, apperrors.NotFound("")
}

type fakeAccess struct {
	allow bool
	err   error
}

func (a *fakeAccess) Can(context.Context, auth.Identity, string) (bool, error) {
	return a.allow, a.err
}

func (a *fakeAccess) Require(string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if a.err != nil {
				httpx.WriteError(w, r, apperrors.Internal(a.err))
				return
			}
			if !a.allow {
				httpx.WriteError(w, r, apperrors.Forbidden("Access denied"))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func TestUploadCreatesAsset(t *testing.T) {
	service := &fakeService{upload: func(_ context.Context, in application.UploadInput) (domain.Asset, error) {
		asset := sampleAsset(testOwner, domain.VisibilityPublic)
		asset.Alt = in.Alt
		return asset, nil
	}}
	handler := newTestHandler(t, service, &fakeAccess{allow: true}, true)

	body, contentType := multipartBody(t, "photo.png", []byte("image-bytes"), map[string]string{
		"alt":        "hello",
		"visibility": "public",
	})
	request := httptest.NewRequest(http.MethodPost, "/assets", body)
	request.Header.Set("Content-Type", contentType)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusCreated {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	if got := recorder.Header().Get("ETag"); got != `"1"` {
		t.Fatalf("etag = %q", got)
	}
	if len(service.uploads) != 1 {
		t.Fatalf("uploads = %d", len(service.uploads))
	}
	if service.uploads[0].Alt != "hello" || service.uploads[0].Visibility != "public" {
		t.Fatalf("upload input = %+v", service.uploads[0])
	}

	var response struct {
		Data assetResponse `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if response.Data.ID != testAssetID.String() {
		t.Fatalf("asset id = %q", response.Data.ID)
	}
	if len(response.Data.Variants) == 0 || !strings.HasPrefix(response.Data.Variants[0].URL, "https://cdn.example/api/v1/media/files/") {
		t.Fatalf("variant urls = %+v", response.Data.Variants)
	}
}

func TestUploadRejectsBadRequests(t *testing.T) {
	tests := []struct {
		name       string
		identity   bool
		allow      bool
		body       func() (io.Reader, string)
		wantStatus int
	}{
		{
			name: "not multipart", identity: true, allow: true,
			body:       func() (io.Reader, string) { return strings.NewReader(`{}`), "application/json" },
			wantStatus: http.StatusUnsupportedMediaType,
		},
		{
			name: "no identity", identity: false, allow: true,
			body:       func() (io.Reader, string) { return multipartBody(t, "a.png", []byte("x"), nil) },
			wantStatus: http.StatusUnauthorized,
		},
		{
			name: "no permission", identity: true, allow: false,
			body:       func() (io.Reader, string) { return multipartBody(t, "a.png", []byte("x"), nil) },
			wantStatus: http.StatusForbidden,
		},
		{
			name: "missing file", identity: true, allow: true,
			body:       func() (io.Reader, string) { return multipartBody(t, "", nil, map[string]string{"alt": "x"}) },
			wantStatus: http.StatusUnprocessableEntity,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			service := &fakeService{}
			handler := newTestHandler(t, service, &fakeAccess{allow: test.allow}, test.identity)
			body, contentType := test.body()
			request := httptest.NewRequest(http.MethodPost, "/assets", body)
			request.Header.Set("Content-Type", contentType)
			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, request)
			if recorder.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d, body = %s", recorder.Code, test.wantStatus, recorder.Body.String())
			}
		})
	}
}

func TestGetAssetHonorsVisibility(t *testing.T) {
	public := sampleAsset(testOwner, domain.VisibilityPublic)
	private := sampleAsset(testOther, domain.VisibilityPrivate)

	service := &fakeService{get: func(context.Context, uuid.UUID) (domain.Asset, error) {
		return private, nil
	}}
	handler := newTestHandler(t, service, &fakeAccess{allow: false}, true)
	request := httptest.NewRequest(http.MethodGet, "/assets/"+testAssetID.String(), nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("private other status = %d", recorder.Code)
	}

	service.get = func(context.Context, uuid.UUID) (domain.Asset, error) { return public, nil }
	handler = newTestHandler(t, service, &fakeAccess{allow: false}, false)
	request = httptest.NewRequest(http.MethodGet, "/assets/"+testAssetID.String(), nil)
	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("public status = %d", recorder.Code)
	}
	if got := recorder.Header().Get("ETag"); got != `"1"` {
		t.Fatalf("etag = %q", got)
	}
	if got := recorder.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("cache-control = %q", got)
	}

	request = httptest.NewRequest(http.MethodGet, "/assets/"+testAssetID.String(), nil)
	request.Header.Set("If-None-Match", `"1"`)
	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusNotModified {
		t.Fatalf("conditional status = %d", recorder.Code)
	}
}

func TestUpdateRequiresIfMatchAndBumpsVersion(t *testing.T) {
	asset := sampleAsset(testOwner, domain.VisibilityPrivate)
	service := &fakeService{
		get: func(context.Context, uuid.UUID) (domain.Asset, error) { return asset, nil },
		update: func(_ context.Context, in application.UpdateInput) (domain.Asset, error) {
			updated := asset
			updated.Version++
			if in.Alt != nil {
				updated.Alt = *in.Alt
			}
			return updated, nil
		},
	}
	handler := newTestHandler(t, service, &fakeAccess{allow: true}, true)

	request := httptest.NewRequest(http.MethodPatch, "/assets/"+testAssetID.String(), strings.NewReader(`{"alt":"new"}`))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusPreconditionFailed {
		t.Fatalf("status without If-Match = %d", recorder.Code)
	}

	request = httptest.NewRequest(http.MethodPatch, "/assets/"+testAssetID.String(), strings.NewReader(`{"alt":"new"}`))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("If-Match", `"1"`)
	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	if got := recorder.Header().Get("ETag"); got != `"2"` {
		t.Fatalf("etag = %q", got)
	}
}

func TestDeleteHidesForeignAsset(t *testing.T) {
	asset := sampleAsset(testOther, domain.VisibilityPrivate)
	service := &fakeService{get: func(context.Context, uuid.UUID) (domain.Asset, error) { return asset, nil }}
	handler := newTestHandler(t, service, &fakeAccess{allow: false}, true)

	request := httptest.NewRequest(http.MethodDelete, "/assets/"+testAssetID.String(), nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d", recorder.Code)
	}

	service.get = func(context.Context, uuid.UUID) (domain.Asset, error) {
		return sampleAsset(testOwner, domain.VisibilityPrivate), nil
	}
	service.delete = func(context.Context, application.DeleteInput) error { return nil }
	handler = newTestHandler(t, service, &fakeAccess{allow: true}, true)
	request = httptest.NewRequest(http.MethodDelete, "/assets/"+testAssetID.String(), nil)
	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusNoContent {
		t.Fatalf("status = %d", recorder.Code)
	}
}

func TestListScopeAllRequiresPermission(t *testing.T) {
	service := &fakeService{list: func(context.Context, application.ListInput) (application.ListResult, error) {
		return application.ListResult{Assets: []domain.Asset{sampleAsset(testOwner, domain.VisibilityPrivate)}}, nil
	}}
	handler := newTestHandler(t, service, &fakeAccess{allow: false}, true)

	request := httptest.NewRequest(http.MethodGet, "/assets?scope=all", nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("scope=all status = %d", recorder.Code)
	}

	request = httptest.NewRequest(http.MethodGet, "/assets", nil)
	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("scope=mine status = %d", recorder.Code)
	}
	var response struct {
		Data       listResponse     `json:"data"`
		Pagination httpx.Pagination `json:"pagination"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(response.Data.Assets) != 1 {
		t.Fatalf("assets = %d", len(response.Data.Assets))
	}
}

func TestFileServesPublicAndHidesPrivate(t *testing.T) {
	public := sampleAsset(testOwner, domain.VisibilityPublic)
	private := sampleAsset(testOwner, domain.VisibilityPrivate)
	checksum := sha256.Sum256([]byte("blob"))
	blobStore := func(context.Context, string) (io.ReadSeekCloser, error) {
		return &testBlob{Reader: bytes.NewReader([]byte("blob"))}, nil
	}

	service := &fakeService{
		get:  func(context.Context, uuid.UUID) (domain.Asset, error) { return public, nil },
		open: blobStore,
	}
	handler := newTestHandler(t, service, &fakeAccess{allow: false}, false)

	request := httptest.NewRequest(http.MethodGet, "/files/"+testAssetID.String()+"/original", nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("public status = %d", recorder.Code)
	}
	if recorder.Body.String() != "blob" {
		t.Fatalf("body = %q", recorder.Body.String())
	}
	if got := recorder.Header().Get("ETag"); got != `"`+hex.EncodeToString(checksum[:])+`"` {
		t.Fatalf("etag = %q", got)
	}
	if got := recorder.Header().Get("Cache-Control"); !strings.Contains(got, "immutable") {
		t.Fatalf("cache-control = %q", got)
	}
	if got := recorder.Header().Get("Content-Disposition"); !strings.Contains(got, "photo") {
		t.Fatalf("content-disposition = %q", got)
	}

	service.get = func(context.Context, uuid.UUID) (domain.Asset, error) { return private, nil }
	request = httptest.NewRequest(http.MethodGet, "/files/"+testAssetID.String()+"/original", nil)
	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("private status = %d", recorder.Code)
	}

	request = httptest.NewRequest(http.MethodGet, "/files/"+testAssetID.String()+"/unknown", nil)
	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("unknown variant status = %d", recorder.Code)
	}
}

func newTestHandler(t *testing.T, service Service, access Authorizer, authenticated bool) *Handler {
	t.Helper()
	handler, err := New(Config{
		Service:        service,
		Access:         access,
		Identity:       func(context.Context) (auth.Identity, bool) { return testIdentity, authenticated },
		PublicBaseURL:  "https://cdn.example/api/v1/media",
		CSRF:           CSRFConfig{Disable: true},
		RateLimit:      RateLimitConfig{Disable: true},
		MaxBodyBytes:   1 << 20,
		MaxUploadBytes: 1 << 19,
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	return handler
}

func multipartBody(t *testing.T, filename string, data []byte, fields map[string]string) (io.Reader, string) {
	t.Helper()
	var buffer bytes.Buffer
	writer := multipart.NewWriter(&buffer)
	if filename != "" || data != nil {
		part, err := writer.CreateFormFile("file", filename)
		if err != nil {
			t.Fatalf("create form file: %v", err)
		}
		if _, err := part.Write(data); err != nil {
			t.Fatalf("write form file: %v", err)
		}
	}
	for name, value := range fields {
		if err := writer.WriteField(name, value); err != nil {
			t.Fatalf("write field: %v", err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close writer: %v", err)
	}
	return &buffer, writer.FormDataContentType()
}

func sampleAsset(owner uuid.UUID, visibility domain.Visibility) domain.Asset {
	checksum := sha256.Sum256([]byte("blob"))
	return domain.Asset{
		ID:           testAssetID,
		OwnerID:      owner,
		Visibility:   visibility,
		MIME:         "image/jpeg",
		SizeBytes:    4,
		Width:        10,
		Height:       10,
		Checksum:     checksum[:],
		OriginalName: "photo.jpg",
		Version:      1,
		CreatedAt:    testNow,
		UpdatedAt:    testNow,
		Variants: []domain.Variant{
			{AssetID: testAssetID, Name: "original", MIME: "image/jpeg", SizeBytes: 4, Width: 10, Height: 10, Checksum: checksum[:], StorageKey: "assets/33/33333333-3333-7333-8333-333333333333/original.jpg", CreatedAt: testNow},
			{AssetID: testAssetID, Name: "thumb", MIME: "image/jpeg", SizeBytes: 4, Width: 5, Height: 5, Checksum: checksum[:], StorageKey: "assets/33/33333333-3333-7333-8333-333333333333/thumb.jpg", CreatedAt: testNow},
		},
	}
}

type testBlob struct {
	*bytes.Reader
}

func (b *testBlob) Close() error { return nil }
