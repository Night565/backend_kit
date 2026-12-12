package cart

import (
	"context"
	"fmt"
	"net/http"

	"github.com/Night565/backend_kit/core/database"
	"github.com/Night565/backend_kit/modules/cart/internal/adapters/postgres"
	"github.com/Night565/backend_kit/modules/cart/internal/application"
)

func (m *Module) CheckoutSnapshot(ctx context.Context, identity CheckoutIdentity) (CheckoutSnapshot, error) {
	snapshot, err := m.service.CheckoutSnapshot(ctx, application.Identity{
		UserID:     identity.UserID,
		GuestToken: identity.GuestToken,
	})
	if err != nil {
		return CheckoutSnapshot{}, err
	}
	return checkoutSnapshotFromApplication(snapshot), nil
}

func (m *Module) Checkout(ctx context.Context, tx database.DBTX, identity CheckoutIdentity, expectedVersion int64) (CheckoutResult, error) {
	if tx == nil {
		return CheckoutResult{}, fmt.Errorf("cart: transaction is required")
	}

	result, err := m.service.Checkout(ctx, postgres.NewStoreWithDB(tx), application.Identity{
		UserID:     identity.UserID,
		GuestToken: identity.GuestToken,
	}, expectedVersion)
	if err != nil {
		return CheckoutResult{}, err
	}

	return CheckoutResult{
		CheckoutSnapshot: checkoutSnapshotFromApplication(result.CheckoutSnapshot),
		Event:            result.Event,
	}, nil
}

func (m *Module) GuestToken(r *http.Request) string {
	cookie, err := r.Cookie(m.guestCookie)
	if err != nil {
		return ""
	}
	return cookie.Value
}

func checkoutSnapshotFromApplication(snapshot application.CheckoutSnapshot) CheckoutSnapshot {
	lines := make([]CheckoutLine, 0, len(snapshot.Lines))
	for _, line := range snapshot.Lines {
		lines = append(lines, CheckoutLine{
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
	return CheckoutSnapshot{
		CartID:          snapshot.CartID,
		UserID:          snapshot.UserID,
		Version:         snapshot.Version,
		Currency:        snapshot.Currency,
		Lines:           lines,
		GuestToken:      snapshot.GuestToken,
		ClearGuestToken: snapshot.ClearGuestToken,
	}
}
