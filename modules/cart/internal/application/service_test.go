package application

import (
	"context"
	stderrors "errors"
	"sort"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/core/clock"
	"github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/core/events"
	"github.com/Night565/backend_kit/core/logger"
	"github.com/Night565/backend_kit/modules/cart/internal/application/ports"
	"github.com/Night565/backend_kit/modules/cart/internal/domain"
)

type fakeCatalog struct {
	variants  map[uuid.UUID]ports.Variant
	err       error
	calls     int
	failAfter int
}

func (f *fakeCatalog) Variants(_ context.Context, ids []uuid.UUID) ([]ports.Variant, error) {
	f.calls++
	if f.err != nil {
		return nil, f.err
	}
	if f.failAfter > 0 && f.calls > f.failAfter {
		return nil, stderrors.New("catalog enrichment failed")
	}
	result := make([]ports.Variant, 0, len(ids))
	for _, id := range ids {
		if variant, ok := f.variants[id]; ok {
			result = append(result, variant)
		}
	}
	return result, nil
}

type fakePublisher struct {
	events []events.Event
	err    error
}

func (p *fakePublisher) Publish(_ context.Context, event events.Event) error {
	p.events = append(p.events, event)
	return p.err
}

type fakeStore struct {
	carts map[uuid.UUID]domain.Cart
	items map[uuid.UUID]domain.Item
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		carts: make(map[uuid.UUID]domain.Cart),
		items: make(map[uuid.UUID]domain.Item),
	}
}

func (s *fakeStore) Carts() ports.CartRepository { return fakeCartRepository{store: s} }
func (s *fakeStore) Items() ports.ItemRepository { return fakeItemRepository{store: s} }

func (s *fakeStore) InTx(ctx context.Context, fn func(context.Context, ports.Store) error) error {
	return fn(ctx, s)
}

type fakeCartRepository struct {
	store *fakeStore
}

func (r fakeCartRepository) Create(_ context.Context, cart domain.Cart) (bool, error) {
	for _, existing := range r.store.carts {
		if cart.UserID != nil && existing.UserID != nil && *cart.UserID == *existing.UserID {
			return false, nil
		}
		if cart.GuestTokenHash != nil && existing.GuestTokenHash != nil &&
			string(cart.GuestTokenHash) == string(existing.GuestTokenHash) {
			return false, nil
		}
	}
	r.store.carts[cart.ID] = cart
	return true, nil
}

func (r fakeCartRepository) LockUser(_ context.Context, _ uuid.UUID) error {
	return nil
}

func (r fakeCartRepository) GetByUserID(_ context.Context, userID uuid.UUID, _ bool) (domain.Cart, error) {
	for _, cart := range r.store.carts {
		if cart.UserID != nil && *cart.UserID == userID {
			return cart, nil
		}
	}
	return domain.Cart{}, ports.ErrNotFound
}

func (r fakeCartRepository) GetByGuestHash(_ context.Context, hash []byte, _ bool) (domain.Cart, error) {
	for _, cart := range r.store.carts {
		if cart.GuestTokenHash != nil && string(cart.GuestTokenHash) == string(hash) {
			return cart, nil
		}
	}
	return domain.Cart{}, ports.ErrNotFound
}

func (r fakeCartRepository) Claim(_ context.Context, cartID, userID uuid.UUID, at time.Time) error {
	cart, ok := r.store.carts[cartID]
	if !ok {
		return ports.ErrNotFound
	}
	cart.UserID = &userID
	cart.GuestTokenHash = nil
	cart.ExpiresAt = nil
	cart.Version++
	cart.UpdatedAt = at
	r.store.carts[cartID] = cart
	return nil
}

func (r fakeCartRepository) Update(_ context.Context, cartID uuid.UUID, expiresAt *time.Time, at time.Time) error {
	cart, ok := r.store.carts[cartID]
	if !ok {
		return ports.ErrNotFound
	}
	cart.Version++
	cart.UpdatedAt = at
	cart.ExpiresAt = expiresAt
	r.store.carts[cartID] = cart
	return nil
}

