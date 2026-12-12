package httpapi

import (
	"net/http"
	"strconv"
	"strings"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/core/httpx"
	"github.com/Night565/backend_kit/modules/seo/internal/application"
	"github.com/Night565/backend_kit/modules/seo/internal/domain"
)

func (h *Handler) listRedirects(w http.ResponseWriter, r *http.Request) {
	page, err := httpx.ParsePage(r, application.DefaultListLimit, application.MaxListLimit)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	enabled, err := parseOptionalBool(r.URL.Query().Get("enabled"))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	result, err := h.service.ListRedirects(r.Context(), application.ListRedirectsInput{
		Query:     r.URL.Query().Get("q"),
		Enabled:   enabled,
		MatchType: r.URL.Query().Get("match_type"),
		Limit:     page.Limit,
		Cursor:    page.Cursor,
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	redirects := make([]redirectResponse, 0, len(result.Redirects))
	for _, redirect := range result.Redirects {
		redirects = append(redirects, redirectToResponse(redirect))
	}
	httpx.WritePage(w, r, http.StatusOK, listRedirectsResponse{Redirects: redirects},
		httpx.NewPagination(page.Limit, result.NextCursor))
}

func (h *Handler) createRedirect(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(r.Context())
	if !ok {
		httpx.WriteError(w, r, apperrors.Unauthorized("Authentication required"))
		return
	}

	var request redirectRequest
	if !h.decode(w, r, &request) {
		return
	}
	draft, err := redirectDraftFromRequest(request)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	redirect, err := h.service.CreateRedirect(r.Context(), application.CreateRedirectInput{
		ActorID: actor.UserID,
		Draft:   draft,
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	h.writeRedirect(w, r, http.StatusCreated, redirect)
}

func (h *Handler) getRedirect(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r, "redirectID")
	if !ok {
		httpx.WriteError(w, r, apperrors.NotFound("SEO redirect not found"))
		return
	}

	redirect, err := h.service.GetRedirect(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	etag, err := etagForVersion(redirect.Version)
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
	httpx.WriteJSON(w, http.StatusOK, redirectToResponse(redirect))
}

func (h *Handler) updateRedirect(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(r.Context())
	if !ok {
		httpx.WriteError(w, r, apperrors.Unauthorized("Authentication required"))
		return
	}
	id, ok := parseID(r, "redirectID")
	if !ok {
		httpx.WriteError(w, r, apperrors.NotFound("SEO redirect not found"))
		return
	}
	if r.Header.Get(httpx.IfMatchHeader) == "" {
		httpx.WriteError(w, r, apperrors.PreconditionFailed("If-Match header is required"))
		return
	}

	current, err := h.service.GetRedirect(r.Context(), id)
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

	var request redirectRequest
	if !h.decode(w, r, &request) {
		return
	}
	draft, err := redirectDraftFromRequest(request)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	redirect, err := h.service.UpdateRedirect(r.Context(), application.UpdateRedirectInput{
		ActorID:         actor.UserID,
		RedirectID:      id,
		ExpectedVersion: current.Version,
		Draft:           draft,
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	h.writeRedirect(w, r, http.StatusOK, redirect)
}

func (h *Handler) deleteRedirect(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(r.Context())
	if !ok {
		httpx.WriteError(w, r, apperrors.Unauthorized("Authentication required"))
		return
	}
	id, ok := parseID(r, "redirectID")
	if !ok {
		httpx.WriteError(w, r, apperrors.NotFound("SEO redirect not found"))
		return
	}
	if r.Header.Get(httpx.IfMatchHeader) == "" {
		httpx.WriteError(w, r, apperrors.PreconditionFailed("If-Match header is required"))
		return
	}

	current, err := h.service.GetRedirect(r.Context(), id)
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

	if err := h.service.DeleteRedirect(r.Context(), application.DeleteRedirectInput{
		ActorID:         actor.UserID,
		RedirectID:      id,
		ExpectedVersion: current.Version,
	}); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.NoContent(w)
}

func (h *Handler) writeRedirect(w http.ResponseWriter, r *http.Request, status int, redirect domain.Redirect) {
	etag, err := etagForVersion(redirect.Version)
	if err != nil {
		httpx.WriteError(w, r, apperrors.Internal(err))
		return
	}
	httpx.SetETag(w, etag)
	httpx.WriteJSON(w, status, redirectToResponse(redirect))
}

func parseOptionalBool(value string) (*bool, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}
	parsed, err := strconv.ParseBool(value)
	if err != nil {
		return nil, apperrors.Validation(apperrors.Detail{Field: "enabled", Code: "boolean"})
	}
	return &parsed, nil
}
