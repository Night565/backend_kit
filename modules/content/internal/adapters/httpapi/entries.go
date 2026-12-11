package httpapi

import (
	"net/http"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/core/httpx"
	"github.com/Night565/backend_kit/modules/content/internal/application"
	"github.com/Night565/backend_kit/modules/content/internal/domain"
)

func (h *Handler) listEntries(entryType domain.EntryType) http.HandlerFunc {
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

		result, err := h.service.ListEntries(r.Context(), application.ListEntriesInput{
			Type:     entryType,
			Status:   r.URL.Query().Get("status"),
			Tag:      r.URL.Query().Get("tag"),
			Featured: featured,
			Limit:    page.Limit,
			Cursor:   page.Cursor,
		})
		if err != nil {
			httpx.WriteError(w, r, err)
			return
		}

		now := h.now.Now().UTC()
		entries := make([]entrySummary, 0, len(result.Entries))
		for _, entry := range result.Entries {
			entries = append(entries, entryToSummary(entry, now))
		}
		httpx.WritePage(w, r, http.StatusOK, listEntriesResponse{Entries: entries},
			httpx.NewPagination(page.Limit, result.NextCursor))
	}
}

func (h *Handler) createEntry(entryType domain.EntryType) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		actor, ok := h.actor(r.Context())
		if !ok {
			httpx.WriteError(w, r, apperrors.Unauthorized("Authentication required"))
			return
		}

		var request entryRequest
		if !h.decode(w, r, &request) {
			return
		}
		draft, err := draftFromRequest(request)
		if err != nil {
			httpx.WriteError(w, r, err)
			return
		}

		entry, err := h.service.CreateEntry(r.Context(), application.CreateEntryInput{
			ActorID: actor.UserID,
			Type:    entryType,
			Draft:   draft,
		})
		if err != nil {
			httpx.WriteError(w, r, err)
			return
		}
		h.writeEntry(w, r, http.StatusCreated, entry)
	}
}

func (h *Handler) getEntry(entryType domain.EntryType) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := parseID(r, "entryID")
		if !ok {
			httpx.WriteError(w, r, apperrors.NotFound("Content entry not found"))
			return
		}

		entry, err := h.service.GetEntry(r.Context(), entryType, id)
		if err != nil {
			httpx.WriteError(w, r, err)
			return
		}

		etag, err := etagForVersion(entry.Version)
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
		httpx.WriteJSON(w, http.StatusOK, entryToResponse(entry, h.now.Now().UTC()))
	}
}

func (h *Handler) updateEntry(entryType domain.EntryType) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		actor, ok := h.actor(r.Context())
		if !ok {
			httpx.WriteError(w, r, apperrors.Unauthorized("Authentication required"))
			return
		}
		id, ok := parseID(r, "entryID")
		if !ok {
			httpx.WriteError(w, r, apperrors.NotFound("Content entry not found"))
			return
		}
		if r.Header.Get(httpx.IfMatchHeader) == "" {
			httpx.WriteError(w, r, apperrors.PreconditionFailed("If-Match header is required"))
			return
		}

		current, err := h.service.GetEntry(r.Context(), entryType, id)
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

		var request entryRequest
		if !h.decode(w, r, &request) {
			return
		}
		draft, err := draftFromRequest(request)
		if err != nil {
			httpx.WriteError(w, r, err)
			return
		}

		entry, err := h.service.UpdateEntry(r.Context(), application.UpdateEntryInput{
			ActorID:         actor.UserID,
			EntryID:         id,
			Type:            entryType,
			ExpectedVersion: current.Version,
			Draft:           draft,
		})
		if err != nil {
			httpx.WriteError(w, r, err)
			return
		}
		h.writeEntry(w, r, http.StatusOK, entry)
	}
}

func (h *Handler) archiveEntry(entryType domain.EntryType) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		actor, ok := h.actor(r.Context())
		if !ok {
			httpx.WriteError(w, r, apperrors.Unauthorized("Authentication required"))
			return
		}
		id, ok := parseID(r, "entryID")
		if !ok {
			httpx.WriteError(w, r, apperrors.NotFound("Content entry not found"))
			return
		}
		if r.Header.Get(httpx.IfMatchHeader) == "" {
			httpx.WriteError(w, r, apperrors.PreconditionFailed("If-Match header is required"))
			return
		}

		current, err := h.service.GetEntry(r.Context(), entryType, id)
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

		if err := h.service.ArchiveEntry(r.Context(), application.ArchiveEntryInput{
			ActorID:         actor.UserID,
			EntryID:         id,
			Type:            entryType,
			ExpectedVersion: current.Version,
		}); err != nil {
			httpx.WriteError(w, r, err)
			return
		}
		httpx.NoContent(w)
	}
}

