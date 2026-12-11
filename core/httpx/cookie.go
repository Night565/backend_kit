package httpx

import (
	"fmt"
	"net/http"
	"strings"
)

func ValidateCookieName(name string, secure bool, domain string) error {
	if strings.HasPrefix(name, "__Host-") && (!secure || domain != "") {
		return fmt.Errorf("httpx: %s cookie requires secure and no domain", name)
	}
	if strings.HasPrefix(name, "__Secure-") && !secure {
		return fmt.Errorf("httpx: %s cookie requires secure", name)
	}

	sample := http.Cookie{Name: name, Value: "token"}
	if err := sample.Valid(); err != nil {
		return fmt.Errorf("httpx: invalid cookie name %q: %w", name, err)
	}
	return nil
}
