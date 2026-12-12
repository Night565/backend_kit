package application

import (
	"context"
	stderrors "errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/core/clock"
	"github.com/Night565/backend_kit/core/database"
	"github.com/Night565/backend_kit/core/events"
	"github.com/Night565/backend_kit/modules/orders/internal/application/ports"
	"github.com/Night565/backend_kit/modules/orders/internal/domain"
)

func TestQuote(t *testing.T) {
	service, _, _, _, _ := newTestService(t)
	quote, err := service.Quote(context.Background(), QuoteInput{
		Identity:       ports.CartIdentity{GuestToken: "token"},
		ShippingMethod: domain.ShippingDelivery,
	})
	if err != nil {
		t.Fatalf("Quote: %v", err)
	}
	if quote.SubtotalAmount != 399800 || quote.DeliveryAmount != 500 || quote.TotalAmount != 400300 {
		t.Fatalf("quote totals = %+v", quote)
	}
	if len(quote.Items) != 1 || !quote.Items[0].Available {
		t.Fatalf("quote items = %+v", quote.Items)
	}
}

func TestQuoteMarksUnavailable(t *testing.T) {
	service, cart, catalog, _, _ := newTestService(t)
	catalog.variants[testVariantID] = ports.Variant{
		ID:           testVariantID,
		ProductID:    testProductID,
		ProductSlug:  "tshirt",
		ProductTitle: "T-shirt",
		SKU:          "TSHIRT",
		PriceAmount:  199900,
		Currency:     "RUB",
		Available:    false,
	}
	cart.snapshot.Lines[0].AddedUnitPriceAmount = 189900
	quote, err := service.Quote(context.Background(), QuoteInput{
		Identity:       ports.CartIdentity{GuestToken: "token"},
		ShippingMethod: domain.ShippingPickup,
	})
	if err != nil {
		t.Fatalf("Quote: %v", err)
	}
	if quote.UnavailableItemCount != 1 || quote.SubtotalAmount != 0 {
		t.Fatalf("quote = %+v", quote)
	}
}

func TestPlace(t *testing.T) {
	service, _, _, _, publisher := newTestService(t)
	expected := int64(399800)
	order, err := service.Place(context.Background(), PlaceInput{
		Identity:            ports.CartIdentity{GuestToken: "token"},
		ExpectedVersion:     4,
		ExpectedTotalAmount: &expected,
		Customer:            domain.Customer{Name: "Alice", Email: "alice@example.com", Phone: "+7 999 123-45-67"},
		Shipping:            domain.Shipping{Method: domain.ShippingPickup, PickupPoint: "Office"},
	})
	if err != nil {
		t.Fatalf("Place: %v", err)
	}
	if order.Status != domain.StatusPending || order.PaymentStatus != domain.PaymentUnpaid {
		t.Fatalf("order = %+v", order)
	}
	if len(order.Items) != 1 || order.Items[0].Quantity != 2 {
		t.Fatalf("items = %+v", order.Items)
	}
	if len(order.History) != 1 || order.History[0].EventType != "placed" {
		t.Fatalf("history = %+v", order.History)
	}
	if len(publisher.events) != 1 {
		t.Fatalf("events = %d", len(publisher.events))
	}
}

func TestPlaceRejectsChangedTotal(t *testing.T) {
	service, _, _, _, _ := newTestService(t)
	expected := int64(1)
	_, err := service.Place(context.Background(), PlaceInput{
		Identity:            ports.CartIdentity{GuestToken: "token"},
		ExpectedVersion:     4,
		ExpectedTotalAmount: &expected,
		Customer:            domain.Customer{Name: "Alice", Email: "alice@example.com", Phone: "+7 999 123-45-67"},
		Shipping:            domain.Shipping{Method: domain.ShippingPickup},
	})
	if err == nil {
		t.Fatal("expected conflict")
	}
}

func TestPlaceRejectsUnavailableVariant(t *testing.T) {
	service, _, catalog, _, _ := newTestService(t)
	catalog.variants[testVariantID] = ports.Variant{
		ID:        testVariantID,
		ProductID: testProductID,
		Currency:  "RUB",
		Available: false,
	}
	expected := int64(399800)
	_, err := service.Place(context.Background(), PlaceInput{
		Identity:            ports.CartIdentity{GuestToken: "token"},
		ExpectedVersion:     4,
		ExpectedTotalAmount: &expected,
		Customer:            domain.Customer{Name: "Alice", Email: "alice@example.com", Phone: "+7 999 123-45-67"},
		Shipping:            domain.Shipping{Method: domain.ShippingPickup},
	})
	if err == nil {
		t.Fatal("expected conflict")
	}
}

