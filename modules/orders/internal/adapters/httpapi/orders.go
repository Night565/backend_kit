package httpapi

import (
	"net/http"
	"strings"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/core/httpx"
	"github.com/Night565/backend_kit/modules/orders/internal/application"
	"github.com/Night565/backend_kit/modules/orders/internal/application/ports"
	"github.com/Night565/backend_kit/modules/orders/internal/domain"
)

func (h *Handler) quote(w http.ResponseWriter, r *http.Request) {
	var request quoteRequest
	if !h.decode(w, r, &request) {
		return
	}
	method, err := domain.ParseShippingMethod(request.ShippingMethod)
	if err != nil {
		httpx.WriteError(w, r, apperrors.Validation(apperrors.Detail{Field: "shipping_method", Code: "oneof"}))
		return
	}
	identity := h.cartIdentity(r)
	quote, err := h.service.Quote(r.Context(), application.QuoteInput{
		Identity:       ports.CartIdentity{UserID: identity.UserID, GuestToken: identity.GuestToken},
		ShippingMethod: method,
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	etag, err := etagForVersion(quote.CartVersion)
	if err != nil {
		httpx.WriteError(w, r, apperrors.Internal(err))
		return
	}
	httpx.SetETag(w, etag)
	httpx.WriteJSON(w, http.StatusOK, quoteToResponse(quote))
}

func (h *Handler) checkout(w http.ResponseWriter, r *http.Request) {
	expectedVersion, err := parseIfMatchVersion(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	var request checkoutRequest
	if !h.decode(w, r, &request) {
		return
	}
	method, err := domain.ParseShippingMethod(request.Shipping.Method)
	if err != nil {
		httpx.WriteError(w, r, apperrors.Validation(apperrors.Detail{Field: "shipping.method", Code: "oneof"}))
		return
	}
	identity := h.cartIdentity(r)
	order, err := h.service.Place(r.Context(), application.PlaceInput{
		Identity:            ports.CartIdentity{UserID: identity.UserID, GuestToken: identity.GuestToken},
		ExpectedVersion:     expectedVersion,
		ExpectedTotalAmount: request.ExpectedTotalAmount,
		Customer: domain.Customer{
			Name:  request.Customer.Name,
			Email: request.Customer.Email,
			Phone: request.Customer.Phone,
		},
		Shipping: domain.Shipping{
			Method:        method,
			RecipientName: request.Shipping.RecipientName,
			Phone:         request.Shipping.Phone,
			CountryCode:   request.Shipping.CountryCode,
			Region:        request.Shipping.Region,
			City:          request.Shipping.City,
			PostalCode:    request.Shipping.PostalCode,
			AddressLine1:  request.Shipping.AddressLine1,
			AddressLine2:  request.Shipping.AddressLine2,
			PickupPoint:   request.Shipping.PickupPoint,
		},
		Comment: request.Comment,
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	w.Header().Set("Location", strings.TrimSuffix(r.URL.Path, "/")+"/"+order.ID.String())
	h.writeOrder(w, r, order, false, false, http.StatusCreated)
}

func (h *Handler) listMine(w http.ResponseWriter, r *http.Request) {
	current, ok := h.currentIdentity(r.Context())
	if !requireUser(w, r, current, ok) {
		return
	}
	page, err := httpx.ParsePage(r, 20, 100)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	userID := current.UserID
	result, err := h.service.List(r.Context(), application.ListInput{
		UserID: &userID,
		Admin:  false,
		Limit:  page.Limit,
		Cursor: page.Cursor,
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	h.writeList(w, r, page.Limit, result)
}

func (h *Handler) getMine(w http.ResponseWriter, r *http.Request) {
	current, ok := h.currentIdentity(r.Context())
	if !requireUser(w, r, current, ok) {
		return
	}
	orderID, ok := parseID(r, "orderID")
	if !ok {
		httpx.WriteError(w, r, apperrors.NotFound("Order not found"))
		return
	}
	order, err := h.service.Get(r.Context(), application.GetInput{
		OrderID: orderID,
		UserID:  current.UserID,
		Admin:   false,
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	h.writeOrder(w, r, order, false, true, http.StatusOK)
}

func (h *Handler) lookup(w http.ResponseWriter, r *http.Request) {
	var request lookupRequest
	if !h.decode(w, r, &request) {
		return
	}
	order, err := h.service.Lookup(r.Context(), application.LookupInput{
		Number: request.Number,
		Email:  request.Email,
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	h.writeOrder(w, r, order, false, false, http.StatusOK)
}

func (h *Handler) cancelMine(w http.ResponseWriter, r *http.Request) {
	current, ok := h.currentIdentity(r.Context())
	if !requireUser(w, r, current, ok) {
		return
	}
	orderID, ok := parseID(r, "orderID")
	if !ok {
		httpx.WriteError(w, r, apperrors.NotFound("Order not found"))
		return
	}
	expectedVersion, err := parseIfMatchVersion(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	var request cancelRequest
	if !h.decode(w, r, &request) {
		return
	}
	order, err := h.service.Cancel(r.Context(), application.CancelInput{
		OrderID:         orderID,
		UserID:          current.UserID,
		Admin:           false,
		ExpectedVersion: expectedVersion,
		Reason:          request.Reason,
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	h.writeOrder(w, r, order, false, false, http.StatusOK)
}

func (h *Handler) adminList(w http.ResponseWriter, r *http.Request) {
	filter, err := h.adminFilter(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	page, err := httpx.ParsePage(r, 20, 100)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	filter.Admin = true
	filter.Limit = page.Limit
	filter.Cursor = page.Cursor
	result, err := h.service.List(r.Context(), filter)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	h.writeList(w, r, page.Limit, result)
}

func (h *Handler) adminGet(w http.ResponseWriter, r *http.Request) {
	current, ok := h.currentIdentity(r.Context())
	if !requireUser(w, r, current, ok) {
		return
	}
	orderID, ok := parseID(r, "orderID")
	if !ok {
		httpx.WriteError(w, r, apperrors.NotFound("Order not found"))
		return
	}
	order, err := h.service.Get(r.Context(), application.GetInput{
		OrderID:        orderID,
		UserID:         current.UserID,
		Admin:          true,
		IncludeHistory: true,
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	h.writeOrder(w, r, order, true, true, http.StatusOK)
}

func (h *Handler) adminUpdate(w http.ResponseWriter, r *http.Request) {
	current, ok := h.currentIdentity(r.Context())
	if !requireUser(w, r, current, ok) {
		return
	}
	orderID, ok := parseID(r, "orderID")
	if !ok {
		httpx.WriteError(w, r, apperrors.NotFound("Order not found"))
		return
	}
	expectedVersion, err := parseIfMatchVersion(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	var request adminUpdateRequest
	if !h.decode(w, r, &request) {
		return
	}

	var status *domain.Status
	if request.Status != nil {
		parsed, err := domain.ParseStatus(*request.Status)
		if err != nil {
			httpx.WriteError(w, r, apperrors.Validation(apperrors.Detail{Field: "status", Code: "oneof"}))
			return
		}
		status = &parsed
	}
	var paymentStatus *domain.PaymentStatus
	if request.PaymentStatus != nil {
		parsed, err := domain.ParsePaymentStatus(*request.PaymentStatus)
		if err != nil {
			httpx.WriteError(w, r, apperrors.Validation(apperrors.Detail{Field: "payment_status", Code: "oneof"}))
			return
		}
		paymentStatus = &parsed
	}

	order, err := h.service.AdminUpdate(r.Context(), application.AdminUpdateInput{
		OrderID:          orderID,
		ActorID:          current.UserID,
		ExpectedVersion:  expectedVersion,
		Status:           status,
		PaymentStatus:    paymentStatus,
		PaymentReference: request.PaymentReference,
		Comment:          request.Comment,
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	h.writeOrder(w, r, order, true, false, http.StatusOK)
}

func (h *Handler) adminCancel(w http.ResponseWriter, r *http.Request) {
	current, ok := h.currentIdentity(r.Context())
	if !requireUser(w, r, current, ok) {
		return
	}
	orderID, ok := parseID(r, "orderID")
	if !ok {
		httpx.WriteError(w, r, apperrors.NotFound("Order not found"))
		return
	}
	expectedVersion, err := parseIfMatchVersion(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	var request cancelRequest
	if !h.decode(w, r, &request) {
		return
	}
	order, err := h.service.Cancel(r.Context(), application.CancelInput{
		OrderID:         orderID,
		UserID:          current.UserID,
		Admin:           true,
		ExpectedVersion: expectedVersion,
		Reason:          request.Reason,
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	h.writeOrder(w, r, order, true, false, http.StatusOK)
}

func (h *Handler) adminFilter(r *http.Request) (application.ListInput, error) {
	query := r.URL.Query()
	filter := application.ListInput{Admin: true}
	if raw := strings.TrimSpace(query.Get("status")); raw != "" {
		status, err := domain.ParseStatus(raw)
		if err != nil {
			return application.ListInput{}, apperrors.Validation(apperrors.Detail{Field: "status", Code: "oneof"})
		}
		filter.Status = &status
	}
	if raw := strings.TrimSpace(query.Get("payment_status")); raw != "" {
		status, err := domain.ParsePaymentStatus(raw)
		if err != nil {
			return application.ListInput{}, apperrors.Validation(apperrors.Detail{Field: "payment_status", Code: "oneof"})
		}
		filter.PaymentStatus = &status
	}
	filter.Email = strings.TrimSpace(query.Get("email"))
	filter.Number = strings.TrimSpace(query.Get("number"))
	from, err := parseTimeQuery(query.Get("from"), "from")
	if err != nil {
		return application.ListInput{}, err
	}
	to, err := parseTimeQuery(query.Get("to"), "to")
	if err != nil {
		return application.ListInput{}, err
	}
	filter.From = from
	filter.To = to
	return filter, nil
}

func (h *Handler) writeList(w http.ResponseWriter, r *http.Request, limit int, result application.ListResult) {
	orders := make([]orderSummary, 0, len(result.Orders))
	for _, order := range result.Orders {
		orders = append(orders, orderToSummary(order))
	}
	httpx.WritePage(w, r, http.StatusOK, map[string]any{"orders": orders}, httpx.NewPagination(limit, result.NextCursor))
}

func (h *Handler) writeOrder(w http.ResponseWriter, r *http.Request, order domain.Order, admin bool, conditional bool, status int) {
	etag, err := etagForVersion(order.Version)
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
	httpx.WriteJSON(w, status, orderToResponse(order, admin))
}
