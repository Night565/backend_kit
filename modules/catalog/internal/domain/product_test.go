package domain

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

var (
	testCategoryID = uuid.MustParse("11111111-1111-7111-8111-111111111111")
	testAssetID    = uuid.MustParse("22222222-2222-7222-8222-222222222222")
	testVariantID  = uuid.MustParse("33333333-3333-7333-8333-333333333333")
)

func TestNormalizeProductDraft(t *testing.T) {
	draft := validProductDraft()
	draft.Slug = " T-Shirt "
	draft.Title = " Футболка "
	draft.Attributes = map[string]any{
		" Material ": " хлопок ",
		"weight":     180,
		"season":     " summer ",
	}
	draft.Options = []ProductOption{
		{Key: " Color ", Values: []string{" Black ", "white"}},
		{Key: "size", Values: []string{"s", "m"}},
	}
	draft.Images = []Image{{AssetID: testAssetID, Alt: " Фото ", Position: 0}}
	draft.Variants = []VariantDraft{
		{
			SKU:             " TSHIRT-BLK-S ",
			Title:           " Чёрный / S ",
			OptionValues:    map[string]string{"Color": "Black", "size": "s"},
			PriceAmount:     199900,
			CompareAtAmount: int64Pointer(249900),
			Available:       true,
			Position:        0,
		},
	}

	got, err := NormalizeProductDraft(draft, testSchema(t), ProductLimits{})
	if err != nil {
		t.Fatalf("NormalizeProductDraft() error = %v", err)
	}

	if got.Slug != "t-shirt" || got.Title != "Футболка" {
		t.Fatalf("product identity = %+v", got)
	}
	if got.Attributes["material"] != "хлопок" {
		t.Fatalf("material = %#v", got.Attributes["material"])
	}
	if got.Attributes["weight"] != float64(180) {
		t.Fatalf("weight = %#v", got.Attributes["weight"])
	}
	if got.Attributes["season"] != "summer" {
		t.Fatalf("season = %#v", got.Attributes["season"])
	}
	if len(got.Options) != 2 || got.Options[0].Key != "color" || got.Options[0].Values[0] != "black" {
		t.Fatalf("options = %+v", got.Options)
	}
	if got.Images[0].Alt != "Фото" {
		t.Fatalf("image alt = %q", got.Images[0].Alt)
	}
	if got.Variants[0].SKU != "TSHIRT-BLK-S" || got.Variants[0].OptionValues["color"] != "black" {
		t.Fatalf("variant = %+v", got.Variants[0])
	}
	if got.Variants[0].ID != nil {
		t.Fatalf("variant id = %v, want nil", got.Variants[0].ID)
	}
}

