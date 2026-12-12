package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/modules/cart/internal/application"
)

type fakeService struct {
	getSession    application.Session
	getErr        error
	addSession    application.Session
	addErr        error
	updateSession application.Session
	updateErr     error
	removeSession application.Session
	removeErr     error
	clearSession  application.Session
	clearErr      error

	lastIdentity application.Identity
	lastAdd      application.AddInput
	lastUpdate   application.UpdateInput
	lastRemove   application.RemoveInput
}

func (s *fakeService) Get(_ context.Context, identity application.Identity) (application.Session, error) {
	s.lastIdentity = identity
	return s.getSession, s.getErr
}

func (s *fakeService) Add(_ context.Context, in application.AddInput) (application.Session, error) {
	s.lastAdd = in
	return s.addSession, s.addErr
}

func (s *fakeService) Update(_ context.Context, in application.UpdateInput) (application.Session, error) {
	s.lastUpdate = in
	return s.updateSession, s.updateErr
}

func (s *fakeService) Remove(_ context.Context, in application.RemoveInput) (application.Session, error) {
	s.lastRemove = in
	return s.removeSession, s.removeErr
}

func (s *fakeService) Clear(_ context.Context, identity application.Identity) (application.Session, error) {
	s.lastIdentity = identity
	return s.clearSession, s.clearErr
}

func testView(version int64) application.View {
	id := uuid.New()
	now := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
	return application.View{
		ID:        &id,
		Currency:  "RUB",
		Version:   version,
		Items:     []application.Line{},
		UpdatedAt: &now,
	}
}

func testHandler(t *testing.T, service Service, mutate func(*Config)) *Handler {
	t.Helper()
	cfg := Config{
		Service:            service,
		CSRF:               CSRFConfig{Disable: true},
		Cookie:             CookieConfig{MaxAge: time.Hour},
		RateLimit:          RateLimitConfig{Disable: true},
		MaxBodyBytes:       1024,
		MaxItems:           100,
		MaxQuantityPerLine: 99,
	}
	if mutate != nil {
		mutate(&cfg)
	}
	handler, err := New(cfg)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return handler
}

func serve(handler http.Handler, method, target, body string, headers map[string]string) *httptest.ResponseRecorder {
	var reader *bytes.Reader
	if body == "" {
		reader = bytes.NewReader(nil)
	} else {
		reader = bytes.NewReader([]byte(body))
	}
	request := httptest.NewRequest(method, target, reader)
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	for name, value := range headers {
		request.Header.Set(name, value)
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

func decodeEnvelope(t *testing.T, recorder *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v (%s)", err, recorder.Body.String())
	}
	return body
}

func TestGetEmptyCart(t *testing.T) {
	service := &fakeService{getSession: application.Session{Cart: application.View{Currency: "RUB", Version: 0, Items: []application.Line{}}}}
	handler := testHandler(t, service, nil)

	recorder := serve(handler, http.MethodGet, "/", "", nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", recorder.Code)
	}
	if recorder.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("cache control = %q", recorder.Header().Get("Cache-Control"))
	}
	if recorder.Header().Get("ETag") != `"0"` {
		t.Fatalf("etag = %q", recorder.Header().Get("ETag"))
	}
	if len(recorder.Result().Cookies()) != 0 {
		t.Fatalf("cookies = %v, want none", recorder.Result().Cookies())
	}
	body := decodeEnvelope(t, recorder)
	data := body["data"].(map[string]any)
	if _, ok := data["id"]; ok {
		t.Fatal("id must be omitted for an empty cart")
	}
	if data["items"] == nil {
		t.Fatal("items must be an empty array")
	}
}

func TestGetCartHonorsIfNoneMatch(t *testing.T) {
	service := &fakeService{getSession: application.Session{Cart: testView(3)}}
	handler := testHandler(t, service, nil)

	recorder := serve(handler, http.MethodGet, "/", "", map[string]string{"If-None-Match": `"3"`})
	if recorder.Code != http.StatusNotModified {
		t.Fatalf("status = %d, want 304", recorder.Code)
	}
	if recorder.Body.Len() != 0 {
		t.Fatalf("body = %q, want empty", recorder.Body.String())
	}
}