func (r fakeCartRepository) Delete(_ context.Context, cartID uuid.UUID) error {
	delete(r.store.carts, cartID)
	for id, item := range r.store.items {
		if item.CartID == cartID {
			delete(r.store.items, id)
		}
	}
	return nil
}

func (r fakeCartRepository) PurgeExpired(_ context.Context, at time.Time, limit int) (int, error) {
	removed := 0
	for id, cart := range r.store.carts {
		if removed >= limit {
			break
		}
		if cart.Expired(at) {
			delete(r.store.carts, id)
			removed++
		}
	}
	return removed, nil
}

func (r fakeCartRepository) PurgeEmpty(_ context.Context, before time.Time, limit int) (int, error) {
	removed := 0
	for id, cart := range r.store.carts {
		if removed >= limit {
			break
		}
		if cart.UpdatedAt.After(before) {
			continue
		}
		empty := true
		for _, item := range r.store.items {
			if item.CartID == id {
				empty = false
				break
			}
		}
		if empty {
			delete(r.store.carts, id)
			removed++
		}
	}
	return removed, nil
}

type fakeItemRepository struct {
	store *fakeStore
}

func (r fakeItemRepository) ListByCart(_ context.Context, cartID uuid.UUID) ([]domain.Item, error) {
	items := make([]domain.Item, 0)
	for _, item := range r.store.items {
		if item.CartID == cartID {
			items = append(items, item)
		}
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].CreatedAt.Equal(items[j].CreatedAt) {
			return items[i].ID.String() < items[j].ID.String()
		}
		return items[i].CreatedAt.Before(items[j].CreatedAt)
	})
	return items, nil
}

func (r fakeItemRepository) Add(_ context.Context, item domain.Item, maxQuantity int) (domain.Item, error) {
	for id, existing := range r.store.items {
		if existing.CartID != item.CartID || existing.VariantID != item.VariantID {
			continue
		}
		if existing.Quantity+item.Quantity > maxQuantity {
			return domain.Item{}, ports.ErrQuantityLimit
		}
		existing.Quantity += item.Quantity
		existing.UpdatedAt = item.UpdatedAt
		r.store.items[id] = existing
		return existing, nil
	}
	r.store.items[item.ID] = item
	return item, nil
}

func (r fakeItemRepository) UpsertCapped(_ context.Context, item domain.Item, maxQuantity int) error {
	for id, existing := range r.store.items {
		if existing.CartID != item.CartID || existing.VariantID != item.VariantID {
			continue
		}
		existing.Quantity += item.Quantity
		if existing.Quantity > maxQuantity {
			existing.Quantity = maxQuantity
		}
		existing.UpdatedAt = item.UpdatedAt
		r.store.items[id] = existing
		return nil
	}
	r.store.items[item.ID] = item
	return nil
}

func (r fakeItemRepository) SetQuantity(_ context.Context, cartID, itemID uuid.UUID, quantity int, at time.Time) (bool, error) {
	item, ok := r.store.items[itemID]
	if !ok || item.CartID != cartID {
		return false, nil
	}
	item.Quantity = quantity
	item.UpdatedAt = at
	r.store.items[itemID] = item
	return true, nil
}

func (r fakeItemRepository) Delete(_ context.Context, cartID, itemID uuid.UUID) (bool, error) {
	item, ok := r.store.items[itemID]
	if !ok || item.CartID != cartID {
		return false, nil
	}
	delete(r.store.items, itemID)
	return true, nil
}

func (r fakeItemRepository) DeleteAll(_ context.Context, cartID uuid.UUID) (int64, error) {
	var removed int64
	for id, item := range r.store.items {
		if item.CartID == cartID {
			delete(r.store.items, id)
			removed++
		}
	}
	return removed, nil
}

