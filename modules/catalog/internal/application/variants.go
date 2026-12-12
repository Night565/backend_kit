package application

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/modules/catalog/internal/application/ports"
)

const MaxVariantLookup = 200

func (s *Service) Variants(ctx context.Context, ids []uuid.UUID) ([]ports.VariantSnapshot, error) {
	unique := make([]uuid.UUID, 0, len(ids))
	seen := make(map[uuid.UUID]struct{}, len(ids))
	for _, id := range ids {
		if id == uuid.Nil {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		unique = append(unique, id)
	}
	if len(unique) == 0 {
		return nil, nil
	}
	if len(unique) > MaxVariantLookup {
		return nil, fmt.Errorf("catalog: variant lookup is limited to %d ids", MaxVariantLookup)
	}

	variants, err := s.store.Products().VariantsByIDs(ctx, unique, s.clock.Now().UTC())
	if err != nil {
		return nil, mapProductStoreError(err)
	}
	return variants, nil
}