func TestGetCartReturnsItems(t *testing.T) {
	variantID := uuid.New()
	productID := uuid.New()
	lineID := uuid.New()
	now := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
	view := testView(4)
	view.Items = []application.Line{{
		ID:                   lineID,
		VariantID:            variantID,
		ProductID:            productID,
		ProductSlug:          "tshirt",
		ProductTitle:         "T-Shirt",
		VariantTitle:         "Black",
		SKU:                  "TSHIRT-BLK",
		Quantity:             2,
		UnitPriceAmount:      1200,
		AddedUnitPriceAmount: 1000,
		LineTotalAmount:      2400,
		Available:            true,
		PriceChanged:         true,
		CreatedAt:            now,
		UpdatedAt:            now,
	}}
	view.ItemCount = 1
	view.TotalQuantity = 2
	view.SubtotalAmount = 2400
	service := &fakeService{getSession: application.Session{Cart: view}}
	handler := testHandler(t, service, nil)

	recorder := serve(handler, http.MethodGet, "/", "", nil)
	body := decodeEnvelope(t, recorder)
	data := body["data"].(map[string]any)
	items := data["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("items = %d, want 1", len(items))
	}
	item := items[0].(map[string]any)
	if item["variant_id"] != variantID.String() || item["price_changed"] != true {
		t.Fatalf("item = %+v", item)
	}
}

func TestAddSetsGuestCookie(t *testing.T) {
	service := &fakeService{addSession: application.Session{
		Cart:       testView(2),
		GuestToken: "token-value",
	}}
	handler := testHandler(t, service, nil)

	recorder := serve(handler, http.MethodPost, "/items",
		`{"variant_id":"`+uuid.NewString()+`","quantity":1}`, nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", recorder.Code, recorder.Body.String())
	}
	cookies := recorder.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("cookies = %d, want 1", len(cookies))
	}
	cookie := cookies[0]
	if cookie.Name != "cart_token" || cookie.Value != "token-value" {
		t.Fatalf("cookie = %+v", cookie)
	}
	if !cookie.HttpOnly || cookie.Path != "/" || cookie.SameSite != http.SameSiteLaxMode {
		t.Fatalf("cookie attributes = %+v", cookie)
	}
	if cookie.MaxAge != int(time.Hour.Seconds()) {
		t.Fatalf("cookie max age = %d", cookie.MaxAge)
	}
	if service.lastAdd.Quantity != 1 {
		t.Fatalf("quantity = %d", service.lastAdd.Quantity)
	}
}

func TestGuestCookieIsForwardedToService(t *testing.T) {
	service := &fakeService{getSession: application.Session{Cart: testView(1)}}
	handler := testHandler(t, service, nil)
	token := strings.Repeat("A", 43)

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.AddCookie(&http.Cookie{Name: "cart_token", Value: token})
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d", recorder.Code)
	}
	if service.lastIdentity.GuestToken != token {
		t.Fatalf("guest token = %q", service.lastIdentity.GuestToken)
	}
}

func TestMergeClearsGuestCookie(t *testing.T) {
	service := &fakeService{getSession: application.Session{
		Cart:            testView(5),
		ClearGuestToken: true,
	}}
	handler := testHandler(t, service, nil)

	recorder := serve(handler, http.MethodGet, "/", "", nil)
	cookies := recorder.Result().Cookies()
	if len(cookies) != 1 || cookies[0].MaxAge >= 0 {
		t.Fatalf("cookies = %+v", cookies)
	}
}

func TestUpdateRequiresIfMatch(t *testing.T) {
	service := &fakeService{updateSession: application.Session{Cart: testView(6)}}
	handler := testHandler(t, service, nil)
	itemID := uuid.NewString()
	body := `{"quantity":2}`

	recorder := serve(handler, http.MethodPatch, "/items/"+itemID, body, nil)
	if recorder.Code != http.StatusPreconditionFailed {
		t.Fatalf("status = %d, want 412", recorder.Code)
	}

	recorder = serve(handler, http.MethodPatch, "/items/"+itemID, body, map[string]string{"If-Match": "bad"})
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", recorder.Code)
	}

	recorder = serve(handler, http.MethodPatch, "/items/"+itemID, body, map[string]string{"If-Match": `"5"`})
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", recorder.Code, recorder.Body.String())
	}
	if service.lastUpdate.ExpectedVersion != 5 || service.lastUpdate.ItemID.String() != itemID {
		t.Fatalf("update input = %+v", service.lastUpdate)
	}
}

