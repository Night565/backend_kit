package httpx

import (
	"encoding/json"
	stderrors "errors"
	"io"
	"net/http"
	"strings"

	apperrors "github.com/Night565/backend_kit/core/errors"
)

const DefaultMaxBodyBytes int64 = 1 << 20

func DecodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	return DecodeJSONWithLimit(w, r, dst, DefaultMaxBodyBytes)
}

func DecodeJSONWithLimit(w http.ResponseWriter, r *http.Request, dst any, maxBytes int64) error {
	if r.Body == nil {
		return apperrors.InvalidRequest("Request body is required")
	}

	contentType := r.Header.Get("Content-Type")
	if contentType != "" && !strings.HasPrefix(contentType, "application/json") {
		return apperrors.InvalidRequest("Content-Type must be application/json")
	}

	body := r.Body
	if maxBytes > 0 {
		body = http.MaxBytesReader(w, r.Body, maxBytes)
	}

	decoder := json.NewDecoder(body)
	if err := decoder.Decode(dst); err != nil {
		if stderrors.Is(err, io.EOF) {
			return apperrors.InvalidRequest("Request body is required")
		}
		var maxBytesErr *http.MaxBytesError
		if stderrors.As(err, &maxBytesErr) {
			return apperrors.InvalidRequest("Request body is too large")
		}
		return apperrors.InvalidRequest("Malformed JSON body").WithCause(err)
	}

	if err := decoder.Decode(&struct{}{}); !stderrors.Is(err, io.EOF) {
		return apperrors.InvalidRequest("Request body must contain a single JSON value")
	}
	return nil
}
