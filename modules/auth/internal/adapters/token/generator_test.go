package token

import (
	"bytes"
	"encoding/base64"
	stderrors "errors"
	"testing"
)

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) {
	return 0, stderrors.New("entropy source failed")
}

func TestGenerate(t *testing.T) {
	generator := New()

	raw, hash, err := generator.Generate()
	if err != nil {
		t.Fatalf("Generate() error = %v", err)
	}
	if raw == "" {
		t.Fatal("raw token must not be empty")
	}

	decoded, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		t.Fatalf("token is not base64url: %v", err)
	}
	if len(decoded) != rawTokenBytes {
		t.Fatalf("token bytes = %d, want %d", len(decoded), rawTokenBytes)
	}
	if !bytes.Equal(hash, generator.Hash(raw)) {
		t.Fatal("Generate() hash must match Hash()")
	}
	if len(hash) != 32 {
		t.Fatalf("hash length = %d, want 32", len(hash))
	}
}

func TestGenerateProducesUniqueTokens(t *testing.T) {
	generator := New()

	first, _, err := generator.Generate()
	if err != nil {
		t.Fatalf("Generate() error = %v", err)
	}
	second, _, err := generator.Generate()
	if err != nil {
		t.Fatalf("Generate() error = %v", err)
	}
	if first == second {
		t.Fatal("tokens must be unique")
	}
}

func TestGenerateEntropyError(t *testing.T) {
	generator := newWithReader(failingReader{})

	if _, _, err := generator.Generate(); err == nil {
		t.Fatal("expected entropy error")
	}
}

func TestHashIsStable(t *testing.T) {
	generator := New()
	first := generator.Hash("token")
	second := generator.Hash("token")

	if !bytes.Equal(first, second) {
		t.Fatal("hash must be deterministic")
	}
	if bytes.Equal(first, generator.Hash("other")) {
		t.Fatal("different tokens must produce different hashes")
	}
}