func TestNormalizeProductDraftRejectsInvalid(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*ProductDraft, *ProductLimits)
	}{
		{
			name: "invalid slug",
			mutate: func(draft *ProductDraft, _ *ProductLimits) {
				draft.Slug = "T Shirt"
			},
		},
		{
			name: "empty title",
			mutate: func(draft *ProductDraft, _ *ProductLimits) {
				draft.Title = " "
			},
		},
		{
			name: "unknown attribute",
			mutate: func(draft *ProductDraft, _ *ProductLimits) {
				draft.Attributes["unknown"] = "value"
			},
		},
		{
			name: "wrong attribute type",
			mutate: func(draft *ProductDraft, _ *ProductLimits) {
				draft.Attributes["weight"] = "heavy"
			},
		},
		{
			name: "attribute below min",
			mutate: func(draft *ProductDraft, _ *ProductLimits) {
				draft.Attributes["weight"] = -1
			},
		},
		{
			name: "attribute above max",
			mutate: func(draft *ProductDraft, _ *ProductLimits) {
				draft.Attributes["weight"] = 10001
			},
		},
		{
			name: "invalid enum",
			mutate: func(draft *ProductDraft, _ *ProductLimits) {
				draft.Attributes["season"] = "autumn"
			},
		},
		{
			name: "attributes too large",
			mutate: func(draft *ProductDraft, limits *ProductLimits) {
				limits.MaxAttributesBytes = 10
			},
		},
		{
			name: "nil category id",
			mutate: func(draft *ProductDraft, _ *ProductLimits) {
				draft.CategoryIDs = []uuid.UUID{uuid.Nil}
			},
		},
		{
			name: "duplicate category ids",
			mutate: func(draft *ProductDraft, _ *ProductLimits) {
				draft.CategoryIDs = []uuid.UUID{testCategoryID, testCategoryID}
			},
		},
		{
			name: "too many category ids",
			mutate: func(draft *ProductDraft, _ *ProductLimits) {
				draft.CategoryIDs = make([]uuid.UUID, MaxProductCategories+1)
				for index := range draft.CategoryIDs {
					draft.CategoryIDs[index] = uuid.New()
				}
			},
		},
		{
			name: "nil image asset",
			mutate: func(draft *ProductDraft, _ *ProductLimits) {
				draft.Images = []Image{{AssetID: uuid.Nil}}
			},
		},
		{
			name: "duplicate image asset",
			mutate: func(draft *ProductDraft, _ *ProductLimits) {
				draft.Images = []Image{{AssetID: testAssetID}, {AssetID: testAssetID}}
			},
		},
		{
			name: "negative image position",
			mutate: func(draft *ProductDraft, _ *ProductLimits) {
				draft.Images = []Image{{AssetID: testAssetID, Position: -1}}
			},
		},
		{
			name: "too many images",
			mutate: func(draft *ProductDraft, limits *ProductLimits) {
				limits.MaxImages = 1
				draft.Images = []Image{{AssetID: testAssetID}, {AssetID: uuid.New()}}
			},
		},
		{
			name: "unknown option key",
			mutate: func(draft *ProductDraft, _ *ProductLimits) {
				draft.Options = append(draft.Options, ProductOption{Key: "material", Values: []string{"cotton"}})
			},
		},
		{
			name: "empty option values",
			mutate: func(draft *ProductDraft, _ *ProductLimits) {
				draft.Options[0].Values = nil
			},
		},
		{
			name: "duplicate option values",
			mutate: func(draft *ProductDraft, _ *ProductLimits) {
				draft.Options[0].Values = []string{"black", " Black "}
			},
		},
		{
			name: "option value not in schema",
			mutate: func(draft *ProductDraft, _ *ProductLimits) {
				draft.Options[0].Values = []string{"green"}
			},
		},
		{
			name: "duplicate option keys",
			mutate: func(draft *ProductDraft, _ *ProductLimits) {
				draft.Options = []ProductOption{
					{Key: "color", Values: []string{"black"}},
					{Key: "Color", Values: []string{"white"}},
				}
			},
		},
		{
			name: "variant missing option",
			mutate: func(draft *ProductDraft, _ *ProductLimits) {
				draft.Variants[0].OptionValues = map[string]string{"color": "black"}
			},
		},
		{
			name: "variant extra option",
			mutate: func(draft *ProductDraft, _ *ProductLimits) {
				draft.Variants[0].OptionValues = map[string]string{"color": "black", "size": "s", "material": "cotton"}
			},
		},
		{
			name: "variant value not selected",
			mutate: func(draft *ProductDraft, _ *ProductLimits) {
				draft.Variants[0].OptionValues = map[string]string{"color": "green", "size": "s"}
			},
		},
		{
			name: "duplicate variant combination",
			mutate: func(draft *ProductDraft, _ *ProductLimits) {
				draft.Variants = append(draft.Variants, draft.Variants[0])
			},
		},
		{
			name: "duplicate sku",
			mutate: func(draft *ProductDraft, _ *ProductLimits) {
				second := draft.Variants[0]
				second.OptionValues = map[string]string{"color": "white", "size": "s"}
				second.SKU = "tshirt-blk-s"
				draft.Variants = append(draft.Variants, second)
			},
		},
		{
			name: "duplicate variant id",
			mutate: func(draft *ProductDraft, _ *ProductLimits) {
				second := draft.Variants[0]
				second.OptionValues = map[string]string{"color": "white", "size": "s"}
				second.SKU = "TSHIRT-WHT-S"
				second.ID = uuidPointer(testVariantID)
				draft.Variants[0].ID = uuidPointer(testVariantID)
				draft.Variants = append(draft.Variants, second)
			},
		},
		{
			name: "negative price",
			mutate: func(draft *ProductDraft, _ *ProductLimits) {
				draft.Variants[0].PriceAmount = -1
			},
		},
		{
			name: "compare at below price",
			mutate: func(draft *ProductDraft, _ *ProductLimits) {
				draft.Variants[0].CompareAtAmount = int64Pointer(draft.Variants[0].PriceAmount)
			},
		},
		{
			name: "negative position",
			mutate: func(draft *ProductDraft, _ *ProductLimits) {
				draft.Variants[0].Position = -1
			},
		},
		{
			name: "too many variants",
			mutate: func(draft *ProductDraft, limits *ProductLimits) {
				limits.MaxVariants = 1
				second := draft.Variants[0]
				second.OptionValues = map[string]string{"color": "white", "size": "s"}
				second.SKU = "TSHIRT-WHT-S"
				draft.Variants = append(draft.Variants, second)
			},
		},
		{
			name: "options without variants",
			mutate: func(draft *ProductDraft, _ *ProductLimits) {
				draft.Options = []ProductOption{{Key: "color", Values: []string{"black"}}}
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			draft := validProductDraft()
			var limits ProductLimits
			test.mutate(&draft, &limits)
			if _, err := NormalizeProductDraft(draft, testSchema(t), limits); err == nil {
				t.Fatal("expected a validation error")
			}
		})
	}
}

