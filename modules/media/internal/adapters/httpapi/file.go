package httpapi

import (
	"encoding/hex"
	"mime"
	"net/http"
	"path"
	"strings"

	"github.com/go-chi/chi/v5"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/core/httpx"
	"github.com/Night565/backend_kit/modules/media/internal/domain"
)

func (h *Handler) file(w http.ResponseWriter, r *http.Request) {
	id, ok := assetID(r)
	if !ok {
		httpx.WriteError(w, r, apperrors.NotFound("Asset file not found"))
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
		httpx.WriteError(w, r, apperrors.NotFound("Asset file not found"))
		return
	}

	name := chi.URLParam(r, "variant")
	variant, ok := asset.Variant(name)
	if !ok {
		httpx.WriteError(w, r, apperrors.NotFound("Asset file not found"))
		return
	}

	blob, err := h.service.Open(r.Context(), variant.StorageKey)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	defer func() { _ = blob.Close() }()

	w.Header().Set("Content-Type", variant.MIME)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if len(variant.Checksum) > 0 {
		w.Header().Set(httpx.ETagHeader, `"`+hex.EncodeToString(variant.Checksum)+`"`)
	}
	if asset.Public() {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "private, max-age=300")
		w.Header().Set("Vary", "Cookie")
	}
	if disposition := mediaDisposition(asset.OriginalName, variant); disposition != "" {
		w.Header().Set("Content-Disposition", disposition)
	}

	http.ServeContent(w, r, "", variant.CreatedAt, blob)
}

func mediaDisposition(originalName string, variant domain.Variant) string {
	base := strings.TrimSuffix(originalName, path.Ext(originalName))
	if base == "" {
		base = "image"
	}
	name := base
	if variant.Name != domain.VariantOriginal {
		name += "-" + variant.Name
	}
	name += extensionForMIME(variant.MIME)
	return mime.FormatMediaType("inline", map[string]string{"filename": name})
}

func extensionForMIME(value string) string {
	switch value {
	case "image/png":
		return ".png"
	case "image/webp":
		return ".webp"
	default:
		return ".jpg"
	}
}