type testEnv struct {
	service   *Service
	store     *fakeStore
	catalog   *fakeCatalog
	publisher *fakePublisher
	clock     *clock.Fake
	now       time.Time
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	now := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
	fakeClock := clock.NewFake(now)
	store := newFakeStore()
	catalog := &fakeCatalog{variants: make(map[uuid.UUID]ports.Variant)}
	publisher := &fakePublisher{}
	service, err := New(Config{
		Store:          store,
		Clock:          fakeClock,
		Logger:         logger.Nop(),
		Catalog:        catalog,
		Publisher:      publisher,
		Currency:       "RUB",
		Limits:         domain.Limits{MaxItems: 3, MaxQuantityPerLine: 5},
		GuestRetention: 24 * time.Hour,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return &testEnv{
		service:   service,
		store:     store,
		catalog:   catalog,
		publisher: publisher,
		clock:     fakeClock,
		now:       now,
	}
}

func (e *testEnv) addVariant(id, productID uuid.UUID, price int64) {
	e.catalog.variants[id] = ports.Variant{
		ID:           id,
		ProductID:    productID,
		ProductSlug:  "product-" + id.String()[:8],
		ProductTitle: "Product",
		VariantTitle: "Variant",
		SKU:          "SKU-" + id.String()[:8],
		PriceAmount:  price,
		Currency:     "RUB",
		Available:    true,
	}
}

func requireCode(t *testing.T, err error, code errors.Code) {
	t.Helper()
	appErr, ok := errors.From(err)
	if !ok {
		t.Fatalf("error = %v, want *errors.Error", err)
	}
	if appErr.Code != code {
		t.Fatalf("code = %s, want %s (%v)", appErr.Code, code, err)
	}
}

func TestAddGuestCreatesCart(t *testing.T) {
	env := newTestEnv(t)
	variantID := uuid.New()
	productID := uuid.New()
	env.addVariant(variantID, productID, 1000)

	session, err := env.service.Add(context.Background(), AddInput{
		VariantID: variantID,
		Quantity:  2,
	})
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	if session.GuestToken == "" {
		t.Fatal("guest token is empty")
	}
	if session.ClearGuestToken {
		t.Fatal("clear guest token flag is set")
	}
	if session.Cart.ID == nil || session.Cart.ItemCount != 1 || session.Cart.TotalQuantity != 2 {
		t.Fatalf("cart = %+v", session.Cart)
	}
	if session.Cart.SubtotalAmount != 2000 {
		t.Fatalf("subtotal = %d, want 2000", session.Cart.SubtotalAmount)
	}
	if len(env.store.carts) != 1 {
		t.Fatalf("carts = %d, want 1", len(env.store.carts))
	}
	for _, cart := range env.store.carts {
		if cart.GuestTokenHash == nil || len(cart.GuestTokenHash) != 32 {
			t.Fatalf("guest token hash = %v", cart.GuestTokenHash)
		}
		if cart.ExpiresAt == nil || !cart.ExpiresAt.Equal(env.now.Add(24*time.Hour)) {
			t.Fatalf("expires at = %v", cart.ExpiresAt)
		}
	}
	if len(env.publisher.events) != 1 || env.publisher.events[0].EventName() != ports.EventUpdated {
		t.Fatalf("events = %+v", env.publisher.events)
	}
}

func TestAddAccumulatesQuantityAndEnforcesLimit(t *testing.T) {
	env := newTestEnv(t)
	variantID := uuid.New()
	env.addVariant(variantID, uuid.New(), 100)

	first, err := env.service.Add(context.Background(), AddInput{VariantID: variantID, Quantity: 2})
	if err != nil {
		t.Fatalf("first Add: %v", err)
	}
	second, err := env.service.Add(context.Background(), AddInput{
		Identity:  Identity{GuestToken: first.GuestToken},
		VariantID: variantID,
		Quantity:  2,
	})
	if err != nil {
		t.Fatalf("second Add: %v", err)
	}
	if second.Cart.TotalQuantity != 4 {
		t.Fatalf("total quantity = %d, want 4", second.Cart.TotalQuantity)
	}

	_, err = env.service.Add(context.Background(), AddInput{
		Identity:  Identity{GuestToken: first.GuestToken},
		VariantID: variantID,
		Quantity:  2,
	})
	requireCode(t, err, errors.CodeValidation)
}

func TestAddRejectsUnknownUnavailableAndForeignCurrency(t *testing.T) {
	env := newTestEnv(t)
	_, err := env.service.Add(context.Background(), AddInput{VariantID: uuid.New(), Quantity: 1})
	requireCode(t, err, errors.CodeNotFound)

	variantID := uuid.New()
	env.addVariant(variantID, uuid.New(), 100)
	variant := env.catalog.variants[variantID]
	variant.Available = false
	env.catalog.variants[variantID] = variant
	_, err = env.service.Add(context.Background(), AddInput{VariantID: variantID, Quantity: 1})
	requireCode(t, err, errors.CodeConflict)

	variant.Available = true
	variant.Currency = "USD"
	env.catalog.variants[variantID] = variant
	_, err = env.service.Add(context.Background(), AddInput{VariantID: variantID, Quantity: 1})
	requireCode(t, err, errors.CodeConflict)
}

func TestAddValidatesQuantity(t *testing.T) {
	env := newTestEnv(t)
	variantID := uuid.New()
	env.addVariant(variantID, uuid.New(), 100)
	_, err := env.service.Add(context.Background(), AddInput{VariantID: variantID, Quantity: 0})
	requireCode(t, err, errors.CodeValidation)
	_, err = env.service.Add(context.Background(), AddInput{VariantID: variantID, Quantity: 6})
	requireCode(t, err, errors.CodeValidation)
}

func TestAddEnforcesMaxItems(t *testing.T) {
	env := newTestEnv(t)
	firstID := uuid.New()
	secondID := uuid.New()
	thirdID := uuid.New()
	fourthID := uuid.New()
	env.addVariant(firstID, uuid.New(), 100)
	env.addVariant(secondID, uuid.New(), 100)
	env.addVariant(thirdID, uuid.New(), 100)
	env.addVariant(fourthID, uuid.New(), 100)

	first, err := env.service.Add(context.Background(), AddInput{VariantID: firstID, Quantity: 1})
	if err != nil {
		t.Fatalf("first Add: %v", err)
	}
	_, err = env.service.Add(context.Background(), AddInput{
		Identity:  Identity{GuestToken: first.GuestToken},
		VariantID: secondID,
		Quantity:  1,
	})
	if err != nil {
		t.Fatalf("second Add: %v", err)
	}
	_, err = env.service.Add(context.Background(), AddInput{
		Identity:  Identity{GuestToken: first.GuestToken},
		VariantID: thirdID,
		Quantity:  1,
	})
	if err != nil {
		t.Fatalf("third Add: %v", err)
	}
	_, err = env.service.Add(context.Background(), AddInput{
		Identity:  Identity{GuestToken: first.GuestToken},
		VariantID: fourthID,
		Quantity:  1,
	})
	requireCode(t, err, errors.CodeValidation)

	if _, err := env.service.Add(context.Background(), AddInput{
		Identity:  Identity{GuestToken: first.GuestToken},
		VariantID: firstID,
		Quantity:  1,
	}); err != nil {
		t.Fatalf("add at max items: %v", err)
	}
}

func TestUpdateRequiresVersionAndUpdatesQuantity(t *testing.T) {
	env := newTestEnv(t)
	variantID := uuid.New()
	env.addVariant(variantID, uuid.New(), 100)
	session, err := env.service.Add(context.Background(), AddInput{VariantID: variantID, Quantity: 1})
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	item := session.Cart.Items[0]

	_, err = env.service.Update(context.Background(), UpdateInput{
		Identity:        Identity{GuestToken: session.GuestToken},
		ItemID:          item.ID,
		Quantity:        3,
		ExpectedVersion: session.Cart.Version + 1,
	})
	requireCode(t, err, errors.CodePreconditionFailed)

	updated, err := env.service.Update(context.Background(), UpdateInput{
		Identity:        Identity{GuestToken: session.GuestToken},
		ItemID:          item.ID,
		Quantity:        3,
		ExpectedVersion: session.Cart.Version,
	})
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if updated.Cart.TotalQuantity != 3 || updated.Cart.Version != session.Cart.Version+1 {
		t.Fatalf("cart = %+v", updated.Cart)
	}
}

func TestRemoveAndClear(t *testing.T) {
	env := newTestEnv(t)
	variantID := uuid.New()
	env.addVariant(variantID, uuid.New(), 100)
	session, err := env.service.Add(context.Background(), AddInput{VariantID: variantID, Quantity: 2})
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	identity := Identity{GuestToken: session.GuestToken}

	removed, err := env.service.Remove(context.Background(), RemoveInput{
		Identity: identity,
		ItemID:   session.Cart.Items[0].ID,
	})
	if err != nil {
		t.Fatalf("Remove: %v", err)
	}
	if removed.Cart.ItemCount != 0 || removed.Cart.SubtotalAmount != 0 {
		t.Fatalf("cart = %+v", removed.Cart)
	}

	cleared, err := env.service.Clear(context.Background(), identity)
	if err != nil {
		t.Fatalf("Clear: %v", err)
	}
	if cleared.Cart.ID == nil || cleared.Cart.Version != removed.Cart.Version+1 {
		t.Fatalf("cart = %+v", cleared.Cart)
	}
}

func TestRemoveMissingItem(t *testing.T) {
	env := newTestEnv(t)
	variantID := uuid.New()
	env.addVariant(variantID, uuid.New(), 100)
	session, err := env.service.Add(context.Background(), AddInput{VariantID: variantID, Quantity: 1})
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	_, err = env.service.Remove(context.Background(), RemoveInput{
		Identity: Identity{GuestToken: session.GuestToken},
		ItemID:   uuid.New(),
	})
	requireCode(t, err, errors.CodeNotFound)
}

func TestGetMarksUnavailableAndPriceChanged(t *testing.T) {
	env := newTestEnv(t)
	variantID := uuid.New()
	productID := uuid.New()
	env.addVariant(variantID, productID, 1000)
	session, err := env.service.Add(context.Background(), AddInput{VariantID: variantID, Quantity: 2})
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	identity := Identity{GuestToken: session.GuestToken}

	variant := env.catalog.variants[variantID]
	variant.PriceAmount = 1200
	env.catalog.variants[variantID] = variant

	view, err := env.service.Get(context.Background(), identity)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	line := view.Cart.Items[0]
	if !line.PriceChanged {
		t.Fatal("price change is not detected")
	}
	if line.UnitPriceAmount != 1200 || line.AddedUnitPriceAmount != 1000 {
		t.Fatalf("line prices = %+v", line)
	}
	if view.Cart.SubtotalAmount != 2400 {
		t.Fatalf("subtotal = %d, want 2400", view.Cart.SubtotalAmount)
	}

	variant.Available = false
	env.catalog.variants[variantID] = variant
	view, err = env.service.Get(context.Background(), identity)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if view.Cart.Items[0].Available || view.Cart.SubtotalAmount != 0 || view.Cart.UnavailableItemCount != 1 {
		t.Fatalf("cart = %+v", view.Cart)
	}
}

func TestGetFallsBackToSnapshotForRemovedVariant(t *testing.T) {
	env := newTestEnv(t)
	variantID := uuid.New()
	env.addVariant(variantID, uuid.New(), 1000)
	session, err := env.service.Add(context.Background(), AddInput{VariantID: variantID, Quantity: 1})
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	delete(env.catalog.variants, variantID)

	view, err := env.service.Get(context.Background(), Identity{GuestToken: session.GuestToken})
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	line := view.Cart.Items[0]
	if line.Available {
		t.Fatal("removed variant must be unavailable")
	}
	if line.ProductTitle == "" || line.SKU == "" || line.UnitPriceAmount != 1000 {
		t.Fatalf("line snapshot = %+v", line)
	}
	if view.Cart.SubtotalAmount != 0 {
		t.Fatalf("subtotal = %d, want 0", view.Cart.SubtotalAmount)
	}
}

func TestGetEmptyCart(t *testing.T) {
	env := newTestEnv(t)
	session, err := env.service.Get(context.Background(), Identity{})
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if session.Cart.ID != nil || session.Cart.Version != 0 || len(session.Cart.Items) != 0 {
		t.Fatalf("cart = %+v", session.Cart)
	}
	if session.GuestToken != "" || session.ClearGuestToken {
		t.Fatalf("session = %+v", session)
	}
	if len(env.store.carts) != 0 {
		t.Fatal("GET created a cart")
	}
}

func TestMergeGuestIntoExistingUserCart(t *testing.T) {
	env := newTestEnv(t)
	userID := uuid.New()
	guestVariantID := uuid.New()
	userVariantID := uuid.New()
	sharedVariantID := uuid.New()
	env.addVariant(guestVariantID, uuid.New(), 100)
	env.addVariant(userVariantID, uuid.New(), 200)
	env.addVariant(sharedVariantID, uuid.New(), 300)

	guest, err := env.service.Add(context.Background(), AddInput{VariantID: guestVariantID, Quantity: 1})
	if err != nil {
		t.Fatalf("guest Add: %v", err)
	}
	if _, err := env.service.Add(context.Background(), AddInput{
		Identity:  Identity{GuestToken: guest.GuestToken},
		VariantID: sharedVariantID,
		Quantity:  1,
	}); err != nil {
		t.Fatalf("guest Add shared: %v", err)
	}

	_, err = env.service.Add(context.Background(), AddInput{
		Identity:  Identity{UserID: userID},
		VariantID: userVariantID,
		Quantity:  1,
	})
	if err != nil {
		t.Fatalf("user Add: %v", err)
	}
	if _, err := env.service.Add(context.Background(), AddInput{
		Identity:  Identity{UserID: userID},
		VariantID: sharedVariantID,
		Quantity:  2,
	}); err != nil {
		t.Fatalf("user Add shared: %v", err)
	}

	env.publisher.events = nil
	merged, err := env.service.Get(context.Background(), Identity{UserID: userID, GuestToken: guest.GuestToken})
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if !merged.ClearGuestToken || merged.GuestToken != "" {
		t.Fatalf("session = %+v", merged)
	}
	if merged.Cart.ItemCount != 3 {
		t.Fatalf("items = %d, want 3", merged.Cart.ItemCount)
	}
	if merged.Cart.TotalQuantity != 5 {
		t.Fatalf("total quantity = %d, want 5", merged.Cart.TotalQuantity)
	}
	if merged.Cart.SubtotalAmount != 100+200+900 {
		t.Fatalf("subtotal = %d, want 1200", merged.Cart.SubtotalAmount)
	}
	if len(env.store.carts) != 1 {
		t.Fatalf("carts = %d, want 1", len(env.store.carts))
	}
	if len(env.publisher.events) != 1 {
		t.Fatalf("merge events = %d, want 1", len(env.publisher.events))
	}
}

func TestMergeClaimsGuestCartWhenUserHasNone(t *testing.T) {
	env := newTestEnv(t)
	variantID := uuid.New()
	env.addVariant(variantID, uuid.New(), 100)
	guest, err := env.service.Add(context.Background(), AddInput{VariantID: variantID, Quantity: 2})
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	userID := uuid.New()

	claimed, err := env.service.Get(context.Background(), Identity{UserID: userID, GuestToken: guest.GuestToken})
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if claimed.Cart.ID == nil || *claimed.Cart.ID != *guest.Cart.ID {
		t.Fatal("guest cart was not claimed")
	}
	if claimed.Cart.TotalQuantity != 2 || !claimed.ClearGuestToken {
		t.Fatalf("session = %+v", claimed)
	}
	stored := env.store.carts[*guest.Cart.ID]
	if stored.UserID == nil || *stored.UserID != userID || stored.ExpiresAt != nil || stored.GuestTokenHash != nil {
		t.Fatalf("stored cart = %+v", stored)
	}
}

func TestExpiredGuestCartIsCleared(t *testing.T) {
	env := newTestEnv(t)
	variantID := uuid.New()
	env.addVariant(variantID, uuid.New(), 100)
	guest, err := env.service.Add(context.Background(), AddInput{VariantID: variantID, Quantity: 1})
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	env.clock.Advance(25 * time.Hour)

	view, err := env.service.Get(context.Background(), Identity{GuestToken: guest.GuestToken})
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if !view.ClearGuestToken || view.Cart.ID != nil {
		t.Fatalf("session = %+v", view)
	}
	if len(env.store.carts) != 0 {
		t.Fatalf("carts = %d, want 0", len(env.store.carts))
	}
}

func TestGuestRetentionIsRefreshedOnMutation(t *testing.T) {
	env := newTestEnv(t)
	variantID := uuid.New()
	env.addVariant(variantID, uuid.New(), 100)
	guest, err := env.service.Add(context.Background(), AddInput{VariantID: variantID, Quantity: 1})
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	env.clock.Advance(12 * time.Hour)
	if _, err := env.service.Add(context.Background(), AddInput{
		Identity:  Identity{GuestToken: guest.GuestToken},
		VariantID: variantID,
		Quantity:  1,
	}); err != nil {
		t.Fatalf("Add: %v", err)
	}
	stored := env.store.carts[*guest.Cart.ID]
	want := env.now.Add(12*time.Hour + 24*time.Hour)
	if stored.ExpiresAt == nil || !stored.ExpiresAt.Equal(want) {
		t.Fatalf("expires at = %v, want %v", stored.ExpiresAt, want)
	}
}

func TestCatalogFailureDoesNotCreateCart(t *testing.T) {
	env := newTestEnv(t)
	env.catalog.err = stderrors.New("catalog down")

	_, err := env.service.Add(context.Background(), AddInput{VariantID: uuid.New(), Quantity: 1})
	requireCode(t, err, errors.CodeUnavailable)
	if len(env.store.carts) != 0 {
		t.Fatal("cart was created on catalog failure")
	}
}

func TestGetMergesOnlyWhenGuestCartPresent(t *testing.T) {
	env := newTestEnv(t)
	variantID := uuid.New()
	env.addVariant(variantID, uuid.New(), 100)
	userID := uuid.New()
	if _, err := env.service.Add(context.Background(), AddInput{
		Identity:  Identity{UserID: userID},
		VariantID: variantID,
		Quantity:  1,
	}); err != nil {
		t.Fatalf("Add: %v", err)
	}
	env.publisher.events = nil

	if _, err := env.service.Get(context.Background(), Identity{UserID: userID}); err != nil {
		t.Fatalf("Get: %v", err)
	}
	if len(env.publisher.events) != 0 {
		t.Fatalf("events = %d, want 0", len(env.publisher.events))
	}
}

func TestMutationFallsBackWhenEnrichmentFails(t *testing.T) {
	env := newTestEnv(t)
	firstID := uuid.New()
	secondID := uuid.New()
	env.addVariant(firstID, uuid.New(), 100)
	env.addVariant(secondID, uuid.New(), 200)

	first, err := env.service.Add(context.Background(), AddInput{VariantID: firstID, Quantity: 1})
	if err != nil {
		t.Fatalf("first Add: %v", err)
	}
	env.catalog.failAfter = env.catalog.calls + 1

	second, err := env.service.Add(context.Background(), AddInput{
		Identity:  Identity{GuestToken: first.GuestToken},
		VariantID: secondID,
		Quantity:  2,
	})
	if err != nil {
		t.Fatalf("second Add: %v", err)
	}
	if second.Cart.ItemCount != 2 || second.Cart.TotalQuantity != 3 {
		t.Fatalf("fallback cart = %+v", second.Cart)
	}
	if second.Cart.SubtotalAmount != 100+400 {
		t.Fatalf("fallback subtotal = %d, want 500", second.Cart.SubtotalAmount)
	}
	if len(env.store.items) != 2 {
		t.Fatalf("items = %d, want 2", len(env.store.items))
	}
}

func TestGetReturnsUnavailableWhenCatalogFails(t *testing.T) {
	env := newTestEnv(t)
	variantID := uuid.New()
	env.addVariant(variantID, uuid.New(), 100)
	session, err := env.service.Add(context.Background(), AddInput{VariantID: variantID, Quantity: 1})
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	env.catalog.err = stderrors.New("catalog down")

	_, err = env.service.Get(context.Background(), Identity{GuestToken: session.GuestToken})
	requireCode(t, err, errors.CodeUnavailable)
}
