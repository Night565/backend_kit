package httpx

import (
	"strings"
	"testing"
)

func TestValidateCookieName(t *testing.T) {
	tests := []struct {
		name    string
		cookie  string
		secure  bool
		domain  string
		wantErr bool
	}{
		{name: "plain", cookie: "csrf_token"},
		{name: "host prefix", cookie: "__Host-csrf_token", secure: true},
		{name: "host prefix without secure", cookie: "__Host-csrf_token", wantErr: true},
		{name: "host prefix with domain", cookie: "__Host-csrf_token", secure: true, domain: "example.com", wantErr: true},
		{name: "secure prefix", cookie: "__Secure-csrf_token", secure: true},
		{name: "secure prefix without secure", cookie: "__Secure-csrf_token", wantErr: true},
		{name: "invalid name", cookie: "bad name", wantErr: true},
		{name: "empty", cookie: "", wantErr: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := ValidateCookieName(test.cookie, test.secure, test.domain)
			if test.wantErr && err == nil {
				t.Fatal("expected an error")
			}
			if !test.wantErr && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if test.wantErr && err != nil && !strings.Contains(err.Error(), "cookie") {
				t.Fatalf("error = %q, want cookie context", err)
			}
		})
	}
}
