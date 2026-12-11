package token

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"io"

	"github.com/Night565/backend_kit/modules/auth/internal/application/ports"
)

const rawTokenBytes = 32

type Generator struct {
	reader io.Reader
}

func New() *Generator {
	return &Generator{reader: rand.Reader}
}

func newWithReader(reader io.Reader) *Generator {
	return &Generator{reader: reader}
}

func (g *Generator) Generate() (string, []byte, error) {
	buf := make([]byte, rawTokenBytes)
	if _, err := io.ReadFull(g.reader, buf); err != nil {
		return "", nil, fmt.Errorf("token: read entropy: %w", err)
	}

	raw := base64.RawURLEncoding.EncodeToString(buf)
	return raw, hash(raw), nil
}

func (g *Generator) Hash(raw string) []byte {
	return hash(raw)
}

func hash(raw string) []byte {
	sum := sha256.Sum256([]byte(raw))
	return sum[:]
}

var _ ports.SessionTokens = (*Generator)(nil)
