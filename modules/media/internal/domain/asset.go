package domain

import (
	"time"

	"github.com/google/uuid"
)

const (
	VariantOriginal = "original"

	MaxVariants       = 4
	MaxVariantEdge    = 8192
	MinVariantEdge    = 1
	MaxVariantNameLen = 32
)

type VariantSpec struct {
	Name     string
	LongEdge int
}

func DefaultVariantSpecs() []VariantSpec {
	return []VariantSpec{
		{Name: "thumb", LongEdge: 400},
		{Name: "large", LongEdge: 1600},
	}
}

type Variant struct {
	AssetID    uuid.UUID
	Name       string
	MIME       string
	SizeBytes  int64
	Width      int
	Height     int
	Checksum   []byte
	StorageKey string
	CreatedAt  time.Time
}

type Asset struct {
	ID           uuid.UUID
	OwnerID      uuid.UUID
	Visibility   Visibility
	MIME         string
	SizeBytes    int64
	Width        int
	Height       int
	Checksum     []byte
	OriginalName string
	Alt          string
	Title        string
	Version      int64
	CreatedAt    time.Time
	UpdatedAt    time.Time
	DeletedAt    *time.Time
	Variants     []Variant
}

func (a Asset) OwnedBy(userID uuid.UUID) bool {
	return a.OwnerID == userID
}

func (a Asset) Public() bool {
	return a.Visibility.Public()
}

func (a Asset) Variant(name string) (Variant, bool) {
	for _, variant := range a.Variants {
		if variant.Name == name {
			return variant, true
		}
	}
	return Variant{}, false
}
