package httpapi

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/core/httpx"
	"github.com/Night565/backend_kit/modules/auth"
	"github.com/Night565/backend_kit/modules/media/internal/application"
	"github.com/Night565/backend_kit/modules/media/internal/domain"
)

type Handler struct {
	chi.Router
	service        Service
	access         Authorizer
	identity       IdentityFunc
	csrf           func(http.Handler) http.Handler
	uploadRate     func(http.Handler) http.Handler
	publicBaseURL  string
	maxBodyBytes   int64
	maxUploadBytes int64
}

func New(cfg Config) (*Handler, error) {
	if err := cfg.validate(); err != nil {
		return nil, err
	}
	if cfg.Identity == nil {
		cfg.Identity = auth.IdentityFromContext
	}

	handler := &Handler{
		service:        cfg.Service,
		access:         cfg.Access,
		identity:       cfg.Identity,
		publicBaseURL:  cfg.PublicBaseURL,
		maxBodyBytes:   cfg.MaxBodyBytes,
		maxUploadBytes: cfg.MaxUploadBytes,
	}

	if !cfg.CSRF.Disable {
		csrfName := cfg.CSRF.CookieName
		if csrfName == "" {
			if cfg.CSRF.Secure && cfg.CSRF.Domain == "" {
				csrfName = "__Host-csrf_token"
			} else {
				csrfName = "csrf_token"
			}
		}
		if err := httpx.ValidateCookieName(csrfName, cfg.CSRF.Secure, cfg.CSRF.Domain); err != nil {
			return nil, err
		}
		csrf, err := httpx.CSRF(httpx.CSRFConfig{
			CookieName: csrfName,
			HeaderName: cfg.CSRF.HeaderName,
			Path:       "/",
			Domain:     cfg.CSRF.Domain,
			Secure:     cfg.CSRF.Secure,
			SameSite:   http.SameSiteLaxMode,
			MaxAge:     cfg.CSRF.MaxAge,
		})
		if err != nil {
			return nil, err
		}
		handler.csrf = csrf
	}

	uploadRate, err := newUploadRateLimit(cfg.RateLimit, cfg.Identity)
	if err != nil {
		return nil, err
	}
	handler.uploadRate = uploadRate

	handler.Router = handler.routes()
	return handler, nil
}

func (h *Handler) routes() chi.Router {
	router := chi.NewRouter()
	router.NotFound(httpx.NotFound)
	router.MethodNotAllowed(httpx.MethodNotAllowedFor(router))

	router.Group(func(router chi.Router) {
		router.Use(h.noStore)
		router.Use(httpx.MaxBodyBytes(h.maxBodyBytes))
		if h.csrf != nil {
			router.Use(h.csrf)
		}

		router.With(h.requireIdentity).Get("/assets", h.list)
		router.With(h.uploadRate, h.access.Require(domain.PermissionAssetUpload)).Post("/assets", h.upload)
		router.Get("/assets/{assetID}", h.asset)
		router.With(h.requireIdentity).Patch("/assets/{assetID}", h.update)
		router.With(h.requireIdentity).Delete("/assets/{assetID}", h.delete)
	})

	router.Get("/files/{assetID}/{variant}", h.file)
	router.Head("/files/{assetID}/{variant}", h.file)

	return router
}

func (h *Handler) noStore(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Pragma", "no-cache")
		next.ServeHTTP(w, r)
	})
}

