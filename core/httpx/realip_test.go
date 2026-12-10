package httpx_test

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"

	"github.com/Night565/backend_kit/core/httpx"
)

func realIPHandler(t *testing.T, trusted ...string) (http.Handler, *string) {
	t.Helper()
	prefixes := make([]netip.Prefix, 0, len(trusted))
	for _, raw := range trusted {
		prefix := netip.MustParsePrefix(raw)
		prefixes = append(prefixes, prefix)
	}
	var seen string
	handler := httpx.RealIP(httpx.RealIPConfig{TrustedProxies: prefixes})(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			seen = httpx.RequestIP(r)
		}),
	)
	return handler, &seen
}

func TestRealIPIgnoresForwardedFromUntrustedPeer(t *testing.T) {
	handler, seen := realIPHandler(t, "10.0.0.0/8")

	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.RemoteAddr = "203.0.113.5:1234"
	request.Header.Set("X-Forwarded-For", "1.2.3.4")
	handler.ServeHTTP(httptest.NewRecorder(), request)

	if *seen != "203.0.113.5" {
		t.Fatalf("client ip = %q", *seen)
	}
}

func TestRealIPUsesForwardedFromTrustedPeer(t *testing.T) {
	handler, seen := realIPHandler(t, "10.0.0.0/8")

	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.RemoteAddr = "10.0.0.5:1234"
	request.Header.Set("X-Forwarded-For", "1.2.3.4, 10.0.0.6")
	handler.ServeHTTP(httptest.NewRecorder(), request)

	if *seen != "1.2.3.4" {
		t.Fatalf("client ip = %q", *seen)
	}
}

func TestRealIPFallsBackWhenAllHopsAreTrusted(t *testing.T) {
	handler, seen := realIPHandler(t, "10.0.0.0/8")

	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.RemoteAddr = "10.0.0.5:1234"
	request.Header.Set("X-Forwarded-For", "10.0.0.6, 10.0.0.7")
	handler.ServeHTTP(httptest.NewRecorder(), request)

	if *seen != "10.0.0.5" {
		t.Fatalf("client ip = %q", *seen)
	}
}

func TestRealIPIgnoresInvalidForwardedValue(t *testing.T) {
	handler, seen := realIPHandler(t, "10.0.0.0/8")

	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.RemoteAddr = "10.0.0.5:1234"
	request.Header.Set("X-Forwarded-For", "not-an-ip")
	handler.ServeHTTP(httptest.NewRecorder(), request)

	if *seen != "10.0.0.5" {
		t.Fatalf("client ip = %q", *seen)
	}
}

func TestRequestIPFallsBackToRemoteAddr(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.RemoteAddr = "192.0.2.7:4321"

	if got := httpx.RequestIP(request); got != "192.0.2.7" {
		t.Fatalf("client ip = %q", got)
	}
}

func TestAccessLogUsesResolvedClientIP(t *testing.T) {
	log, logs := testLogger(t)
	handler := httpx.Chain(
		httpx.RequestID(log),
		httpx.RealIP(httpx.RealIPConfig{TrustedProxies: []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}}),
		httpx.AccessLog(log),
	)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))

	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.RemoteAddr = "10.0.0.5:1234"
	request.Header.Set("X-Forwarded-For", "198.51.100.9")
	handler.ServeHTTP(httptest.NewRecorder(), request)

	if !strings.Contains(logs.String(), `"remote_ip":"198.51.100.9"`) {
		t.Fatalf("log does not contain resolved ip: %s", logs.String())
	}
}
