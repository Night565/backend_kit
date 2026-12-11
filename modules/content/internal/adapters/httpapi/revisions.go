package httpapi

import (
	"net/http"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/core/httpx"
	"github.com/Night565/backend_kit/modules/content/internal/application"
	"github.com/Night565/backend_kit/modules/content/internal/domain"
)

func (h *Handler) listRevisions(entryType domain.EntryType) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := parseID(r, "entryID")
		if !ok {
			httpx.WriteError(w, r, apperrors.NotFound("Content entry not found"))
			return
		}
		page, err := httpx.ParsePage(r, application.DefaultListLimit, application.MaxListLimit)
		if err != nil {
			httpx.WriteError(w, r, err)
			return
		}

		result, err := h.service.ListRevisions(r.Context(), application.ListRevisionsInput{
			Type:    entryType,
			EntryID: id,
			Limit:   page.Limit,
			Cursor:  page.Cursor,
		})
		if err != nil {
			httpx.WriteError(w, r, err)
			return
		}

		revisions := make([]revisionSummary, 0, len(result.Revisions))
		for _, revision := range result.Revisions {
			revisions = append(revisions, revisionToSummary(revision))
		}
		httpx.WritePage(w, r, http.StatusOK, listRevisionsResponse{Revisions: revisions},
			httpx.NewPagination(page.Limit, result.NextCursor))
	}
}

func (h *Handler) getRevision(entryType domain.EntryType) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		entryID, ok := parseID(r, "entryID")
		if !ok {
			httpx.WriteError(w, r, apperrors.NotFound("Content entry not found"))
			return
		}
		revisionID, ok := parseID(r, "revisionID")
		if !ok {
			httpx.WriteError(w, r, apperrors.NotFound("Content revision not found"))
			return
		}

		revision, err := h.service.GetRevision(r.Context(), entryType, entryID, revisionID)
		if err != nil {
			httpx.WriteError(w, r, err)
			return
		}

		etag, err := httpx.ETagFromVersion(revision.ID.String())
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
		httpx.WriteJSON(w, http.StatusOK, revisionToResponse(revision))
	}
}

func (h *Handler) restoreRevision(entryType domain.EntryType) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		actor, ok := h.actor(r.Context())
		if !ok {
			httpx.WriteError(w, r, apperrors.Unauthorized("Authentication required"))
			return
		}
		entryID, ok := parseID(r, "entryID")
		if !ok {
			httpx.WriteError(w, r, apperrors.NotFound("Content entry not found"))
			return
		}
		revisionID, ok := parseID(r, "revisionID")
		if !ok {
			httpx.WriteError(w, r, apperrors.NotFound("Content revision not found"))
			return
		}
		if r.Header.Get(httpx.IfMatchHeader) == "" {
			httpx.WriteError(w, r, apperrors.PreconditionFailed("If-Match header is required"))
			return
		}

		current, err := h.service.GetEntry(r.Context(), entryType, entryID)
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

		entry, err := h.service.RestoreRevision(r.Context(), application.RestoreRevisionInput{
			ActorID:         actor.UserID,
			Type:            entryType,
			EntryID:         entryID,
			RevisionID:      revisionID,
			ExpectedVersion: current.Version,
		})
		if err != nil {
			httpx.WriteError(w, r, err)
			return
		}
		h.writeEntry(w, r, http.StatusOK, entry)
	}
}
