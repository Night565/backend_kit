package httpx

import (
	"context"
	"net"
	"net/http"
	"net/netip"
	"strings"
)

type clientIPKey struct{}

func WithClientIP(ctx context.Context, ip string) context.Context {
	return context.WithValue(ctx, clientIPKey{}, ip)
}

func ClientIP(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	ip, _ := ctx.Value(clientIPKey{}).(string)
	return ip
}

func RequestIP(r *http.Request) string {
	if ip := ClientIP(r.Context()); ip != "" {
		return ip
	}
	return peerIP(r.RemoteAddr)
}

type RealIPConfig struct {
	TrustedProxies []netip.Prefix
}

func RealIP(cfg RealIPConfig) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			peer := peerIP(r.RemoteAddr)
			client := peer

			if peer != "" && isTrustedProxy(peer, cfg.TrustedProxies) {
				if forwarded := forwardedClientIP(r, cfg.TrustedProxies); forwarded != "" {
					client = forwarded
				}
			}

			if client == "" {
				client = peer
			}
			next.ServeHTTP(w, r.WithContext(WithClientIP(r.Context(), client)))
		})
	}
}

func peerIP(remoteAddr string) string {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		return strings.Trim(remoteAddr, "[]")
	}
	return host
}

func isTrustedProxy(ip string, prefixes []netip.Prefix) bool {
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		return false
	}
	for _, prefix := range prefixes {
		if prefix.Contains(addr) {
			return true
		}
	}
	return false
}

func forwardedClientIP(r *http.Request, trusted []netip.Prefix) string {
	headers := r.Header.Values("X-Forwarded-For")
	if len(headers) == 0 {
		return ""
	}

	parts := make([]string, 0, len(headers))
	for _, header := range headers {
		parts = append(parts, strings.Split(header, ",")...)
	}

	for i := len(parts) - 1; i >= 0; i-- {
		candidate := strings.TrimSpace(parts[i])
		if candidate == "" {
			continue
		}
		addr, err := netip.ParseAddr(candidate)
		if err != nil {
			return ""
		}
		if !isTrustedProxy(addr.String(), trusted) {
			return addr.String()
		}
	}
	return ""
}
