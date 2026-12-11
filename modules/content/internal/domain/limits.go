package domain

const (
	MaxSlugLength = 64

	MaxTitleLength   = 200
	MaxExcerptLength = 500

	MaxBlocks     = 200
	MaxBlockBytes = 256 << 10

	MaxHeadingLength      = 300
	MaxParagraphLength    = 20_000
	MaxQuoteLength        = 20_000
	MaxAttributionLength  = 200
	MaxListItems          = 100
	MaxListItemLength     = 1_000
	MaxGalleryImages      = 20
	MaxImageAltLength     = 300
	MaxImageCaptionLength = 500
	MaxLinkURLLength      = 2_048

	MaxCTATitleLength = 200
	MaxCTATextLength  = 2_000
	MaxCTALabelLength = 100

	MaxSEOTitleLength       = 200
	MaxSEODescriptionLength = 500
	MaxCanonicalURLLength   = 2_048

	MaxTags      = 20
	MaxTagLength = 32
)
