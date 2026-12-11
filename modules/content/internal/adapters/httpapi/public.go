package httpapi

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/core/httpx"
	"github.com/Night565/backend_kit/modules/content/internal/application"
	"github.com/Night565/backend_kit/modules/content/internal/domain"
)

func (h *Handler) listPublished(entryType domain.EntryType) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		page, err := httpx.ParsePage(r, application.DefaultListLimit, application.MaxListLimit)
		if err != nil {
			httpx.WriteError(w, r, err)
			return
		}
		featured, err := parseFeatured(r.URL.Query().Get("featured"))
		if err != nil {
			httpx.WriteError(w, r, err)
			return
		}

		result, err := h.service.ListPublished(r.Context(), application.ListPublishedInput{
			Type:     entryType,
			Tag:      r.URL.Query().Get("tag"),
			Featured: featured,
			Limit:    page.Limit,
			Cursor:   page.Cursor,
		})
		if err != nil {
			httpx.WriteError(w, r, err)
			return
		}

		entries := make([]publishedEntrySummary, 0, len(result.Entries))
		for _, entry := range result.Entries {
			entries = append(entries, publishedToSummary(entry))
		}
		httpx.WritePage(w, r, http.StatusOK, listPublishedResponse{Entries: entries},
			httpx.NewPagination(page.Limit, result.NextCursor))
	}
}

func (h *Handler) getPublished(entryType domain.EntryType) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		entry, err := h.service.GetPublished(r.Context(), entryType, chi.URLParam(r, "slug"))
		if err != nil {
			httpx.WriteError(w, r, err)
			return
		}

		etag, err := httpx.ETagFromVersion(entry.Revision.ID.String())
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
		httpx.WriteJSON(w, http.StatusOK, publishedToResponse(entry))
	}
}