func TestNormalizeProductDraftWithoutOptions(t *testing.T) {
	draft := validProductDraft()
	draft.Options = nil
	draft.Variants = []VariantDraft{
		{
			SKU:          "CONSULT-1",
			OptionValues: map[string]string{},
			PriceAmount:  500000,
			Available:    true,
		},
	}
	got, err := NormalizeProductDraft(draft, testSchema(t), ProductLimits{})
	if err != nil {
		t.Fatalf("NormalizeProductDraft() error = %v", err)
	}
	if len(got.Options) != 0 || len(got.Variants) != 1 {
		t.Fatalf("product = %+v", got)
	}
	if len(got.Variants[0].OptionValues) != 0 {
		t.Fatalf("option values = %+v", got.Variants[0].OptionValues)
	}
}

func TestNormalizeProductDraftRejectsOptionsWithoutOptionKeys(t *testing.T) {
	draft := validProductDraft()
	draft.Options = nil
	if _, err := NormalizeProductDraft(draft, testSchema(t), ProductLimits{}); err == nil {
		t.Fatal("expected a validation error")
	}
}

func TestProductPriceRangeAndAvailability(t *testing.T) {
	archivedAt := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	product := Product{Variants: []Variant{
		{PriceAmount: 300, Available: false},
		{PriceAmount: 100, Available: true},
		{PriceAmount: 50, Available: true, ArchivedAt: &archivedAt},
	}}

	from, to := product.PriceRange()
	if from == nil || *from != 100 || to == nil || *to != 300 {
		t.Fatalf("price range = %v..%v", from, to)
	}
	if !product.Available() {
		t.Fatal("product must be available")
	}
	if len(product.ActiveVariants()) != 2 {
		t.Fatalf("active variants = %d, want 2", len(product.ActiveVariants()))
	}

	product.Variants[1].Available = false
	if product.Available() {
		t.Fatal("product must not be available")
	}
}

func TestProductValidatePublish(t *testing.T) {
	schema := testSchema(t)
	product := validProduct()
	if err := product.ValidatePublish(schema); err != nil {
		t.Fatalf("ValidatePublish() error = %v", err)
	}

	tests := []struct {
		name   string
		mutate func(*Product)
	}{
		{
			name: "archived",
			mutate: func(product *Product) {
				product.Status = StatusArchived
			},
		},
		{
			name: "no variants",
			mutate: func(product *Product) {
				product.Variants = nil
			},
		},
		{
			name: "invalid currency",
			mutate: func(product *Product) {
				product.Currency = "rub"
			},
		},
		{
			name: "missing required attribute",
			mutate: func(product *Product) {
				delete(product.Attributes, "material")
			},
		},
		{
			name: "empty required attribute",
			mutate: func(product *Product) {
				product.Attributes["material"] = " "
			},
		},
		{
			name: "variant missing option value",
			mutate: func(product *Product) {
				product.Variants[0].OptionValues = map[string]string{"color": "black"}
			},
		},
		{
			name: "duplicate variant combination",
			mutate: func(product *Product) {
				second := product.Variants[0]
				second.ID = uuid.New()
				second.SKU = "TSHIRT-BLK-S-2"
				product.Variants = append(product.Variants, second)
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			current := validProduct()
			test.mutate(&current)
			if err := current.ValidatePublish(schema); err == nil {
				t.Fatal("expected a validation error")
			}
		})
	}
}

func TestProductDraftRoundTrip(t *testing.T) {
	product := validProduct()
	product.ArchivedAt = timePointer(time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC))
	draft := product.Draft()
	if draft.Slug != product.Slug || draft.Title != product.Title {
		t.Fatalf("draft = %+v", draft)
	}
	if len(draft.Variants) != 1 || draft.Variants[0].ID == nil || *draft.Variants[0].ID != testVariantID {
		t.Fatalf("draft variants = %+v", draft.Variants)
	}
	product.ApplyDraft(draft)
	if product.Slug != draft.Slug {
		t.Fatalf("apply draft did not update product")
	}
}