func (h *Handler) publishEntry(entryType domain.EntryType) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		actor, ok := h.actor(r.Context())
		if !ok {
			httpx.WriteError(w, r, apperrors.Unauthorized("Authentication required"))
			return
		}
		id, ok := parseID(r, "entryID")
		if !ok {
			httpx.WriteError(w, r, apperrors.NotFound("Content entry not found"))
			return
		}
		if r.Header.Get(httpx.IfMatchHeader) == "" {
			httpx.WriteError(w, r, apperrors.PreconditionFailed("If-Match header is required"))
			return
		}

		current, err := h.service.GetEntry(r.Context(), entryType, id)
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

		var request publishRequest
		if !h.decodeOptional(w, r, &request) {
			return
		}
		publishedAt, err := parsePublishedAt(request.PublishedAt)
		if err != nil {
			httpx.WriteError(w, r, err)
			return
		}

		entry, err := h.service.PublishEntry(r.Context(), application.PublishEntryInput{
			ActorID:         actor.UserID,
			EntryID:         id,
			Type:            entryType,
			ExpectedVersion: current.Version,
			PublishedAt:     publishedAt,
		})
		if err != nil {
			httpx.WriteError(w, r, err)
			return
		}
		h.writeEntry(w, r, http.StatusOK, entry)
	}
}

func (h *Handler) unpublishEntry(entryType domain.EntryType) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		actor, ok := h.actor(r.Context())
		if !ok {
			httpx.WriteError(w, r, apperrors.Unauthorized("Authentication required"))
			return
		}
		id, ok := parseID(r, "entryID")
		if !ok {
			httpx.WriteError(w, r, apperrors.NotFound("Content entry not found"))
			return
		}
		if r.Header.Get(httpx.IfMatchHeader) == "" {
			httpx.WriteError(w, r, apperrors.PreconditionFailed("If-Match header is required"))
			return
		}

		current, err := h.service.GetEntry(r.Context(), entryType, id)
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

		entry, err := h.service.UnpublishEntry(r.Context(), application.UnpublishEntryInput{
			ActorID:         actor.UserID,
			EntryID:         id,
			Type:            entryType,
			ExpectedVersion: current.Version,
		})
		if err != nil {
			httpx.WriteError(w, r, err)
			return
		}
		h.writeEntry(w, r, http.StatusOK, entry)
	}
}

func (h *Handler) unarchiveEntry(entryType domain.EntryType) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		actor, ok := h.actor(r.Context())
		if !ok {
			httpx.WriteError(w, r, apperrors.Unauthorized("Authentication required"))
			return
		}
		id, ok := parseID(r, "entryID")
		if !ok {
			httpx.WriteError(w, r, apperrors.NotFound("Content entry not found"))
			return
		}
		if r.Header.Get(httpx.IfMatchHeader) == "" {
			httpx.WriteError(w, r, apperrors.PreconditionFailed("If-Match header is required"))
			return
		}

		current, err := h.service.GetEntry(r.Context(), entryType, id)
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

		entry, err := h.service.UnarchiveEntry(r.Context(), application.UnarchiveEntryInput{
			ActorID:         actor.UserID,
			EntryID:         id,
			Type:            entryType,
			ExpectedVersion: current.Version,
		})
		if err != nil {
			httpx.WriteError(w, r, err)
			return
		}
		h.writeEntry(w, r, http.StatusOK, entry)
	}
}

func (h *Handler) writeEntry(w http.ResponseWriter, r *http.Request, status int, entry domain.Entry) {
	etag, err := etagForVersion(entry.Version)
	if err != nil {
		httpx.WriteError(w, r, apperrors.Internal(err))
		return
	}
	httpx.SetETag(w, etag)
	httpx.WriteJSON(w, status, entryToResponse(entry, h.now.Now().UTC()))
}
