package httpx

import (
	"crypto/subtle"
	"fmt"
	"net/http"
	"strings"

	apperrors "github.com/Night565/backend_kit/core/errors"
)

func BearerAuth(token string) (func(http.Handler) http.Handler, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return nil, fmt.Errorf("httpx: bearer token is required")
	}
	expected := []byte(token)

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			raw := strings.TrimSpace(r.Header.Get("Authorization"))
			scheme, value, ok := strings.Cut(raw, " ")
			if !ok || !strings.EqualFold(scheme, "Bearer") {
				w.Header().Set("WWW-Authenticate", `Bearer realm="metrics"`)
				WriteError(w, r, apperrors.Unauthorized("Authentication required"))
				return
			}
			if subtle.ConstantTimeCompare([]byte(strings.TrimSpace(value)), expected) != 1 {
				w.Header().Set("WWW-Authenticate", `Bearer realm="metrics"`)
				WriteError(w, r, apperrors.Unauthorized("Authentication required"))
				return
			}
			next.ServeHTTP(w, r)
		})
	}, nil
}
