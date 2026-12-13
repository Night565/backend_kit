package postgres

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Night565/backend_kit/modules/catalog/internal/application/ports"
	"github.com/Night565/backend_kit/modules/catalog/internal/domain"
)

func TestBuildListQueryBindsOnlyUsedArguments(t *testing.T) {
	repository := &productRepository{}
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)

	cases := []struct {
		name       string
		filter     ports.ProductListFilter
		wantArgs   int
		wantMarker string
	}{
		{
			name:       "public",
			filter:     ports.ProductListFilter{Public: true, Now: now},
			wantArgs:   2,
			wantMarker: "p.published_at <= $1",
		},
		{
			name:       "admin all",
			filter:     ports.ProductListFilter{Now: now},
			wantArgs:   1,
			wantMarker: "LIMIT $1",
		},
		{
			name:       "admin draft",
			filter:     ports.ProductListFilter{Status: domain.EffectiveStatusDraft, Now: now},
			wantArgs:   1,
			wantMarker: "LIMIT $1",
		},
		{
			name:       "admin archived",
			filter:     ports.ProductListFilter{Status: domain.EffectiveStatusArchived, Now: now},
			wantArgs:   1,
			wantMarker: "LIMIT $1",
		},
		{
			name:       "admin scheduled",
			filter:     ports.ProductListFilter{Status: domain.EffectiveStatusScheduled, Now: now},
			wantArgs:   2,
			wantMarker: "p.published_at > $1",
		},
		{
			name:       "admin published",
			filter:     ports.ProductListFilter{Status: domain.EffectiveStatusPublished, Now: now},
			wantArgs:   2,
			wantMarker: "p.published_at <= $1",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			query, args, err := repository.buildListQuery(context.Background(), tc.filter)
			if err != nil {
				t.Fatalf("buildListQuery: %v", err)
			}
			if len(args) != tc.wantArgs {
				t.Fatalf("args = %d, want %d (query: %s)", len(args), tc.wantArgs, query)
			}
			if !strings.Contains(query, tc.wantMarker) {
				t.Fatalf("query does not contain %q: %s", tc.wantMarker, query)
			}
			if tc.wantArgs == 1 && strings.Contains(query, "$2") {
				t.Fatalf("query references unused $2: %s", query)
			}
		})
	}
}
