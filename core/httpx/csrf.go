package httpx

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"net/http"
	"time"

	apperrors "github.com/Night565/backend_kit/core/errors"
)

const (
	defaultCSRFCookie = "csrf_token"
	defaultCSRFHeader = "X-CSRF-Token"
	csrfTokenBytes    = 32
)

type CSRFConfig struct {
	CookieName string
	HeaderName string
	Path       string
	Domain     string
	Secure     bool
	SameSite   http.SameSite
	MaxAge     time.Duration
	Skip       func(*http.Request) bool
}

func CSRF(cfg CSRFConfig) (func(http.Handler) http.Handler, error) {
	if cfg.CookieName == "" {
		cfg.CookieName = defaultCSRFCookie
	}
	if cfg.HeaderName == "" {
		cfg.HeaderName = defaultCSRFHeader
	}
	if cfg.Path == "" {
		cfg.Path = "/"
	}
	if cfg.SameSite == 0 {
		cfg.SameSite = http.SameSiteLaxMode
	}
	if cfg.MaxAge < 0 {
		return nil, fmt.Errorf("httpx: csrf max age must not be negative")
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if cfg.Skip != nil && cfg.Skip(r) {
				next.ServeHTTP(w, r)
				return
			}

			token := ""
			if cookie, err := r.Cookie(cfg.CookieName); err == nil && validCSRFToken(cookie.Value) {
				token = cookie.Value
			}

			if token == "" {
				generated, err := newCSRFToken()
				if err != nil {
					WriteError(w, r, apperrors.Internal(err))
					return
				}
				token = generated
				cookie := &http.Cookie{
					Name:     cfg.CookieName,
					Value:    token,
					Path:     cfg.Path,
					Domain:   cfg.Domain,
					Secure:   cfg.Secure,
					HttpOnly: false,
					SameSite: cfg.SameSite,
				}
				if cfg.MaxAge > 0 {
					cookie.MaxAge = int(cfg.MaxAge.Seconds())
				}
				http.SetCookie(w, cookie)
			}

			if isSafeMethod(r.Method) {
				next.ServeHTTP(w, r)
				return
			}

			header := r.Header.Get(cfg.HeaderName)
			if header == "" {
				WriteError(w, r, apperrors.Forbidden("CSRF token is missing"))
				return
			}
			if subtle.ConstantTimeCompare([]byte(header), []byte(token)) != 1 {
				WriteError(w, r, apperrors.Forbidden("CSRF token is invalid"))
				return
			}

			next.ServeHTTP(w, r)
		})
	}, nil
}

func newCSRFToken() (string, error) {
	buf := make([]byte, csrfTokenBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("httpx: generate csrf token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func validCSRFToken(token string) bool {
	decoded, err := base64.RawURLEncoding.DecodeString(token)
	return err == nil && len(decoded) == csrfTokenBytes
}

func isSafeMethod(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodTrace:
		return true
	default:
		return false
	}
}