func TestPlaceRetriesNumberCollision(t *testing.T) {
	service, _, _, _, _ := newTestService(t)
	store := service.store.(*fakeStore)
	store.numberConflicts = 1
	expected := int64(399800)
	if _, err := service.Place(context.Background(), PlaceInput{
		Identity:            ports.CartIdentity{GuestToken: "token"},
		ExpectedVersion:     4,
		ExpectedTotalAmount: &expected,
		Customer:            domain.Customer{Name: "Alice", Email: "alice@example.com", Phone: "+7 999 123-45-67"},
		Shipping:            domain.Shipping{Method: domain.ShippingPickup},
	}); err != nil {
		t.Fatalf("Place: %v", err)
	}
}

func TestCancel(t *testing.T) {
	service, _, _, store, publisher := newTestService(t)
	userID := uuid.MustParse("44444444-4444-7444-8444-444444444444")
	order := seedOrder(store, userID, domain.StatusPending, domain.PaymentUnpaid, 1)
	updated, err := service.Cancel(context.Background(), CancelInput{
		OrderID:         order.ID,
		UserID:          userID,
		ExpectedVersion: 1,
		Reason:          "changed my mind",
	})
	if err != nil {
		t.Fatalf("Cancel: %v", err)
	}
	if updated.Status != domain.StatusCancelled || updated.Version != 2 {
		t.Fatalf("order = %+v", updated)
	}
	if len(publisher.events) != 1 {
		t.Fatalf("events = %d", len(publisher.events))
	}
}

func TestCancelRejectsPaidOrder(t *testing.T) {
	service, _, _, store, _ := newTestService(t)
	userID := uuid.MustParse("44444444-4444-7444-8444-444444444444")
	order := seedOrder(store, userID, domain.StatusConfirmed, domain.PaymentPaid, 1)
	_, err := service.Cancel(context.Background(), CancelInput{
		OrderID:         order.ID,
		UserID:          userID,
		ExpectedVersion: 1,
	})
	if err == nil {
		t.Fatal("expected conflict")
	}
}

func TestUpdatePaymentIsIdempotent(t *testing.T) {
	service, _, _, store, _ := newTestService(t)
	order := seedOrder(store, uuid.Nil, domain.StatusPending, domain.PaymentUnpaid, 1)
	paid, err := service.UpdatePayment(context.Background(), PaymentUpdateInput{
		OrderID:   order.ID,
		Status:    domain.PaymentPaid,
		Reference: "pay_1",
		Amount:    order.Totals.TotalAmount,
	})
	if err != nil {
		t.Fatalf("UpdatePayment: %v", err)
	}
	if paid.PaymentStatus != domain.PaymentPaid || paid.Version != 2 {
		t.Fatalf("paid = %+v", paid)
	}
	replay, err := service.UpdatePayment(context.Background(), PaymentUpdateInput{
		OrderID:   order.ID,
		Status:    domain.PaymentPaid,
		Reference: "pay_1",
		Amount:    order.Totals.TotalAmount,
	})
	if err != nil {
		t.Fatalf("replay: %v", err)
	}
	if replay.Version != paid.Version {
		t.Fatalf("replay version = %d", replay.Version)
	}

	refunded, err := service.UpdatePayment(context.Background(), PaymentUpdateInput{
		OrderID:   order.ID,
		Status:    domain.PaymentRefunded,
		Reference: "refund_1",
		Amount:    order.Totals.TotalAmount,
	})
	if err != nil {
		t.Fatalf("refund: %v", err)
	}
	if refunded.PaymentStatus != domain.PaymentRefunded || refunded.RefundReference == nil || *refunded.RefundReference != "refund_1" {
		t.Fatalf("refunded = %+v", refunded)
	}
	if refunded.PaymentReference == nil || *refunded.PaymentReference != "pay_1" {
		t.Fatalf("payment reference = %v", refunded.PaymentReference)
	}
}

func TestAdminUpdate(t *testing.T) {
	service, _, _, store, _ := newTestService(t)
	order := seedOrder(store, uuid.Nil, domain.StatusPending, domain.PaymentUnpaid, 1)
	status := domain.StatusConfirmed
	updated, err := service.AdminUpdate(context.Background(), AdminUpdateInput{
		OrderID:         order.ID,
		ActorID:         uuid.MustParse("55555555-5555-7555-8555-555555555555"),
		ExpectedVersion: 1,
		Status:          &status,
	})
	if err != nil {
		t.Fatalf("AdminUpdate: %v", err)
	}
	if updated.Status != domain.StatusConfirmed || updated.Version != 2 {
		t.Fatalf("order = %+v", updated)
	}
}

