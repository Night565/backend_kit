package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/core/httpx"
	"github.com/Night565/backend_kit/modules/auth"
	"github.com/Night565/backend_kit/modules/orders/internal/application"
	"github.com/Night565/backend_kit/modules/orders/internal/domain"
)

var (
	testUserID    = uuid.MustParse("44444444-4444-7444-8444-444444444444")
	testOrderID   = uuid.MustParse("99999999-9999-7999-8999-999999999999")
	testVariantID = uuid.MustParse("33333333-3333-7333-8333-333333333333")
)

func TestQuote(t *testing.T) {
	handler := newTestHandler(t, &fakeService{quote: testQuote()}, true)
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/quote", bytes.NewBufferString(`{"shipping_method":"delivery"}`))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-CSRF-Token", "csrf")
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d body = %s", recorder.Code, recorder.Body.String())
	}
	if recorder.Header().Get("ETag") != `"4"` {
		t.Fatalf("etag = %q", recorder.Header().Get("ETag"))
	}
}

func TestCheckoutRequiresIdempotencyKey(t *testing.T) {
	handler := newTestHandler(t, &fakeService{order: testOrder()}, true)
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/", bytes.NewBufferString(checkoutBody()))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("If-Match", `"4"`)
	request.Header.Set("X-CSRF-Token", "csrf")
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d body = %s", recorder.Code, recorder.Body.String())
	}
}

func TestCheckoutDoesNotReplayFailedPrecondition(t *testing.T) {
	handler := newTestHandler(t, &fakeService{order: testOrder()}, true)
	first := httptest.NewRecorder()
	firstRequest := httptest.NewRequest(http.MethodPost, "/", bytes.NewBufferString(checkoutBody()))
	firstRequest.Header.Set("Content-Type", "application/json")
	firstRequest.Header.Set("X-CSRF-Token", "csrf")
	firstRequest.Header.Set("Idempotency-Key", "checkout-1")
	handler.ServeHTTP(first, firstRequest)
	if first.Code != http.StatusPreconditionFailed {
		t.Fatalf("first status = %d", first.Code)
	}

	second := httptest.NewRecorder()
	secondRequest := httptest.NewRequest(http.MethodPost, "/", bytes.NewBufferString(checkoutBody()))
	secondRequest.Header.Set("Content-Type", "application/json")
	secondRequest.Header.Set("X-CSRF-Token", "csrf")
	secondRequest.Header.Set("Idempotency-Key", "checkout-1")
	secondRequest.Header.Set("If-Match", `"4"`)
	handler.ServeHTTP(second, secondRequest)
	if second.Code != http.StatusCreated {
		t.Fatalf("second status = %d body = %s", second.Code, second.Body.String())
	}
}

func TestCheckoutReplaysWithNewCSRFToken(t *testing.T) {
	service := &fakeService{order: testOrder()}
	handler := newTestHandler(t, service, true)

	first := httptest.NewRecorder()
	firstRequest := httptest.NewRequest(http.MethodPost, "/", bytes.NewBufferString(checkoutBody()))
	firstRequest.Header.Set("Content-Type", "application/json")
	firstRequest.Header.Set("If-Match", `"4"`)
	firstRequest.Header.Set("X-CSRF-Token", "csrf-1")
	firstRequest.Header.Set("Idempotency-Key", "checkout-1")
	handler.ServeHTTP(first, firstRequest)
	if first.Code != http.StatusCreated {
		t.Fatalf("first status = %d body = %s", first.Code, first.Body.String())
	}

	second := httptest.NewRecorder()
	secondRequest := httptest.NewRequest(http.MethodPost, "/", bytes.NewBufferString(checkoutBody()))
	secondRequest.Header.Set("Content-Type", "application/json")
	secondRequest.Header.Set("If-Match", `"4"`)
	secondRequest.Header.Set("X-CSRF-Token", "csrf-2")
	secondRequest.Header.Set("Idempotency-Key", "checkout-1")
	handler.ServeHTTP(second, secondRequest)
	if second.Code != http.StatusCreated {
		t.Fatalf("second status = %d body = %s", second.Code, second.Body.String())
	}
	if second.Header().Get(httpx.IdempotencyReplayHeader) != "true" {
		t.Fatal("second response was not replayed")
	}
	if service.placeCalls != 1 {
		t.Fatalf("Place calls = %d, want 1", service.placeCalls)
	}
}

