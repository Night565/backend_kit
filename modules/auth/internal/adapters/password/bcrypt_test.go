package password

import (
	"errors"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

func TestNewBcryptRejectsCostOutOfRange(t *testing.T) {
	if _, err := NewBcrypt(bcrypt.MinCost - 1); err == nil {
		t.Fatal("expected error for cost below minimum")
	}
	if _, err := NewBcrypt(bcrypt.MaxCost + 1); err == nil {
		t.Fatal("expected error for cost above maximum")
	}
}

func TestBcryptHashAndCompare(t *testing.T) {
	hasher, err := NewBcrypt(bcrypt.MinCost)
	if err != nil {
		t.Fatalf("NewBcrypt() error = %v", err)
	}

	hash, err := hasher.Hash("correct horse battery staple")
	if err != nil {
		t.Fatalf("Hash() error = %v", err)
	}
	if hash == "" || hash == "correct horse battery staple" {
		t.Fatal("hash must be non-empty and not equal to the password")
	}
	if err := hasher.Compare(hash, "correct horse battery staple"); err != nil {
		t.Fatalf("Compare() error = %v", err)
	}
	if err := hasher.Compare(hash, "wrong password"); err == nil {
		t.Fatal("expected mismatch error")
	}
}

func TestBcryptRejectsLongPassword(t *testing.T) {
	hasher, err := NewBcrypt(bcrypt.MinCost)
	if err != nil {
		t.Fatalf("NewBcrypt() error = %v", err)
	}

	_, err = hasher.Hash(strings.Repeat("a", maxPasswordBytes+1))
	if !errors.Is(err, ErrPasswordTooLong) {
		t.Fatalf("error = %v, want %v", err, ErrPasswordTooLong)
	}
}

func TestBcryptNeedsRehash(t *testing.T) {
	low, err := NewBcrypt(bcrypt.MinCost)
	if err != nil {
		t.Fatalf("NewBcrypt() error = %v", err)
	}
	high, err := NewBcrypt(bcrypt.MinCost + 1)
	if err != nil {
		t.Fatalf("NewBcrypt() error = %v", err)
	}

	hash, err := low.Hash("password123")
	if err != nil {
		t.Fatalf("Hash() error = %v", err)
	}

	if low.NeedsRehash(hash) {
		t.Fatal("hash with the same cost must not need a rehash")
	}
	if !high.NeedsRehash(hash) {
		t.Fatal("hash with a lower cost must need a rehash")
	}
	if !high.NeedsRehash("not-a-bcrypt-hash") {
		t.Fatal("unknown hash format must need a rehash")
	}
}

func TestBcryptDummyHash(t *testing.T) {
	hasher, err := NewBcrypt(bcrypt.MinCost)
	if err != nil {
		t.Fatalf("NewBcrypt() error = %v", err)
	}

	dummy := hasher.DummyHash()
	if dummy == "" {
		t.Fatal("dummy hash must not be empty")
	}
	cost, err := bcrypt.Cost([]byte(dummy))
	if err != nil {
		t.Fatalf("dummy hash is invalid: %v", err)
	}
	if cost != bcrypt.MinCost {
		t.Fatalf("dummy hash cost = %d, want %d", cost, bcrypt.MinCost)
	}
	if err := hasher.Compare(dummy, "not-the-dummy-password"); err == nil {
		t.Fatal("dummy hash must not match arbitrary passwords")
	}
}