func TestProductEffectiveStatus(t *testing.T) {
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	future := now.Add(time.Hour)
	past := now.Add(-time.Hour)

	tests := []struct {
		name    string
		product Product
		want    EffectiveStatus
		visible bool
	}{
		{
			name:    "draft",
			product: Product{Status: StatusDraft},
			want:    EffectiveStatusDraft,
		},
		{
			name:    "scheduled",
			product: Product{Status: StatusPublished, PublishedAt: &future},
			want:    EffectiveStatusScheduled,
		},
		{
			name:    "published",
			product: Product{Status: StatusPublished, PublishedAt: &past},
			want:    EffectiveStatusPublished,
			visible: true,
		},
		{
			name:    "archived",
			product: Product{Status: StatusArchived, PublishedAt: &past},
			want:    EffectiveStatusArchived,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := test.product.EffectiveStatus(now); got != test.want {
				t.Fatalf("EffectiveStatus() = %q, want %q", got, test.want)
			}
			if got := test.product.Visible(now); got != test.visible {
				t.Fatalf("Visible() = %v, want %v", got, test.visible)
			}
		})
	}
}

func validProductDraft() ProductDraft {
	return ProductDraft{
		Slug:             "tshirt",
		Title:            "Футболка",
		ShortDescription: "Базовая футболка",
		Description:      "Плотный хлопок",
		Featured:         false,
		Attributes: map[string]any{
			"material": "хлопок",
			"weight":   180,
			"season":   "summer",
		},
		SEO:         SEO{Title: "Футболка", CanonicalURL: "https://example.com/catalog/tshirt"},
		CategoryIDs: []uuid.UUID{testCategoryID},
		Images:      []Image{{AssetID: testAssetID, Alt: "Футболка", Position: 0}},
		Options: []ProductOption{
			{Key: "color", Values: []string{"black", "white"}},
			{Key: "size", Values: []string{"s", "m"}},
		},
		Variants: []VariantDraft{
			{
				SKU:             "TSHIRT-BLK-S",
				Title:           "Чёрный / S",
				OptionValues:    map[string]string{"color": "black", "size": "s"},
				PriceAmount:     199900,
				CompareAtAmount: int64Pointer(249900),
				Available:       true,
			},
		},
	}
}

func validProduct() Product {
	return Product{
		ID:               uuid.New(),
		Slug:             "tshirt",
		Title:            "Футболка",
		ShortDescription: "Базовая футболка",
		Description:      "Плотный хлопок",
		Status:           StatusDraft,
		Currency:         "RUB",
		Attributes: map[string]any{
			"material": "хлопок",
			"weight":   float64(180),
			"season":   "summer",
		},
		SEO:         SEO{Title: "Футболка"},
		Options:     []ProductOption{{Key: "color", Values: []string{"black", "white"}}, {Key: "size", Values: []string{"s", "m"}}},
		CategoryIDs: []uuid.UUID{testCategoryID},
		Images:      []Image{{AssetID: testAssetID, Alt: "Футболка"}},
		Variants: []Variant{
			{
				ID:           testVariantID,
				ProductID:    uuid.New(),
				SKU:          "TSHIRT-BLK-S",
				Title:        "Чёрный / S",
				OptionValues: map[string]string{"color": "black", "size": "s"},
				PriceAmount:  199900,
				Available:    true,
			},
		},
	}
}

func testSchema(t *testing.T) Schema {
	t.Helper()
	minWeight := 0.0
	maxWeight := 10000.0
	schema, err := NormalizeSchema(Schema{
		Options: []OptionDefinition{
			{
				Key:   "color",
				Title: "Цвет",
				Values: []OptionValue{
					{Value: "black", Title: "Чёрный"},
					{Value: "white", Title: "Белый"},
				},
			},
			{
				Key:   "size",
				Title: "Размер",
				Values: []OptionValue{
					{Value: "s", Title: "S"},
					{Value: "m", Title: "M"},
				},
			},
		},
		Attributes: []AttributeDefinition{
			{Key: "material", Title: "Материал", Type: AttributeString, Required: true},
			{Key: "weight", Title: "Вес", Type: AttributeNumber, Min: &minWeight, Max: &maxWeight, Unit: "г"},
			{Key: "season", Title: "Сезон", Type: AttributeEnum, Values: []string{"summer", "winter"}},
		},
	})
	if err != nil {
		t.Fatalf("NormalizeSchema() error = %v", err)
	}
	return schema
}

func int64Pointer(value int64) *int64 {
	return &value
}

func uuidPointer(value uuid.UUID) *uuid.UUID {
	return &value
}

func timePointer(value time.Time) *time.Time {
	return &value
}

func TestNormalizeProductDraftLongDescription(t *testing.T) {
	draft := validProductDraft()
	draft.Description = strings.Repeat("x", MaxDescriptionLength+1)
	if _, err := NormalizeProductDraft(draft, testSchema(t), ProductLimits{}); err == nil {
		t.Fatal("expected a validation error")
	}
}