func TestAddRejectsInvalidVariantID(t *testing.T) {
	handler := testHandler(t, &fakeService{}, nil)
	recorder := serve(handler, http.MethodPost, "/items", `{"variant_id":"bad","quantity":1}`, nil)
	if recorder.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422", recorder.Code)
	}
}

func TestAddValidatesQuantity(t *testing.T) {
	handler := testHandler(t, &fakeService{}, nil)
	recorder := serve(handler, http.MethodPost, "/items",
		`{"variant_id":"`+uuid.NewString()+`","quantity":0}`, nil)
	if recorder.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422", recorder.Code)
	}
}

func TestServiceErrorsAreMapped(t *testing.T) {
	service := &fakeService{getErr: apperrors.NotFound("Cart item not found")}
	handler := testHandler(t, service, nil)
	recorder := serve(handler, http.MethodGet, "/", "", nil)
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", recorder.Code)
	}
}

func TestRemoveAndClearStatuses(t *testing.T) {
	service := &fakeService{removeSession: application.Session{Cart: testView(7)}}
	handler := testHandler(t, service, nil)
	recorder := serve(handler, http.MethodDelete, "/items/"+uuid.NewString(), "", nil)
	if recorder.Code != http.StatusOK {
		t.Fatalf("remove status = %d, want 200", recorder.Code)
	}

	service.clearSession = application.Session{}
	recorder = serve(handler, http.MethodDelete, "/", "", nil)
	if recorder.Code != http.StatusNoContent {
		t.Fatalf("clear status = %d, want 204", recorder.Code)
	}
	if recorder.Body.Len() != 0 {
		t.Fatalf("clear body = %q", recorder.Body.String())
	}
}

func TestCSRF(t *testing.T) {
	service := &fakeService{addSession: application.Session{Cart: testView(2)}}
	handler := testHandler(t, service, func(cfg *Config) {
		cfg.CSRF = CSRFConfig{}
	})

	get := serve(handler, http.MethodGet, "/", "", nil)
	var token string
	for _, cookie := range get.Result().Cookies() {
		if cookie.Name == "csrf_token" {
			token = cookie.Value
		}
	}
	if token == "" {
		t.Fatal("csrf cookie is missing")
	}

	body := `{"variant_id":"` + uuid.NewString() + `","quantity":1}`
	without := serve(handler, http.MethodPost, "/items", body, nil)
	if without.Code != http.StatusForbidden {
		t.Fatalf("status without header = %d, want 403", without.Code)
	}

	request := httptest.NewRequest(http.MethodPost, "/items", bytes.NewReader([]byte(body)))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-CSRF-Token", token)
	request.AddCookie(&http.Cookie{Name: "csrf_token", Value: token})
	with := httptest.NewRecorder()
	handler.ServeHTTP(with, request)
	if with.Code != http.StatusOK {
		t.Fatalf("status with header = %d, want 200: %s", with.Code, with.Body.String())
	}
}

func TestRateLimit(t *testing.T) {
	service := &fakeService{addSession: application.Session{Cart: testView(2)}}
	handler := testHandler(t, service, func(cfg *Config) {
		cfg.RateLimit = RateLimitConfig{Mutations: RateLimitRule{PerMinute: 1, Burst: 1}}
	})

	body := `{"variant_id":"` + uuid.NewString() + `","quantity":1}`
	first := serve(handler, http.MethodPost, "/items", body, nil)
	if first.Code != http.StatusOK {
		t.Fatalf("first status = %d, want 200", first.Code)
	}
	second := serve(handler, http.MethodPost, "/items", body, nil)
	if second.Code != http.StatusTooManyRequests {
		t.Fatalf("second status = %d, want 429", second.Code)
	}
}

func TestBodyLimit(t *testing.T) {
	handler := testHandler(t, &fakeService{}, func(cfg *Config) {
		cfg.MaxBodyBytes = 32
	})
	body := `{"variant_id":"` + uuid.NewString() + `","quantity":1,"padding":"` + strings.Repeat("x", 100) + `"}`
	recorder := serve(handler, http.MethodPost, "/items", body, nil)
	if recorder.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 413", recorder.Code)
	}
}

func TestMethodNotAllowed(t *testing.T) {
	handler := testHandler(t, &fakeService{}, nil)
	recorder := serve(handler, http.MethodPut, "/", "", nil)
	if recorder.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405", recorder.Code)
	}
}
