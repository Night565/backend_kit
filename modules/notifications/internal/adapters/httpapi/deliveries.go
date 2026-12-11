package httpapi

import (
	"net/http"

	"github.com/google/uuid"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/core/httpx"
	"github.com/Night565/backend_kit/modules/notifications/internal/application"
)

func (h *Handler) listDeliveries(w http.ResponseWriter, r *http.Request) {
	page, err := httpx.ParsePage(r, application.DefaultListLimit, application.MaxListLimit)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	from, err := parseTimeQuery(r.URL.Query().Get("from"), "from")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	to, err := parseTimeQuery(r.URL.Query().Get("to"), "to")
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	input := application.ListDeliveriesInput{
		Limit:     page.Limit,
		Cursor:    page.Cursor,
		Status:    r.URL.Query().Get("status"),
		EventName: r.URL.Query().Get("event"),
		From:      from,
		To:        to,
	}
	if raw := r.URL.Query().Get("rule_id"); raw != "" {
		ruleID, err := uuid.Parse(raw)
		if err != nil {
			httpx.WriteError(w, r, apperrors.Validation(apperrors.Detail{Field: "rule_id", Code: "uuid"}))
			return
		}
		input.RuleID = &ruleID
	}

	result, err := h.service.ListDeliveries(r.Context(), input)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	deliveries := make([]deliverySummary, 0, len(result.Deliveries))
	for _, delivery := range result.Deliveries {
		deliveries = append(deliveries, deliveryToSummary(delivery))
	}
	httpx.WritePage(w, r, http.StatusOK, listDeliveriesResponse{Deliveries: deliveries},
		httpx.NewPagination(page.Limit, result.NextCursor))
}

func (h *Handler) getDelivery(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r, "deliveryID")
	if !ok {
		httpx.WriteError(w, r, apperrors.NotFound("Delivery not found"))
		return
	}

	delivery, err := h.service.GetDelivery(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, deliveryToResponse(delivery))
}

func (h *Handler) retryDelivery(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(r.Context())
	if !ok {
		httpx.WriteError(w, r, apperrors.Unauthorized("Authentication required"))
		return
	}
	id, ok := parseID(r, "deliveryID")
	if !ok {
		httpx.WriteError(w, r, apperrors.NotFound("Delivery not found"))
		return
	}

	delivery, err := h.service.RetryDelivery(r.Context(), application.RetryDeliveryInput{
		ActorID:    actor.UserID,
		DeliveryID: id,
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, deliveryToResponse(delivery))
}
