package httpapi

import (
	"net/http"
	"time"

	"github.com/Night565/backend_kit/modules/cart/internal/application"
)

func (h *Handler) applySession(w http.ResponseWriter, session application.Session) {
	if session.ClearGuestToken {
		h.clearGuestCookie(w)
		return
	}
	if session.GuestToken != "" {
		h.setGuestCookie(w, session.GuestToken)
	}
}

func (h *Handler) setGuestCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     h.cookie.Name,
		Value:    token,
		Path:     "/",
		Domain:   h.cookie.Domain,
		Secure:   h.cookie.Secure,
		HttpOnly: true,
		SameSite: h.cookie.SameSite,
		MaxAge:   maxAgeSeconds(h.cookie.MaxAge),
	})
}

func (h *Handler) clearGuestCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     h.cookie.Name,
		Value:    "",
		Path:     "/",
		Domain:   h.cookie.Domain,
		Secure:   h.cookie.Secure,
		HttpOnly: true,
		SameSite: h.cookie.SameSite,
		MaxAge:   -1,
		Expires:  time.Unix(1, 0).UTC(),
	})
}
