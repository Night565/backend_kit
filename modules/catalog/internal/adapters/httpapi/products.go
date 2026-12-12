package httpapi

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/core/httpx"
	"github.com/Night565/backend_kit/modules/catalog/internal/application"
	"github.com/Night565/backend_kit/modules/catalog/internal/domain"
)

func (h *Handler) getSchema(w http.ResponseWriter, r *http.Request) {
	httpx.WriteJSON(w, http.StatusOK, h.service.Schema())
}

func (h *Handler) publicListProducts(w http.ResponseWriter, r *http.Request) {
	input, page, err := h.listProductsInput(r, true)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	result, err := h.service.ListProducts(r.Context(), input)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	products := make([]productSummary, 0, len(result.Products))
	for _, item := range result.Products {
		products = append(products, productToSummary(item, false, h.now.Now().UTC()))
	}
	httpx.WritePage(w, r, http.StatusOK, productListResponse{Products: products},
		httpx.NewPagination(page.Limit, result.NextCursor))
}

func (h *Handler) getPublicProduct(w http.ResponseWriter, r *http.Request) {
	product, err := h.service.GetPublicProduct(r.Context(), chi.URLParam(r, "slug"))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	etag, err := etagForVersion(product.Version)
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
	httpx.WriteJSON(w, http.StatusOK, productToResponse(product, false, h.service.Schema(), h.now.Now().UTC()))
}

func (h *Handler) listProducts(w http.ResponseWriter, r *http.Request) {
	input, page, err := h.listProductsInput(r, false)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	result, err := h.service.ListProducts(r.Context(), input)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	products := make([]productSummary, 0, len(result.Products))
	for _, item := range result.Products {
		products = append(products, productToSummary(item, true, h.now.Now().UTC()))
	}
	httpx.WritePage(w, r, http.StatusOK, productListResponse{Products: products},
		httpx.NewPagination(page.Limit, result.NextCursor))
}

