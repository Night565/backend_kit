package password

import (
	"errors"
	"fmt"

	"golang.org/x/crypto/bcrypt"

	"github.com/Night565/backend_kit/modules/auth/internal/application/ports"
)

const maxPasswordBytes = 72

var ErrPasswordTooLong = errors.New("password exceeds bcrypt limit")

type Bcrypt struct {
	cost      int
	dummyHash string
}

func NewBcrypt(cost int) (*Bcrypt, error) {
	if cost < bcrypt.MinCost || cost > bcrypt.MaxCost {
		return nil, fmt.Errorf("password: bcrypt cost %d out of range [%d, %d]", cost, bcrypt.MinCost, bcrypt.MaxCost)
	}

	dummyHash, err := bcrypt.GenerateFromPassword([]byte("backend-kit-dummy-password"), cost)
	if err != nil {
		return nil, fmt.Errorf("password: generate dummy hash: %w", err)
	}

	return &Bcrypt{cost: cost, dummyHash: string(dummyHash)}, nil
}

func (h *Bcrypt) Hash(password string) (string, error) {
	if len(password) > maxPasswordBytes {
		return "", ErrPasswordTooLong
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), h.cost)
	if err != nil {
		return "", fmt.Errorf("password: hash: %w", err)
	}
	return string(hash), nil
}

func (h *Bcrypt) Compare(hash, password string) error {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
}

func (h *Bcrypt) NeedsRehash(hash string) bool {
	cost, err := bcrypt.Cost([]byte(hash))
	if err != nil {
		return true
	}
	return cost < h.cost
}

func (h *Bcrypt) DummyHash() string {
	return h.dummyHash
}

var _ ports.PasswordHasher = (*Bcrypt)(nil)
