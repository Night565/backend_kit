package orders_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Night565/backend_kit/core/clock"
	"github.com/Night565/backend_kit/core/database"
	"github.com/Night565/backend_kit/core/httpx"
	"github.com/Night565/backend_kit/core/logger"
	kitmigrations "github.com/Night565/backend_kit/core/migrations"
	"github.com/Night565/backend_kit/modules/cart"
	"github.com/Night565/backend_kit/modules/orders"
)

type flowCatalog struct {
	variant cart.Variant
}

func (c flowCatalog) Variants(_ context.Context, ids []uuid.UUID) ([]cart.Variant, error) {
	result := make([]cart.Variant, 0, len(ids))
	for _, id := range ids {
		if id == c.variant.ID {
			result = append(result, c.variant)
		}
	}
	return result, nil
}

type flowOrdersCatalog struct {
	variant orders.Variant
}

func (c flowOrdersCatalog) Variants(_ context.Context, ids []uuid.UUID) ([]orders.Variant, error) {
	result := make([]orders.Variant, 0, len(ids))
	for _, id := range ids {
		if id == c.variant.ID {
			result = append(result, c.variant)
		}
	}
	return result, nil
}

type flowAccess struct{}

func (flowAccess) Require(string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler { return next }
}

type flowCart struct {
	module *cart.Module
}

func (c flowCart) CheckoutSnapshot(ctx context.Context, identity orders.CartIdentity) (orders.CartSnapshot, error) {
	snapshot, err := c.module.CheckoutSnapshot(ctx, cart.CheckoutIdentity{UserID: identity.UserID, GuestToken: identity.GuestToken})
	if err != nil {
		return orders.CartSnapshot{}, err
	}
	return flowCartSnapshot(snapshot), nil
}

func (c flowCart) Checkout(ctx context.Context, tx database.DBTX, identity orders.CartIdentity, expectedVersion int64) (orders.CartCheckout, error) {
	result, err := c.module.Checkout(ctx, tx, cart.CheckoutIdentity{UserID: identity.UserID, GuestToken: identity.GuestToken}, expectedVersion)
	if err != nil {
		return orders.CartCheckout{}, err
	}
	return orders.CartCheckout{CartSnapshot: flowCartSnapshot(result.CheckoutSnapshot), Event: result.Event}, nil
}

func flowCartSnapshot(snapshot cart.CheckoutSnapshot) orders.CartSnapshot {
	lines := make([]orders.CartLine, 0, len(snapshot.Lines))
	for _, line := range snapshot.Lines {
		lines = append(lines, orders.CartLine{
			VariantID:            line.VariantID,
			ProductID:            line.ProductID,
			ProductSlug:          line.ProductSlug,
			ProductTitle:         line.ProductTitle,
			VariantTitle:         line.VariantTitle,
			SKU:                  line.SKU,
			CoverAssetID:         line.CoverAssetID,
			Quantity:             line.Quantity,
			AddedUnitPriceAmount: line.AddedUnitPriceAmount,
		})
	}
	return orders.CartSnapshot{
		CartID:          snapshot.CartID,
		UserID:          snapshot.UserID,
		Version:         snapshot.Version,
		Currency:        snapshot.Currency,
		Lines:           lines,
		GuestToken:      snapshot.GuestToken,
		ClearGuestToken: snapshot.ClearGuestToken,
	}
}

