package httpapi

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/core/httpx"
	"github.com/Night565/backend_kit/modules/catalog/internal/application"
	"github.com/Night565/backend_kit/modules/catalog/internal/domain"
)

func (h *Handler) publicCategoryTree(w http.ResponseWriter, r *http.Request) {
	tree, err := h.service.PublicCategoryTree(r.Context())
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	nodes := make([]categoryTreeNode, 0, len(tree))
	for _, node := range tree {
		nodes = append(nodes, categoryNodeToResponse(node))
	}
	httpx.WriteJSON(w, http.StatusOK, categoryTreeResponse{Categories: nodes})
}

func (h *Handler) getPublicCategory(w http.ResponseWriter, r *http.Request) {
	category, err := h.service.GetPublicCategory(r.Context(), chi.URLParam(r, "slug"))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, publicCategoryToResponse(category))
}

func (h *Handler) listCategories(w http.ResponseWriter, r *http.Request) {
	categories, err := h.service.ListCategories(r.Context(), application.ListCategoriesInput{
		Status: r.URL.Query().Get("status"),
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	items := make([]categoryResponse, 0, len(categories))
	for _, category := range categories {
		items = append(items, categoryToResponse(category))
	}
	httpx.WriteJSON(w, http.StatusOK, categoryListResponse{Categories: items})
}

func (h *Handler) createCategory(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(r.Context())
	if !ok {
		httpx.WriteError(w, r, apperrors.Unauthorized("Authentication required"))
		return
	}
	var request categoryRequest
	if !h.decode(w, r, &request) {
		return
	}
	draft, err := categoryDraftFromRequest(request)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	category, err := h.service.CreateCategory(r.Context(), application.CreateCategoryInput{
		ActorID: actor.UserID,
		Draft:   draft,
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	h.writeCategory(w, r, http.StatusCreated, category)
}

func (h *Handler) getCategory(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r, "categoryID")
	if !ok {
		httpx.WriteError(w, r, apperrors.NotFound("Category not found"))
		return
	}
	category, err := h.service.GetCategory(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	etag, err := etagForVersion(category.Version)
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
	httpx.WriteJSON(w, http.StatusOK, categoryToResponse(category))
}

func (h *Handler) updateCategory(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(r.Context())
	if !ok {
		httpx.WriteError(w, r, apperrors.Unauthorized("Authentication required"))
		return
	}
	id, ok := parseID(r, "categoryID")
	if !ok {
		httpx.WriteError(w, r, apperrors.NotFound("Category not found"))
		return
	}
	if r.Header.Get(httpx.IfMatchHeader) == "" {
		httpx.WriteError(w, r, apperrors.PreconditionFailed("If-Match header is required"))
		return
	}

	current, err := h.service.GetCategory(r.Context(), id)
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

	var request categoryRequest
	if !h.decode(w, r, &request) {
		return
	}
	draft, err := categoryDraftFromRequest(request)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	category, err := h.service.UpdateCategory(r.Context(), application.UpdateCategoryInput{
		ActorID:         actor.UserID,
		CategoryID:      id,
		ExpectedVersion: current.Version,
		Draft:           draft,
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	h.writeCategory(w, r, http.StatusOK, category)
}

func (h *Handler) archiveCategory(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(r.Context())
	if !ok {
		httpx.WriteError(w, r, apperrors.Unauthorized("Authentication required"))
		return
	}
	id, ok := parseID(r, "categoryID")
	if !ok {
		httpx.WriteError(w, r, apperrors.NotFound("Category not found"))
		return
	}
	if r.Header.Get(httpx.IfMatchHeader) == "" {
		httpx.WriteError(w, r, apperrors.PreconditionFailed("If-Match header is required"))
		return
	}
	current, err := h.service.GetCategory(r.Context(), id)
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
	if err := h.service.ArchiveCategory(r.Context(), application.ArchiveCategoryInput{
		ActorID:         actor.UserID,
		CategoryID:      id,
		ExpectedVersion: current.Version,
	}); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.NoContent(w)
}

func (h *Handler) unarchiveCategory(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(r.Context())
	if !ok {
		httpx.WriteError(w, r, apperrors.Unauthorized("Authentication required"))
		return
	}
	id, ok := parseID(r, "categoryID")
	if !ok {
		httpx.WriteError(w, r, apperrors.NotFound("Category not found"))
		return
	}
	if r.Header.Get(httpx.IfMatchHeader) == "" {
		httpx.WriteError(w, r, apperrors.PreconditionFailed("If-Match header is required"))
		return
	}
	current, err := h.service.GetCategory(r.Context(), id)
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
	category, err := h.service.UnarchiveCategory(r.Context(), application.UnarchiveCategoryInput{
		ActorID:         actor.UserID,
		CategoryID:      id,
		ExpectedVersion: current.Version,
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	h.writeCategory(w, r, http.StatusOK, category)
}

func (h *Handler) writeCategory(w http.ResponseWriter, r *http.Request, status int, category domain.Category) {
	etag, err := etagForVersion(category.Version)
	if err != nil {
		httpx.WriteError(w, r, apperrors.Internal(err))
		return
	}
	httpx.SetETag(w, etag)
	httpx.WriteJSON(w, status, categoryToResponse(category))
}
