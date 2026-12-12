package httpapi

import (
	"fmt"
	"net/http"
	pathpkg "path"
	"strconv"
	"strings"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/core/httpx"
)

const resolveCacheSeconds = 60

func (h *Handler) resolveRedirect(w http.ResponseWriter, r *http.Request) {
	resolved, found, err := h.service.ResolveRedirect(r.Context(), r.URL.Query().Get("path"))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	response := resolveResponse{}
	if found {
		response.Redirect = &resolvedRedirectResponse{
			Location:   resolved.Location,
			StatusCode: resolved.Redirect.StatusCode,
		}
	}
	w.Header().Set("Cache-Control", fmt.Sprintf("public, max-age=%d", resolveCacheSeconds))
	httpx.WriteJSON(w, http.StatusOK, response)
}

func (h *Handler) SitemapHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		part, index, ok := parseSitemapPath(r.URL.Path)
		if !ok {
			httpx.WriteError(w, r, apperrors.NotFound("Sitemap not found"))
			return
		}

		document, err := h.service.Sitemap(r.Context())
		if err != nil {
			httpx.WriteError(w, r, err)
			return
		}

		var (
			body []byte
			etag string
		)
		if index && len(document.Parts) > 1 {
			body, etag = document.Index, document.IndexETag
		} else {
			number := part
			if index {
				number = 1
			}
			selected, found := document.Part(number)
			if !found {
				httpx.WriteError(w, r, apperrors.NotFound("Sitemap not found"))
				return
			}
			body, etag = selected.XML, selected.ETag
		}
		h.writeCached(w, r, body, etag, "application/xml; charset=utf-8", h.sitemapCacheTTL)
	})
}

func (h *Handler) RobotsHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, etag := h.service.Robots()
		h.writeCached(w, r, body, etag, "text/plain; charset=utf-8", h.robotsCacheTTL)
	})
}

func (h *Handler) writeCached(w http.ResponseWriter, r *http.Request, body []byte, etag, contentType string, maxAge int) {
	if etag == "" {
		etag = httpx.ETagFromBytes(body)
	}
	if maxAge <= 0 {
		maxAge = 60
	}

	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", fmt.Sprintf("public, max-age=%d", maxAge))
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

	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}

func parseSitemapPath(value string) (int, bool, bool) {
	name := pathpkg.Base(value)
	if name == "sitemap.xml" {
		return 1, true, true
	}
	if !strings.HasPrefix(name, "sitemap-") || !strings.HasSuffix(name, ".xml") {
		return 0, false, false
	}

	raw := strings.TrimSuffix(strings.TrimPrefix(name, "sitemap-"), ".xml")
	part, err := strconv.Atoi(raw)
	if err != nil || part < 1 {
		return 0, false, false
	}
	return part, false, true
}