func (h *Handler) createProduct(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(r.Context())
	if !ok {
		httpx.WriteError(w, r, apperrors.Unauthorized("Authentication required"))
		return
	}
	var request productRequest
	if !h.decode(w, r, &request) {
		return
	}
	draft, err := productDraftFromRequest(request)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	product, err := h.service.CreateProduct(r.Context(), application.CreateProductInput{
		ActorID: actor.UserID,
		Draft:   draft,
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	h.writeProduct(w, r, http.StatusCreated, product)
}

func (h *Handler) getProduct(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r, "productID")
	if !ok {
		httpx.WriteError(w, r, apperrors.NotFound("Product not found"))
		return
	}
	product, err := h.service.GetProduct(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	etag, err := etagForVersion(product.Version)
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
	httpx.WriteJSON(w, http.StatusOK, productToResponse(product, true, h.service.Schema(), h.now.Now().UTC()))
}

func (h *Handler) updateProduct(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(r.Context())
	if !ok {
		httpx.WriteError(w, r, apperrors.Unauthorized("Authentication required"))
		return
	}
	id, ok := parseID(r, "productID")
	if !ok {
		httpx.WriteError(w, r, apperrors.NotFound("Product not found"))
		return
	}
	if r.Header.Get(httpx.IfMatchHeader) == "" {
		httpx.WriteError(w, r, apperrors.PreconditionFailed("If-Match header is required"))
		return
	}
	current, err := h.service.GetProduct(r.Context(), id)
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
	var request productRequest
	if !h.decode(w, r, &request) {
		return
	}
	draft, err := productDraftFromRequest(request)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	product, err := h.service.UpdateProduct(r.Context(), application.UpdateProductInput{
		ActorID:                actor.UserID,
		ProductID:              id,
		ExpectedVersion:        current.Version,
		Draft:                  draft,
		ArchiveMissingVariants: request.ArchiveMissingVariants,
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	h.writeProduct(w, r, http.StatusOK, product)
}

func (h *Handler) archiveProduct(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(r.Context())
	if !ok {
		httpx.WriteError(w, r, apperrors.Unauthorized("Authentication required"))
		return
	}
	id, ok := parseID(r, "productID")
	if !ok {
		httpx.WriteError(w, r, apperrors.NotFound("Product not found"))
		return
	}
	if r.Header.Get(httpx.IfMatchHeader) == "" {
		httpx.WriteError(w, r, apperrors.PreconditionFailed("If-Match header is required"))
		return
	}
	current, err := h.service.GetProduct(r.Context(), id)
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
	if err := h.service.ArchiveProduct(r.Context(), application.ArchiveProductInput{
		ActorID:         actor.UserID,
		ProductID:       id,
		ExpectedVersion: current.Version,
	}); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.NoContent(w)
}

func (h *Handler) publishProduct(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(r.Context())
	if !ok {
		httpx.WriteError(w, r, apperrors.Unauthorized("Authentication required"))
		return
	}
	id, ok := parseID(r, "productID")
	if !ok {
		httpx.WriteError(w, r, apperrors.NotFound("Product not found"))
		return
	}
	if r.Header.Get(httpx.IfMatchHeader) == "" {
		httpx.WriteError(w, r, apperrors.PreconditionFailed("If-Match header is required"))
		return
	}
	current, err := h.service.GetProduct(r.Context(), id)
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
	product, err := h.service.PublishProduct(r.Context(), application.PublishProductInput{
		ActorID:         actor.UserID,
		ProductID:       id,
		ExpectedVersion: current.Version,
		PublishedAt:     publishedAt,
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	h.writeProduct(w, r, http.StatusOK, product)
}

func (h *Handler) unpublishProduct(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(r.Context())
	if !ok {
		httpx.WriteError(w, r, apperrors.Unauthorized("Authentication required"))
		return
	}
	id, ok := parseID(r, "productID")
	if !ok {
		httpx.WriteError(w, r, apperrors.NotFound("Product not found"))
		return
	}
	if r.Header.Get(httpx.IfMatchHeader) == "" {
		httpx.WriteError(w, r, apperrors.PreconditionFailed("If-Match header is required"))
		return
	}
	current, err := h.service.GetProduct(r.Context(), id)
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
	product, err := h.service.UnpublishProduct(r.Context(), application.UnpublishProductInput{
		ActorID:         actor.UserID,
		ProductID:       id,
		ExpectedVersion: current.Version,
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	h.writeProduct(w, r, http.StatusOK, product)
}

func (h *Handler) unarchiveProduct(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.actor(r.Context())
	if !ok {
		httpx.WriteError(w, r, apperrors.Unauthorized("Authentication required"))
		return
	}
	id, ok := parseID(r, "productID")
	if !ok {
		httpx.WriteError(w, r, apperrors.NotFound("Product not found"))
		return
	}
	if r.Header.Get(httpx.IfMatchHeader) == "" {
		httpx.WriteError(w, r, apperrors.PreconditionFailed("If-Match header is required"))
		return
	}
	current, err := h.service.GetProduct(r.Context(), id)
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
	product, err := h.service.UnarchiveProduct(r.Context(), application.UnarchiveProductInput{
		ActorID:         actor.UserID,
		ProductID:       id,
		ExpectedVersion: current.Version,
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	h.writeProduct(w, r, http.StatusOK, product)
}

func (h *Handler) writeProduct(w http.ResponseWriter, r *http.Request, status int, product domain.Product) {
	etag, err := etagForVersion(product.Version)
	if err != nil {
		httpx.WriteError(w, r, apperrors.Internal(err))
		return
	}
	httpx.SetETag(w, etag)
	httpx.WriteJSON(w, status, productToResponse(product, true, h.service.Schema(), h.now.Now().UTC()))
}

func (h *Handler) listProductsInput(r *http.Request, public bool) (application.ListProductsInput, httpx.PageRequest, error) {
	page, err := httpx.ParsePage(r, application.DefaultListLimit, application.MaxListLimit)
	if err != nil {
		return application.ListProductsInput{}, httpx.PageRequest{}, err
	}
	minPrice, err := parseOptionalInt64Query(r, "min_price")
	if err != nil {
		return application.ListProductsInput{}, httpx.PageRequest{}, err
	}
	maxPrice, err := parseOptionalInt64Query(r, "max_price")
	if err != nil {
		return application.ListProductsInput{}, httpx.PageRequest{}, err
	}
	available, err := parseOptionalBoolQuery(r, "available")
	if err != nil {
		return application.ListProductsInput{}, httpx.PageRequest{}, err
	}
	featured, err := parseOptionalBoolQuery(r, "featured")
	if err != nil {
		return application.ListProductsInput{}, httpx.PageRequest{}, err
	}
	return application.ListProductsInput{
		Public:    public,
		Status:    r.URL.Query().Get("status"),
		Category:  r.URL.Query().Get("category"),
		Query:     r.URL.Query().Get("q"),
		MinPrice:  minPrice,
		MaxPrice:  maxPrice,
		Available: available,
		Featured:  featured,
		Sort:      r.URL.Query().Get("sort"),
		Limit:     page.Limit,
		Cursor:    page.Cursor,
	}, page, nil
}
