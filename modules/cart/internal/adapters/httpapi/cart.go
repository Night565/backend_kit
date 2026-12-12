package httpapi

import (
	"net/http"

	"github.com/google/uuid"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/core/httpx"
	"github.com/Night565/backend_kit/modules/cart/internal/application"
)

func (h *Handler) getCart(w http.ResponseWriter, r *http.Request) {
	session, err := h.service.Get(r.Context(), h.identityFromRequest(r))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	h.applySession(w, session)
	h.writeCart(w, r, session.Cart, true)
}

func (h *Handler) addItem(w http.ResponseWriter, r *http.Request) {
	var request addRequest
	if !h.decode(w, r, &request) {
		return
	}
	variantID, err := uuid.Parse(request.VariantID)
	if err != nil {
		httpx.WriteError(w, r, apperrors.Validation(apperrors.Detail{Field: "variant_id", Code: "invalid"}))
		return
	}
	session, err := h.service.Add(r.Context(), application.AddInput{
		Identity:  h.identityFromRequest(r),
		VariantID: variantID,
		Quantity:  request.Quantity,
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	h.applySession(w, session)
	h.writeCart(w, r, session.Cart, false)
}

func (h *Handler) updateItem(w http.ResponseWriter, r *http.Request) {
	itemID, ok := parseID(r, "itemID")
	if !ok {
		httpx.WriteError(w, r, apperrors.NotFound("Cart item not found"))
		return
	}
	var request updateRequest
	if !h.decode(w, r, &request) {
		return
	}
	expectedVersion, err := parseIfMatchVersion(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	session, err := h.service.Update(r.Context(), application.UpdateInput{
		Identity:        h.identityFromRequest(r),
		ItemID:          itemID,
		Quantity:        request.Quantity,
		ExpectedVersion: expectedVersion,
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	h.applySession(w, session)
	h.writeCart(w, r, session.Cart, false)
}

func (h *Handler) removeItem(w http.ResponseWriter, r *http.Request) {
	itemID, ok := parseID(r, "itemID")
	if !ok {
		httpx.WriteError(w, r, apperrors.NotFound("Cart item not found"))
		return
	}
	session, err := h.service.Remove(r.Context(), application.RemoveInput{
		Identity: h.identityFromRequest(r),
		ItemID:   itemID,
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	h.applySession(w, session)
	h.writeCart(w, r, session.Cart, false)
}

func (h *Handler) clearCart(w http.ResponseWriter, r *http.Request) {
	session, err := h.service.Clear(r.Context(), h.identityFromRequest(r))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	h.applySession(w, session)
	httpx.NoContent(w)
}

func (h *Handler) writeCart(w http.ResponseWriter, r *http.Request, view application.View, conditional bool) {
	etag, err := etagForVersion(view.Version)
	if err != nil {
		httpx.WriteError(w, r, apperrors.Internal(err))
		return
	}
	httpx.SetETag(w, etag)
	if conditional {
		notModified, err := httpx.CheckIfNoneMatch(r, etag)
		if err != nil {
			httpx.WriteError(w, r, err)
			return
		}
		if notModified {
			httpx.NotModified(w)
			return
		}
	}
	httpx.WriteJSON(w, http.StatusOK, viewToResponse(view))
}
