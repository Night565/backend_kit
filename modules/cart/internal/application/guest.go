package application

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
)

const guestTokenBytes = 32

func newGuestToken() (string, error) {
	buf := make([]byte, guestTokenBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("cart: generate guest token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func validGuestToken(token string) bool {
	if token == "" {
		return false
	}
	decoded, err := base64.RawURLEncoding.DecodeString(token)
	return err == nil && len(decoded) == guestTokenBytes
}

func hashGuestToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}
