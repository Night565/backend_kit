package httpapi

import (
	"fmt"
	"net/http"
	"time"

	"github.com/Night565/backend_kit/core/clock"
	"github.com/Night565/backend_kit/core/httpx"
)

type cookies struct {
	name     string
	domain   string
	secure   bool
	sameSite http.SameSite
	ttl      time.Duration
	clock    clock.Clock
}

func newCookies(cfg CookieConfig, ttl time.Duration, clk clock.Clock) (*cookies, error) {
	name := cfg.Name
	if name == "" {
		if cfg.Secure && cfg.Domain == "" {
			name = "__Host-auth_session"
		} else {
			name = "auth_session"
		}
	}

	sameSite := cfg.SameSite
	if sameSite == 0 {
		sameSite = http.SameSiteLaxMode
	}
	switch sameSite {
	case http.SameSiteLaxMode, http.SameSiteStrictMode, http.SameSiteNoneMode:
	default:
		return nil, fmt.Errorf("httpapi: unsupported same-site mode %d", sameSite)
	}
	if sameSite == http.SameSiteNoneMode && !cfg.Secure {
		return nil, fmt.Errorf("httpapi: same-site none requires secure cookie")
	}
	if err := httpx.ValidateCookieName(name, cfg.Secure, cfg.Domain); err != nil {
		return nil, err
	}

	return &cookies{
		name:     name,
		domain:   cfg.Domain,
		secure:   cfg.Secure,
		sameSite: sameSite,
		ttl:      ttl,
		clock:    clk,
	}, nil
}

func (c *cookies) set(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     c.name,
		Value:    token,
		Path:     "/",
		Domain:   c.domain,
		Secure:   c.secure,
		HttpOnly: true,
		SameSite: c.sameSite,
		MaxAge:   int(c.ttl.Seconds()),
		Expires:  c.clock.Now().Add(c.ttl),
	})
}

func (c *cookies) clear(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     c.name,
		Value:    "",
		Path:     "/",
		Domain:   c.domain,
		Secure:   c.secure,
		HttpOnly: true,
		SameSite: c.sameSite,
		MaxAge:   -1,
		Expires:  time.Unix(1, 0).UTC(),
	})
}

func (c *cookies) read(r *http.Request) string {
	cookie, err := r.Cookie(c.name)
	if err != nil {
		return ""
	}
	return cookie.Value
}
