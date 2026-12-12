package domain

import "github.com/google/uuid"

type SEO struct {
	Title        string     `json:"title,omitempty"`
	Description  string     `json:"description,omitempty"`
	CanonicalURL string     `json:"canonical_url,omitempty"`
	OGAssetID    *uuid.UUID `json:"og_asset_id,omitempty"`
	NoIndex      bool       `json:"noindex,omitempty"`
}

func NormalizeSEO(seo SEO) (SEO, error) {
	title, err := normalizeSingleLine(seo.Title, "seo.title", MaxSEOTitleLength)
	if err != nil {
		return SEO{}, err
	}
	description, err := normalizeSingleLine(seo.Description, "seo.description", MaxSEODescriptionLength)
	if err != nil {
		return SEO{}, err
	}
	canonical, err := normalizeCanonicalURL(seo.CanonicalURL, "seo.canonical_url")
	if err != nil {
		return SEO{}, err
	}
	if seo.OGAssetID != nil && *seo.OGAssetID == uuid.Nil {
		return SEO{}, &FieldError{Field: "seo.og_asset_id", Code: "invalid"}
	}

	return SEO{
		Title:        title,
		Description:  description,
		CanonicalURL: canonical,
		OGAssetID:    seo.OGAssetID,
		NoIndex:      seo.NoIndex,
	}, nil
}

func (s SEO) Equal(other SEO) bool {
	return s.Title == other.Title &&
		s.Description == other.Description &&
		s.CanonicalURL == other.CanonicalURL &&
		s.NoIndex == other.NoIndex &&
		uuidPointerEqual(s.OGAssetID, other.OGAssetID)
}

func uuidPointerEqual(first, second *uuid.UUID) bool {
	if first == nil || second == nil {
		return first == nil && second == nil
	}
	return *first == *second
}