func TestCheckout(t *testing.T) {
	handler := newTestHandler(t, &fakeService{order: testOrder()}, true)
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/", bytes.NewBufferString(checkoutBody()))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("If-Match", `"4"`)
	request.Header.Set("X-CSRF-Token", "csrf")
	request.Header.Set("Idempotency-Key", "checkout-1")
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusCreated {
		t.Fatalf("status = %d body = %s", recorder.Code, recorder.Body.String())
	}
	if recorder.Header().Get("Location") != "/99999999-9999-7999-8999-999999999999" {
		t.Fatalf("location = %q", recorder.Header().Get("Location"))
	}
	var response struct {
		Data struct {
			ID     string `json:"id"`
			Status string `json:"status"`
		} `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if response.Data.ID != testOrderID.String() || response.Data.Status != "pending" {
		t.Fatalf("response = %+v", response.Data)
	}
}

func TestCancelRequiresIfMatch(t *testing.T) {
	handler := newTestHandler(t, &fakeService{order: testOrder()}, true)
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/"+testOrderID.String()+"/cancel", bytes.NewBufferString(`{}`))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-CSRF-Token", "csrf")
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusPreconditionFailed {
		t.Fatalf("status = %d body = %s", recorder.Code, recorder.Body.String())
	}
}

func TestLookup(t *testing.T) {
	handler := newTestHandler(t, &fakeService{order: testOrder()}, true)
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/lookup", bytes.NewBufferString(`{"number":"ORD-20261212-ABC123","email":"alice@example.com"}`))
	request.Header.Set("Content-Type", "application/json")
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d body = %s", recorder.Code, recorder.Body.String())
	}
}

func TestAdminRequiresPermission(t *testing.T) {
	handler := newTestHandler(t, &fakeService{}, false)
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/admin", nil)
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d body = %s", recorder.Code, recorder.Body.String())
	}
}

func newTestHandler(t *testing.T, service *fakeService, allow bool) http.Handler {
	t.Helper()
	handler, err := New(Config{
		Service:          service,
		Access:           fakeAccess{allow: allow},
		Identity:         func(context.Context) (auth.Identity, bool) { return auth.Identity{UserID: testUserID}, true },
		GuestToken:       func(*http.Request) string { return "guest" },
		CSRF:             CSRFConfig{Disable: true},
		RateLimit:        RateLimitConfig{Disable: true},
		IdempotencyStore: httpx.NewMemoryIdempotencyStore(),
		IdempotencyTTL:   time.Hour,
		MaxBodyBytes:     32 << 10,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return handler
}

type fakeAccess struct {
	allow bool
}

func (a fakeAccess) Require(string) func(http.Handler) http.Handler {
	if a.allow {
		return func(next http.Handler) http.Handler { return next }
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			httpx.WriteError(w, r, apperrors.Forbidden(""))
		})
	}
}

type fakeService struct {
	quote      application.Quote
	order      domain.Order
	list       application.ListResult
	err        error
	placeCalls int
}

func (f *fakeService) Quote(context.Context, application.QuoteInput) (application.Quote, error) {
	return f.quote, f.err
}
func (f *fakeService) Place(context.Context, application.PlaceInput) (domain.Order, error) {
	f.placeCalls++
	return f.order, f.err
}
func (f *fakeService) List(context.Context, application.ListInput) (application.ListResult, error) {
	return f.list, f.err
}
func (f *fakeService) Get(context.Context, application.GetInput) (domain.Order, error) {
	return f.order, f.err
}
func (f *fakeService) Lookup(context.Context, application.LookupInput) (domain.Order, error) {
	return f.order, f.err
}
func (f *fakeService) Cancel(context.Context, application.CancelInput) (domain.Order, error) {
	return f.order, f.err
}
func (f *fakeService) AdminUpdate(context.Context, application.AdminUpdateInput) (domain.Order, error) {
	return f.order, f.err
}

func testQuote() application.Quote {
	return application.Quote{
		CartID:         uuid.MustParse("88888888-8888-7888-8888-888888888888"),
		CartVersion:    4,
		Currency:       "RUB",
		ShippingMethod: domain.ShippingDelivery,
		Items: []application.QuoteLine{{
			VariantID:       testVariantID,
			ProductID:       uuid.MustParse("22222222-2222-7222-8222-222222222222"),
			ProductSlug:     "tshirt",
			ProductTitle:    "T-shirt",
			SKU:             "TSHIRT",
			Quantity:        2,
			UnitPriceAmount: 199900,
			LineTotalAmount: 399800,
			Available:       true,
		}},
		ItemCount:      1,
		TotalQuantity:  2,
		SubtotalAmount: 399800,
		TotalAmount:    399800,
	}
}

func testOrder() domain.Order {
	now := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
	return domain.Order{
		ID:            testOrderID,
		Number:        "ORD-20261212-ABC123",
		Status:        domain.StatusPending,
		PaymentStatus: domain.PaymentUnpaid,
		Currency:      "RUB",
		Customer:      domain.Customer{Name: "Alice", Email: "alice@example.com", Phone: "+7 999 123-45-67"},
		Shipping:      domain.Shipping{Method: domain.ShippingPickup},
		Items: []domain.Item{{
			ID:              uuid.MustParse("aaaaaaaa-aaaa-7aaa-8aaa-aaaaaaaaaaaa"),
			VariantID:       testVariantID,
			ProductID:       uuid.MustParse("22222222-2222-7222-8222-222222222222"),
			ProductSlug:     "tshirt",
			ProductTitle:    "T-shirt",
			SKU:             "TSHIRT",
			Quantity:        2,
			UnitPriceAmount: 199900,
			LineTotalAmount: 399800,
		}},
		Totals:        domain.Totals{SubtotalAmount: 399800, TotalAmount: 399800},
		PlacedAt:      now,
		Version:       1,
		CreatedAt:     now,
		UpdatedAt:     now,
		ItemCount:     1,
		TotalQuantity: 2,
	}
}

func checkoutBody() string {
	return `{"customer":{"name":"Alice","email":"alice@example.com","phone":"+7 999 123-45-67"},"shipping":{"method":"pickup"},"expected_total_amount":399800}`
}
