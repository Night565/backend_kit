package httpx

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/core/logger"
)

const (
	DefaultPageLimit = 20
	DefaultPageMax   = 100
	maxCursorLength  = 512
)

type PageRequest struct {
	Limit  int
	Cursor string
}

type Pagination struct {
	Limit      int     `json:"limit"`
	NextCursor *string `json:"next_cursor"`
}

type pageEnvelope struct {
	Data       any        `json:"data"`
	Pagination Pagination `json:"pagination"`
}

func ParsePage(r *http.Request, defaultLimit, maxLimit int) (PageRequest, error) {
	if defaultLimit <= 0 {
		defaultLimit = DefaultPageLimit
	}
	if maxLimit <= 0 {
		maxLimit = DefaultPageMax
	}
	if defaultLimit > maxLimit {
		defaultLimit = maxLimit
	}

	request := PageRequest{Limit: defaultLimit}
	query := r.URL.Query()

	if raw := strings.TrimSpace(query.Get("limit")); raw != "" {
		limit, err := strconv.Atoi(raw)
		if err != nil {
			return PageRequest{}, apperrors.Validation(apperrors.Detail{Field: "limit", Code: "integer"})
		}
		if limit < 1 {
			return PageRequest{}, apperrors.Validation(apperrors.Detail{Field: "limit", Code: "min"})
		}
		if limit > maxLimit {
			return PageRequest{}, apperrors.Validation(apperrors.Detail{Field: "limit", Code: "max"})
		}
		request.Limit = limit
	}

	if cursor := strings.TrimSpace(query.Get("cursor")); cursor != "" {
		if len(cursor) > maxCursorLength {
			return PageRequest{}, apperrors.Validation(apperrors.Detail{Field: "cursor", Code: "max"})
		}
		request.Cursor = cursor
	}

	return request, nil
}

func NewPagination(limit int, nextCursor string) Pagination {
	pagination := Pagination{Limit: limit}
	if nextCursor != "" {
		cursor := nextCursor
		pagination.NextCursor = &cursor
	}
	return pagination
}

func WritePage(w http.ResponseWriter, r *http.Request, status int, data any, pagination Pagination) {
	payload, err := json.Marshal(pageEnvelope{Data: data, Pagination: pagination})
	if err != nil {
		logger.FromContext(r.Context()).Error("httpx: encode page response", "error", err)
		writeEncodingFailure(w)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(payload)
	_, _ = w.Write([]byte("\n"))
}