func TestGetEnforcesOwnership(t *testing.T) {
	service, _, _, store, _ := newTestService(t)
	userID := uuid.MustParse("44444444-4444-7444-8444-444444444444")
	order := seedOrder(store, userID, domain.StatusPending, domain.PaymentUnpaid, 1)
	if _, err := service.Get(context.Background(), GetInput{OrderID: order.ID, UserID: userID}); err != nil {
		t.Fatalf("Get own: %v", err)
	}
	if _, err := service.Get(context.Background(), GetInput{OrderID: order.ID, UserID: uuid.New()}); err == nil {
		t.Fatal("foreign order must not be visible")
	}
}

func TestListFiltersByUser(t *testing.T) {
	service, _, _, store, _ := newTestService(t)
	userID := uuid.MustParse("44444444-4444-7444-8444-444444444444")
	seedOrder(store, userID, domain.StatusPending, domain.PaymentUnpaid, 1)
	seedOrder(store, uuid.New(), domain.StatusPending, domain.PaymentUnpaid, 1)
	result, err := service.List(context.Background(), ListInput{UserID: &userID, Limit: 20})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(result.Orders) != 1 {
		t.Fatalf("orders = %d", len(result.Orders))
	}
}

var (
	testVariantID = uuid.MustParse("33333333-3333-7333-8333-333333333333")
	testProductID = uuid.MustParse("22222222-2222-7222-8222-222222222222")
)

func newTestService(t *testing.T) (*Service, *fakeCart, *fakeCatalog, *fakeStore, *fakePublisher) {
	t.Helper()
	cart := &fakeCart{snapshot: ports.CartSnapshot{
		CartID:   uuid.MustParse("99999999-9999-7999-8999-999999999999"),
		Version:  4,
		Currency: "RUB",
		Lines: []ports.CartLine{{
			VariantID:            testVariantID,
			ProductID:            testProductID,
			ProductSlug:          "tshirt",
			ProductTitle:         "T-shirt",
			VariantTitle:         "Black / S",
			SKU:                  "TSHIRT-BLK-S",
			Quantity:             2,
			AddedUnitPriceAmount: 199900,
		}},
	}}
	catalog := &fakeCatalog{variants: map[uuid.UUID]ports.Variant{
		testVariantID: {
			ID:           testVariantID,
			ProductID:    testProductID,
			ProductSlug:  "tshirt",
			ProductTitle: "T-shirt",
			VariantTitle: "Black / S",
			SKU:          "TSHIRT-BLK-S",
			PriceAmount:  199900,
			Currency:     "RUB",
			Available:    true,
		},
	}}
	store := newFakeStore()
	publisher := &fakePublisher{}
	service, err := New(Config{
		Store:          store,
		Clock:          clock.NewFake(time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)),
		Cart:           cart,
		Catalog:        catalog,
		Publisher:      publisher,
		Currency:       "RUB",
		DeliveryAmount: 500,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return service, cart, catalog, store, publisher
}

type fakeCart struct {
	snapshot ports.CartSnapshot
}

func (f *fakeCart) CheckoutSnapshot(context.Context, ports.CartIdentity) (ports.CartSnapshot, error) {
	return f.snapshot, nil
}

func (f *fakeCart) Checkout(context.Context, database.DBTX, ports.CartIdentity, int64) (ports.CartCheckout, error) {
	return ports.CartCheckout{CartSnapshot: f.snapshot}, nil
}

type fakeCatalog struct {
	variants map[uuid.UUID]ports.Variant
}

func (f *fakeCatalog) Variants(context.Context, []uuid.UUID) ([]ports.Variant, error) {
	result := make([]ports.Variant, 0, len(f.variants))
	for _, variant := range f.variants {
		result = append(result, variant)
	}
	return result, nil
}

type fakePublisher struct {
	events []events.Event
}

func (f *fakePublisher) Publish(_ context.Context, event events.Event) error {
	f.events = append(f.events, event)
	return nil
}

type fakeStore struct {
	orders          map[uuid.UUID]domain.Order
	items           map[uuid.UUID][]domain.Item
	history         map[uuid.UUID][]domain.HistoryEntry
	numberConflicts int
	createErr       error
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		orders:  make(map[uuid.UUID]domain.Order),
		items:   make(map[uuid.UUID][]domain.Item),
		history: make(map[uuid.UUID][]domain.HistoryEntry),
	}
}

func (f *fakeStore) InTx(ctx context.Context, fn func(context.Context, database.DBTX, ports.Store) error) error {
	return fn(ctx, nil, f)
}

