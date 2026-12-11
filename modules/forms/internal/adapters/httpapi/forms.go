package httpapi

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/core/httpx"
	"github.com/Night565/backend_kit/modules/forms/internal/application"
)

func (h *Handler) listForms(w http.ResponseWriter, r *http.Request) {
	page, err := httpx.ParsePage(r, application.DefaultListLimit, application.MaxListLimit)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	result, err := h.service.ListForms(r.Context(), application.ListFormsInput{
		Limit:  page.Limit,
		Cursor: page.Cursor,
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	forms := make([]formResponse, 0, len(result.Forms))
	for _, form := range result.Forms {
		forms = append(forms, formToResponse(form))
	}
	httpx.WritePage(w, r, http.StatusOK, listFormsResponse{Forms: forms},
		httpx.NewPagination(page.Limit, result.NextCursor))
}

func (h *Handler) createForm(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(r.Context())
	if !ok {
		httpx.WriteError(w, r, apperrors.Unauthorized("Authentication required"))
		return
	}

	var request formRequest
	if !h.decode(w, r, &request, h.maxBodyBytes) {
		return
	}

	form, err := h.service.CreateForm(r.Context(), application.CreateFormInput{
		ActorID:     actor.UserID,
		Slug:        request.Slug,
		Title:       request.Title,
		Description: request.Description,
		Status:      request.Status,
		Fields:      fieldsFromRequest(request.Fields),
		Settings:    settingsFromRequest(request.Settings),
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	etag, err := etagForVersion(form.Version)
	if err != nil {
		httpx.WriteError(w, r, apperrors.Internal(err))
		return
	}
	httpx.SetETag(w, etag)
	httpx.WriteJSON(w, http.StatusCreated, formToResponse(form))
}

func (h *Handler) getForm(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r, "formID")
	if !ok {
		httpx.WriteError(w, r, apperrors.NotFound("Form not found"))
		return
	}

	form, err := h.service.GetForm(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	etag, err := etagForVersion(form.Version)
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
	httpx.WriteJSON(w, http.StatusOK, formToResponse(form))
}

func (h *Handler) updateForm(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(r.Context())
	if !ok {
		httpx.WriteError(w, r, apperrors.Unauthorized("Authentication required"))
		return
	}
	id, ok := parseID(r, "formID")
	if !ok {
		httpx.WriteError(w, r, apperrors.NotFound("Form not found"))
		return
	}
	if r.Header.Get(httpx.IfMatchHeader) == "" {
		httpx.WriteError(w, r, apperrors.PreconditionFailed("If-Match header is required"))
		return
	}

	current, err := h.service.GetForm(r.Context(), id)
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

	var request formRequest
	if !h.decode(w, r, &request, h.maxBodyBytes) {
		return
	}

	form, err := h.service.UpdateForm(r.Context(), application.UpdateFormInput{
		ActorID:         actor.UserID,
		FormID:          id,
		ExpectedVersion: current.Version,
		Slug:            request.Slug,
		Title:           request.Title,
		Description:     request.Description,
		Status:          request.Status,
		Fields:          fieldsFromRequest(request.Fields),
		Settings:        settingsFromRequest(request.Settings),
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	newETag, err := etagForVersion(form.Version)
	if err != nil {
		httpx.WriteError(w, r, apperrors.Internal(err))
		return
	}
	httpx.SetETag(w, newETag)
	httpx.WriteJSON(w, http.StatusOK, formToResponse(form))
}

func (h *Handler) archiveForm(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(r.Context())
	if !ok {
		httpx.WriteError(w, r, apperrors.Unauthorized("Authentication required"))
		return
	}
	id, ok := parseID(r, "formID")
	if !ok {
		httpx.WriteError(w, r, apperrors.NotFound("Form not found"))
		return
	}
	if r.Header.Get(httpx.IfMatchHeader) == "" {
		httpx.WriteError(w, r, apperrors.PreconditionFailed("If-Match header is required"))
		return
	}

	current, err := h.service.GetForm(r.Context(), id)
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

	if err := h.service.ArchiveForm(r.Context(), application.ArchiveFormInput{
		ActorID:         actor.UserID,
		FormID:          id,
		ExpectedVersion: current.Version,
	}); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.NoContent(w)
}

func (h *Handler) publicForm(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")
	form, err := h.service.GetPublicForm(r.Context(), slug)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, publicFormToResponse(form))
}

func (h *Handler) submit(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")

	var request submitRequest
	if !h.decode(w, r, &request, h.publicMaxBodyBytes) {
		return
	}

	submission, err := h.service.Submit(r.Context(), application.SubmitInput{
		Slug:      slug,
		Data:      request.Data,
		SourceURL: r.Referer(),
		UserAgent: r.UserAgent(),
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	httpx.WriteJSON(w, http.StatusCreated, submitResponse{
		ID:        submission.ID.String(),
		CreatedAt: submission.CreatedAt,
	})
}
