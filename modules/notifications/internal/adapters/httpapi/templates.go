package httpapi

import (
	"net/http"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/core/httpx"
	"github.com/Night565/backend_kit/modules/notifications/internal/application"
	"github.com/Night565/backend_kit/modules/notifications/internal/domain"
)

func (h *Handler) listTemplates(w http.ResponseWriter, r *http.Request) {
	page, err := httpx.ParsePage(r, application.DefaultListLimit, application.MaxListLimit)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	result, err := h.service.ListTemplates(r.Context(), application.ListTemplatesInput{
		Limit:  page.Limit,
		Cursor: page.Cursor,
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	templates := make([]templateResponse, 0, len(result.Templates))
	for _, template := range result.Templates {
		templates = append(templates, templateToResponse(template))
	}
	httpx.WritePage(w, r, http.StatusOK, listTemplatesResponse{Templates: templates},
		httpx.NewPagination(page.Limit, result.NextCursor))
}

func (h *Handler) createTemplate(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(r.Context())
	if !ok {
		httpx.WriteError(w, r, apperrors.Unauthorized("Authentication required"))
		return
	}

	var request templateRequest
	if !h.decode(w, r, &request) {
		return
	}

	template, err := h.service.CreateTemplate(r.Context(), application.CreateTemplateInput{
		ActorID:  actor.UserID,
		Key:      request.Key,
		Name:     request.Name,
		Subject:  request.Subject,
		TextBody: request.TextBody,
		HTMLBody: request.HTMLBody,
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	etag, err := etagForVersion(template.Version)
	if err != nil {
		httpx.WriteError(w, r, apperrors.Internal(err))
		return
	}
	httpx.SetETag(w, etag)
	httpx.WriteJSON(w, http.StatusCreated, templateToResponse(template))
}

func (h *Handler) getTemplate(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r, "templateID")
	if !ok {
		httpx.WriteError(w, r, apperrors.NotFound("Template not found"))
		return
	}

	template, err := h.service.GetTemplate(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	etag, err := etagForVersion(template.Version)
	if err != nil {
		httpx.WriteError(w, r, apperrors.Internal(err))
		return
	}
	httpx.SetETag(w, etag)
	notModified, err := httpx.CheckIfNoneMatch(r, etag)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if notModified {
		httpx.NotModified(w)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, templateToResponse(template))
}

func (h *Handler) updateTemplate(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(r.Context())
	if !ok {
		httpx.WriteError(w, r, apperrors.Unauthorized("Authentication required"))
		return
	}
	id, ok := parseID(r, "templateID")
	if !ok {
		httpx.WriteError(w, r, apperrors.NotFound("Template not found"))
		return
	}
	if r.Header.Get(httpx.IfMatchHeader) == "" {
		httpx.WriteError(w, r, apperrors.PreconditionFailed("If-Match header is required"))
		return
	}

	current, err := h.service.GetTemplate(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	etag, err := etagForVersion(current.Version)
	if err != nil {
		httpx.WriteError(w, r, apperrors.Internal(err))
		return
	}
	if err := httpx.CheckIfMatch(r, etag); err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	var request templateUpdateRequest
	if !h.decode(w, r, &request) {
		return
	}

	template, err := h.service.UpdateTemplate(r.Context(), application.UpdateTemplateInput{
		ActorID:         actor.UserID,
		TemplateID:      id,
		ExpectedVersion: current.Version,
		Name:            request.Name,
		Subject:         request.Subject,
		TextBody:        request.TextBody,
		HTMLBody:        request.HTMLBody,
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	newETag, err := etagForVersion(template.Version)
	if err != nil {
		httpx.WriteError(w, r, apperrors.Internal(err))
		return
	}
	httpx.SetETag(w, newETag)
	httpx.WriteJSON(w, http.StatusOK, templateToResponse(template))
}

func (h *Handler) deleteTemplate(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(r.Context())
	if !ok {
		httpx.WriteError(w, r, apperrors.Unauthorized("Authentication required"))
		return
	}
	id, ok := parseID(r, "templateID")
	if !ok {
		httpx.WriteError(w, r, apperrors.NotFound("Template not found"))
		return
	}
	if r.Header.Get(httpx.IfMatchHeader) == "" {
		httpx.WriteError(w, r, apperrors.PreconditionFailed("If-Match header is required"))
		return
	}

	current, err := h.service.GetTemplate(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	etag, err := etagForVersion(current.Version)
	if err != nil {
		httpx.WriteError(w, r, apperrors.Internal(err))
		return
	}
	if err := httpx.CheckIfMatch(r, etag); err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	if err := h.service.DeleteTemplate(r.Context(), application.DeleteTemplateInput{
		ActorID:         actor.UserID,
		TemplateID:      id,
		ExpectedVersion: current.Version,
	}); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.NoContent(w)
}

func (h *Handler) previewTemplate(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r, "templateID")
	if !ok {
		httpx.WriteError(w, r, apperrors.NotFound("Template not found"))
		return
	}

	var request previewRequest
	if !h.decode(w, r, &request) {
		return
	}

	rendered, err := h.service.PreviewTemplate(r.Context(), application.PreviewTemplateInput{
		TemplateID: id,
		Data:       request.Data,
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, renderedResponse{
		Subject: rendered.Subject,
		Text:    rendered.Text,
		HTML:    rendered.HTML,
	})
}

func (h *Handler) testTemplate(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(r.Context())
	if !ok {
		httpx.WriteError(w, r, apperrors.Unauthorized("Authentication required"))
		return
	}
	id, ok := parseID(r, "templateID")
	if !ok {
		httpx.WriteError(w, r, apperrors.NotFound("Template not found"))
		return
	}

	var request testRequest
	if !h.decode(w, r, &request) {
		return
	}

	to := make([]domain.Address, 0, len(request.To))
	for _, raw := range request.To {
		address, err := domain.ParseAddress(raw)
		if err != nil {
			httpx.WriteError(w, r, apperrors.Validation(apperrors.Detail{Field: "to", Code: "email"}))
			return
		}
		to = append(to, address)
	}

	ids, err := h.service.TestTemplate(r.Context(), application.TestTemplateInput{
		ActorID:    actor.UserID,
		TemplateID: id,
		To:         to,
		Data:       request.Data,
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	deliveryIDs := make([]string, 0, len(ids))
	for _, deliveryID := range ids {
		deliveryIDs = append(deliveryIDs, deliveryID.String())
	}
	httpx.WriteJSON(w, http.StatusAccepted, testResponse{DeliveryIDs: deliveryIDs})
}