func setupOrdersDB(t *testing.T) (*pgxpool.Pool, *sql.DB) {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}

	ctx := context.Background()
	adminDB, err := database.OpenSQL(dsn)
	if err != nil {
		t.Fatalf("open admin database: %v", err)
	}
	t.Cleanup(func() { _ = adminDB.Close() })

	schema := "orders_flow_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:16]
	if _, err := adminDB.ExecContext(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatalf("create schema: %v", err)
	}
	t.Cleanup(func() {
		_, _ = adminDB.ExecContext(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
	})

	testDSN, err := dsnWithSearchPath(dsn, schema)
	if err != nil {
		t.Fatalf("build dsn: %v", err)
	}
	migrationDB, err := database.OpenSQL(testDSN)
	if err != nil {
		t.Fatalf("open migration database: %v", err)
	}
	t.Cleanup(func() { _ = migrationDB.Close() })

	runner, err := kitmigrations.NewMulti(migrationDB, []kitmigrations.Source{
		{Name: "cart", FS: cart.Migrations()},
		{Name: "orders", FS: orders.Migrations()},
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
	t.Cleanup(pool.Close)
	return pool, migrationDB
}

func dsnWithSearchPath(dsn, schema string) (string, error) {
	parsed, err := url.Parse(dsn)
	if err != nil {
		return "", err
	}
	query := parsed.Query()
	query.Set("search_path", schema+",public")
	parsed.RawQuery = query.Encode()
	return parsed.String(), nil
}

type flowResult struct {
	Status int
	Header http.Header
	Body   map[string]any
}

func flowRequest(t *testing.T, handler http.Handler, method, target, body string, headers map[string]string) flowResult {
	t.Helper()
	request := httptest.NewRequest(method, target, bytes.NewReader([]byte(body)))
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	for name, value := range headers {
		request.Header.Set(name, value)
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	result := flowResult{Status: recorder.Code, Header: recorder.Header()}
	if recorder.Body.Len() > 0 {
		if err := json.Unmarshal(recorder.Body.Bytes(), &result.Body); err != nil {
			t.Fatalf("decode %s %s: %v (%s)", method, target, err, recorder.Body.String())
		}
	}
	return result
}

func TestOrdersCheckoutFlow(t *testing.T) {
	pool, db := setupOrdersDB(t)
	variantID := uuid.New()
	productID := uuid.New()
	catalog := flowCatalog{variant: cart.Variant{
		ID:           variantID,
		ProductID:    productID,
		ProductSlug:  "tshirt",
		ProductTitle: "T-Shirt",
		VariantTitle: "Black",
		SKU:          "TSHIRT-BLK",
		PriceAmount:  1000,
		Currency:     "RUB",
		Available:    true,
	}}

	cartModule, err := cart.New(cart.Config{
		DB:       pool,
		Logger:   logger.Nop(),
		Clock:    clock.New(),
		Catalog:  catalog,
		Currency: "RUB",
		CSRF:     cart.CSRFConfig{Disable: true},
		Cookie:   cart.CookieConfig{MaxAge: time.Hour},
		RateLimit: cart.RateLimitConfig{
			Disable: true,
		},
	})
	if err != nil {
		t.Fatalf("cart.New: %v", err)
	}

	ordersModule, err := orders.New(orders.Config{
		DB:     pool,
		Logger: logger.Nop(),
		Clock:  clock.New(),
		Cart:   flowCart{module: cartModule},
		Catalog: flowOrdersCatalog{variant: orders.Variant{
			ID:           variantID,
			ProductID:    productID,
			ProductSlug:  "tshirt",
			ProductTitle: "T-Shirt",
			VariantTitle: "Black",
			SKU:          "TSHIRT-BLK",
			PriceAmount:  1000,
			Currency:     "RUB",
			Available:    true,
		}},
		Access:           flowAccess{},
		GuestToken:       cartModule.GuestToken,
		IdempotencyStore: httpx.NewMemoryIdempotencyStore(),
		Currency:         "RUB",
		DeliveryAmount:   0,
		CSRF:             orders.CSRFConfig{Disable: true},
		RateLimit:        orders.RateLimitConfig{Disable: true},
	})
	if err != nil {
		t.Fatalf("orders.New: %v", err)
	}

	cartHandler := cartModule.Handler()
	add := flowRequest(t, cartHandler, http.MethodPost, "/items", `{"variant_id":"`+variantID.String()+`","quantity":2}`, nil)
	if add.Status != http.StatusOK {
		t.Fatalf("add status = %d: %+v", add.Status, add.Body)
	}
	var cartCookie string
	for _, header := range add.Header.Values("Set-Cookie") {
		if strings.HasPrefix(header, "cart_token=") {
			cartCookie = strings.Split(strings.TrimPrefix(header, "Set-Cookie: "), ";")[0]
		}
	}
	if cartCookie == "" {
		t.Fatal("cart cookie is missing")
	}
	cookieHeader := map[string]string{"Cookie": cartCookie}

	quote := flowRequest(t, ordersModule.Handler(), http.MethodPost, "/quote", `{"shipping_method":"pickup"}`, cookieHeader)
	if quote.Status != http.StatusOK {
		t.Fatalf("quote status = %d: %+v", quote.Status, quote.Body)
	}
	if quote.Header.Get("ETag") != `"2"` {
		t.Fatalf("quote etag = %q", quote.Header.Get("ETag"))
	}

	checkoutBody := `{"customer":{"name":"Alice","email":"alice@example.com","phone":"+7 999 123-45-67"},"shipping":{"method":"pickup","pickup_point":"Office"},"expected_total_amount":2000}`
	checkoutHeaders := map[string]string{
		"Cookie":          cartCookie,
		"If-Match":        `"2"`,
		"Idempotency-Key": "flow-1",
	}
	checkout := flowRequest(t, ordersModule.Handler(), http.MethodPost, "/", checkoutBody, checkoutHeaders)
	if checkout.Status != http.StatusCreated {
		t.Fatalf("checkout status = %d: %+v", checkout.Status, checkout.Body)
	}

	data, ok := checkout.Body["data"].(map[string]any)
	if !ok {
		t.Fatalf("checkout body = %+v", checkout.Body)
	}
	if data["status"] != "pending" || data["total_amount"].(float64) != 2000 {
		t.Fatalf("order = %+v", data)
	}
	number, _ := data["number"].(string)
	if number == "" {
		t.Fatal("order number is empty")
	}

	var itemCount, orderCount int
	if err := db.QueryRow(`SELECT count(*) FROM orders_items`).Scan(&itemCount); err != nil {
		t.Fatalf("count order items: %v", err)
	}
	if err := db.QueryRow(`SELECT count(*) FROM orders_orders`).Scan(&orderCount); err != nil {
		t.Fatalf("count orders: %v", err)
	}
	if itemCount != 1 || orderCount != 1 {
		t.Fatalf("orders = %d, items = %d", orderCount, itemCount)
	}

	var cartItems int
	if err := db.QueryRow(`SELECT count(*) FROM cart_items`).Scan(&cartItems); err != nil {
		t.Fatalf("count cart items: %v", err)
	}
	if cartItems != 0 {
		t.Fatalf("cart items = %d, want 0", cartItems)
	}

	replay := flowRequest(t, ordersModule.Handler(), http.MethodPost, "/", checkoutBody, checkoutHeaders)
	if replay.Status != http.StatusCreated {
		t.Fatalf("replay status = %d: %+v", replay.Status, replay.Body)
	}
	if replay.Header.Get("Idempotent-Replayed") != "true" {
		t.Fatalf("replay header = %q", replay.Header.Get("Idempotent-Replayed"))
	}

	lookup := flowRequest(t, ordersModule.Handler(), http.MethodPost, "/lookup", `{"number":"`+number+`","email":"alice@example.com"}`, nil)
	if lookup.Status != http.StatusOK {
		t.Fatalf("lookup status = %d: %+v", lookup.Status, lookup.Body)
	}
}