func (f *fakeStore) Orders() ports.OrderRepository    { return &fakeOrderRepository{store: f} }
func (f *fakeStore) Items() ports.ItemRepository      { return &fakeItemRepository{store: f} }
func (f *fakeStore) History() ports.HistoryRepository { return &fakeHistoryRepository{store: f} }

type fakeOrderRepository struct {
	store *fakeStore
}

func (r *fakeOrderRepository) Create(_ context.Context, order domain.Order) error {
	if r.store.createErr != nil {
		return r.store.createErr
	}
	if r.store.numberConflicts > 0 {
		r.store.numberConflicts--
		return ports.ErrNumberConflict
	}
	r.store.orders[order.ID] = order
	return nil
}

func (r *fakeOrderRepository) GetByID(_ context.Context, id uuid.UUID) (domain.Order, error) {
	order, ok := r.store.orders[id]
	if !ok {
		return domain.Order{}, ports.ErrNotFound
	}
	return order, nil
}

func (r *fakeOrderRepository) GetByNumberAndEmail(_ context.Context, number, email string) (domain.Order, error) {
	for _, order := range r.store.orders {
		if order.Number == number && order.Customer.Email == email {
			return order, nil
		}
	}
	return domain.Order{}, ports.ErrNotFound
}

func (r *fakeOrderRepository) List(_ context.Context, filter ports.OrderFilter) ([]domain.Order, error) {
	result := make([]domain.Order, 0)
	for _, order := range r.store.orders {
		if filter.UserID != nil && (order.UserID == nil || *order.UserID != *filter.UserID) {
			continue
		}
		if filter.Status != nil && order.Status != *filter.Status {
			continue
		}
		if filter.PaymentStatus != nil && order.PaymentStatus != *filter.PaymentStatus {
			continue
		}
		result = append(result, order)
	}
	return result, nil
}

func (r *fakeOrderRepository) Save(_ context.Context, order domain.Order, expectedVersion int64) (bool, error) {
	current, ok := r.store.orders[order.ID]
	if !ok || current.Version != expectedVersion {
		return false, nil
	}
	r.store.orders[order.ID] = order
	return true, nil
}

type fakeItemRepository struct {
	store *fakeStore
}

func (r *fakeItemRepository) CreateMany(_ context.Context, items []domain.Item) error {
	if len(items) == 0 {
		return stderrors.New("no items")
	}
	r.store.items[items[0].OrderID] = append(r.store.items[items[0].OrderID], items...)
	return nil
}

func (r *fakeItemRepository) ListByOrder(_ context.Context, orderID uuid.UUID) ([]domain.Item, error) {
	return r.store.items[orderID], nil
}

type fakeHistoryRepository struct {
	store *fakeStore
}

func (r *fakeHistoryRepository) Create(_ context.Context, entry domain.HistoryEntry) error {
	r.store.history[entry.OrderID] = append(r.store.history[entry.OrderID], entry)
	return nil
}

func (r *fakeHistoryRepository) ListByOrder(_ context.Context, orderID uuid.UUID) ([]domain.HistoryEntry, error) {
	return r.store.history[orderID], nil
}

func seedOrder(store *fakeStore, userID uuid.UUID, status domain.Status, payment domain.PaymentStatus, version int64) domain.Order {
	now := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
	orderID := uuid.New()
	var owner *uuid.UUID
	if userID != uuid.Nil {
		value := userID
		owner = &value
	}
	item := domain.Item{
		ID:              uuid.New(),
		OrderID:         orderID,
		VariantID:       testVariantID,
		ProductID:       testProductID,
		ProductSlug:     "tshirt",
		ProductTitle:    "T-shirt",
		SKU:             "TSHIRT",
		Quantity:        2,
		UnitPriceAmount: 199900,
		LineTotalAmount: 399800,
	}
	order := domain.Order{
		ID:            orderID,
		Number:        "ORD-20261212-ABC123",
		UserID:        owner,
		Status:        status,
		PaymentStatus: payment,
		Currency:      "RUB",
		Customer:      domain.Customer{Name: "Alice", Email: "alice@example.com", Phone: "+7 999 123-45-67"},
		Shipping:      domain.Shipping{Method: domain.ShippingPickup},
		Items:         []domain.Item{item},
		Totals:        domain.Totals{SubtotalAmount: 399800, TotalAmount: 399800},
		PlacedAt:      now,
		Version:       version,
		CreatedAt:     now,
		UpdatedAt:     now,
		ItemCount:     1,
		TotalQuantity: 2,
	}
	store.orders[order.ID] = order
	store.items[order.ID] = []domain.Item{item}
	return order
}
