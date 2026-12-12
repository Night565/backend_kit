package domain

const (
	MaxSlugLength = 64

	MaxTitleLength               = 200
	MaxShortDescriptionLength    = 500
	MaxDescriptionLength         = 20_000
	MaxCategoryDescriptionLength = 5_000

	MaxProductCategories         = 20
	MaxProductOptions            = 10
	MaxProductOptionValues       = 50
	MaxProductImages             = 20
	MaxVariantTitleLength        = 100
	MaxSKULength                 = 64
	MaxImageAltLength            = 300
	MaxPriceAmount         int64 = 1_000_000_000_000

	MaxSEOTitleLength       = 200
	MaxSEODescriptionLength = 500
	MaxCanonicalURLLength   = 2_048

	DefaultMaxVariants        = 200
	DefaultMaxImages          = 20
	DefaultMaxAttributesBytes = 16 << 10
	DefaultMaxCategoryDepth   = 8
	DefaultCurrency           = "RUB"
)