func (h *Handler) requireIdentity(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := h.identity(r.Context()); !ok {
			httpx.WriteError(w, r, apperrors.Unauthorized("Authentication required"))
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	identity, ok := h.identity(r.Context())
	if !ok {
		httpx.WriteError(w, r, apperrors.Unauthorized("Authentication required"))
		return
	}

	all := false
	switch strings.TrimSpace(r.URL.Query().Get("scope")) {
	case "", "mine":
	case "all":
		allowed, err := h.access.Can(r.Context(), identity, domain.PermissionAssetRead)
		if err != nil {
			httpx.WriteError(w, r, err)
			return
		}
		if !allowed {
			httpx.WriteError(w, r, apperrors.Forbidden("Access denied"))
			return
		}
		all = true
	default:
		httpx.WriteError(w, r, apperrors.Validation(apperrors.Detail{Field: "scope", Code: "oneof"}))
		return
	}

	page, err := httpx.ParsePage(r, application.DefaultListLimit, application.MaxListLimit)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	result, err := h.service.List(r.Context(), application.ListInput{
		ActorID:    identity.UserID,
		All:        all,
		Visibility: r.URL.Query().Get("visibility"),
		Limit:      page.Limit,
		Cursor:     page.Cursor,
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	assets := make([]assetResponse, 0, len(result.Assets))
	for _, asset := range result.Assets {
		assets = append(assets, h.assetToResponse(asset))
	}
	httpx.WritePage(w, r, http.StatusOK, listResponse{Assets: assets}, httpx.NewPagination(page.Limit, result.NextCursor))
}

func (h *Handler) asset(w http.ResponseWriter, r *http.Request) {
	id, ok := assetID(r)
	if !ok {
		httpx.WriteError(w, r, apperrors.NotFound("Asset not found"))
		return
	}

	asset, err := h.service.Get(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	identity, authenticated := h.identity(r.Context())
	allowed, err := h.canView(r, asset, identity, authenticated)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if !allowed {
		httpx.WriteError(w, r, apperrors.NotFound("Asset not found"))
		return
	}

	etag, err := etagForVersion(asset.Version)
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
	httpx.WriteJSON(w, http.StatusOK, h.assetToResponse(asset))
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	identity, ok := h.identity(r.Context())
	if !ok {
		httpx.WriteError(w, r, apperrors.Unauthorized("Authentication required"))
		return
	}
	id, ok := assetID(r)
	if !ok {
		httpx.WriteError(w, r, apperrors.NotFound("Asset not found"))
		return
	}

	asset, err := h.service.Get(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	canManageAll, allowed, err := h.canManage(r, asset, identity, domain.PermissionAssetUpdate)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if !allowed {
		httpx.WriteError(w, r, apperrors.NotFound("Asset not found"))
		return
	}

	if r.Header.Get(httpx.IfMatchHeader) == "" {
		httpx.WriteError(w, r, apperrors.PreconditionFailed("If-Match header is required"))
		return
	}
	currentETag, err := etagForVersion(asset.Version)
	if err != nil {
		httpx.WriteError(w, r, apperrors.Internal(err))
		return
	}
	if err := httpx.CheckIfMatch(r, currentETag); err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	var request updateAssetRequest
	if err := httpx.DecodeJSONWithLimit(w, r, &request, 16<<10); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if request.Alt == nil && request.Title == nil && request.Visibility == nil {
		httpx.WriteError(w, r, apperrors.Validation(apperrors.Detail{Field: "request", Code: "required"}))
		return
	}

	updated, err := h.service.Update(r.Context(), application.UpdateInput{
		ActorID:         identity.UserID,
		CanManageAll:    canManageAll,
		AssetID:         id,
		ExpectedVersion: asset.Version,
		Alt:             request.Alt,
		Title:           request.Title,
		Visibility:      request.Visibility,
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	newETag, err := etagForVersion(updated.Version)
	if err != nil {
		httpx.WriteError(w, r, apperrors.Internal(err))
		return
	}
	httpx.SetETag(w, newETag)
	httpx.WriteJSON(w, http.StatusOK, h.assetToResponse(updated))
}

func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	identity, ok := h.identity(r.Context())
	if !ok {
		httpx.WriteError(w, r, apperrors.Unauthorized("Authentication required"))
		return
	}
	id, ok := assetID(r)
	if !ok {
		httpx.WriteError(w, r, apperrors.NotFound("Asset not found"))
		return
	}

	asset, err := h.service.Get(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	canManageAll, allowed, err := h.canManage(r, asset, identity, domain.PermissionAssetDelete)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if !allowed {
		httpx.WriteError(w, r, apperrors.NotFound("Asset not found"))
		return
	}

	if err := h.service.Delete(r.Context(), application.DeleteInput{
		ActorID:      identity.UserID,
		CanManageAll: canManageAll,
		AssetID:      id,
	}); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.NoContent(w)
}

func (h *Handler) canView(r *http.Request, asset domain.Asset, identity auth.Identity, authenticated bool) (bool, error) {
	if asset.Public() {
		return true, nil
	}
	if !authenticated {
		return false, nil
	}
	if asset.OwnedBy(identity.UserID) {
		return true, nil
	}
	return h.access.Can(r.Context(), identity, domain.PermissionAssetRead)
}

func (h *Handler) canManage(r *http.Request, asset domain.Asset, identity auth.Identity, permission string) (bool, bool, error) {
	allowed, err := h.access.Can(r.Context(), identity, permission)
	if err != nil {
		return false, false, err
	}
	if asset.OwnedBy(identity.UserID) {
		return allowed, true, nil
	}
	return allowed, allowed, nil
}

func assetID(r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "assetID"))
	if err != nil {
		return uuid.Nil, false
	}
	return id, true
}

func etagForVersion(version int64) (string, error) {
	return httpx.ETagFromVersion(strconv.FormatInt(version, 10))
}

func (h *Handler) fileURL(id uuid.UUID, variant string) string {
	path := "/files/" + id.String() + "/" + url.PathEscape(variant)
	if h.publicBaseURL == "" {
		return path
	}
	return h.publicBaseURL + path
}
