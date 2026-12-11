package httpapi

import (
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/modules/content/internal/domain"
)

type entryRequest struct {
	Slug         string         `json:"slug" validate:"required"`
	Title        string         `json:"title" validate:"required"`
	Excerpt      string         `json:"excerpt"`
	Blocks       []blockRequest `json:"blocks"`
	SEO          seoRequest     `json:"seo"`
	CoverAssetID *string        `json:"cover_asset_id"`
	Tags         []string       `json:"tags"`
	Featured     bool           `json:"featured"`
}

type blockRequest struct {
	Type        string         `json:"type"`
	Text        string         `json:"text"`
	Level       int            `json:"level"`
	AssetID     *string        `json:"asset_id"`
	Alt         string         `json:"alt"`
	Caption     string         `json:"caption"`
	LinkURL     string         `json:"link_url"`
	Images      []imageRequest `json:"images"`
	Ordered     bool           `json:"ordered"`
	Items       []string       `json:"items"`
	Attribution string         `json:"attribution"`
	Title       string         `json:"title"`
	Label       string         `json:"label"`
	URL         string         `json:"url"`
}

type imageRequest struct {
	AssetID string `json:"asset_id"`
	Alt     string `json:"alt"`
	Caption string `json:"caption"`
}

type seoRequest struct {
	Title        string  `json:"title"`
	Description  string  `json:"description"`
	CanonicalURL string  `json:"canonical_url"`
	OGAssetID    *string `json:"og_asset_id"`
	NoIndex      bool    `json:"noindex"`
}

type publishRequest struct {
	PublishedAt *string `json:"published_at"`
}

type entrySummary struct {
	ID                    string     `json:"id"`
	Type                  string     `json:"type"`
	Slug                  string     `json:"slug"`
	Title                 string     `json:"title"`
	Excerpt               string     `json:"excerpt"`
	Status                string     `json:"status"`
	Version               int64      `json:"version"`
	CoverAssetID          *string    `json:"cover_asset_id,omitempty"`
	Tags                  []string   `json:"tags"`
	Featured              bool       `json:"featured"`
	PublishedAt           *time.Time `json:"published_at,omitempty"`
	UpdatedAt             time.Time  `json:"updated_at"`
	HasUnpublishedChanges bool       `json:"has_unpublished_changes"`
}

type entryResponse struct {
	entrySummary
	Blocks     []blockResponse    `json:"blocks"`
	SEO        seoResponse        `json:"seo"`
	Published  *publishedResponse `json:"published,omitempty"`
	CreatedAt  time.Time          `json:"created_at"`
	ArchivedAt *time.Time         `json:"archived_at,omitempty"`
}

type publishedResponse struct {
	RevisionID  string    `json:"revision_id"`
	Revision    int       `json:"revision"`
	Slug        string    `json:"slug,omitempty"`
	PublishedAt time.Time `json:"published_at"`
	CreatedAt   time.Time `json:"created_at"`
}

type blockResponse struct {
	Type        string          `json:"type"`
	Text        string          `json:"text,omitempty"`
	Level       int             `json:"level,omitempty"`
	AssetID     *string         `json:"asset_id,omitempty"`
	Alt         string          `json:"alt,omitempty"`
	Caption     string          `json:"caption,omitempty"`
	LinkURL     string          `json:"link_url,omitempty"`
	Images      []imageResponse `json:"images,omitempty"`
	Ordered     bool            `json:"ordered,omitempty"`
	Items       []string        `json:"items,omitempty"`
	Attribution string          `json:"attribution,omitempty"`
	Title       string          `json:"title,omitempty"`
	Label       string          `json:"label,omitempty"`
	URL         string          `json:"url,omitempty"`
}

type imageResponse struct {
	AssetID string `json:"asset_id"`
	Alt     string `json:"alt,omitempty"`
	Caption string `json:"caption,omitempty"`
}

type seoResponse struct {
	Title        string  `json:"title,omitempty"`
	Description  string  `json:"description,omitempty"`
	CanonicalURL string  `json:"canonical_url,omitempty"`
	OGAssetID    *string `json:"og_asset_id,omitempty"`
	NoIndex      bool    `json:"noindex"`
}

type publishedEntrySummary struct {
	ID           string      `json:"id"`
	Type         string      `json:"type"`
	Slug         string      `json:"slug"`
	Title        string      `json:"title"`
	Excerpt      string      `json:"excerpt"`
	SEO          seoResponse `json:"seo"`
	CoverAssetID *string     `json:"cover_asset_id,omitempty"`
	Tags         []string    `json:"tags"`
	Featured     bool        `json:"featured"`
	PublishedAt  time.Time   `json:"published_at"`
	UpdatedAt    time.Time   `json:"updated_at"`
}

type publishedEntryResponse struct {
	publishedEntrySummary
	Blocks []blockResponse `json:"blocks"`
}

type revisionSummary struct {
	ID           string    `json:"id"`
	EntryID      string    `json:"entry_id"`
	Revision     int       `json:"revision"`
	Slug         string    `json:"slug"`
	Title        string    `json:"title"`
	Excerpt      string    `json:"excerpt"`
	CoverAssetID *string   `json:"cover_asset_id,omitempty"`
	Tags         []string  `json:"tags"`
	Featured     bool      `json:"featured"`
	CreatedAt    time.Time `json:"created_at"`
}

type revisionResponse struct {
	revisionSummary
	Blocks []blockResponse `json:"blocks"`
	SEO    seoResponse     `json:"seo"`
}

type listEntriesResponse struct {
	Entries []entrySummary `json:"entries"`
}

type listPublishedResponse struct {
	Entries []publishedEntrySummary `json:"entries"`
}

type listRevisionsResponse struct {
	Revisions []revisionSummary `json:"revisions"`
}

func draftFromRequest(request entryRequest) (domain.Draft, error) {
	blocks, err := blocksFromRequest(request.Blocks)
	if err != nil {
		return domain.Draft{}, err
	}
	coverAssetID, err := parseOptionalUUID(request.CoverAssetID, "cover_asset_id")
	if err != nil {
		return domain.Draft{}, err
	}
	ogAssetID, err := parseOptionalUUID(request.SEO.OGAssetID, "seo.og_asset_id")
	if err != nil {
		return domain.Draft{}, err
	}
	return domain.Draft{
		Slug:    request.Slug,
		Title:   request.Title,
		Excerpt: request.Excerpt,
		Blocks:  blocks,
		SEO: domain.SEO{
			Title:        request.SEO.Title,
			Description:  request.SEO.Description,
			CanonicalURL: request.SEO.CanonicalURL,
			OGAssetID:    ogAssetID,
			NoIndex:      request.SEO.NoIndex,
		},
		CoverAssetID: coverAssetID,
		Tags:         request.Tags,
		Featured:     request.Featured,
	}, nil
}

func blocksFromRequest(raw []blockRequest) ([]domain.Block, error) {
	blocks := make([]domain.Block, 0, len(raw))
	for index, item := range raw {
		assetID, err := parseOptionalUUID(item.AssetID, blockField(index, "asset_id"))
		if err != nil {
			return nil, err
		}
		images := make([]domain.Image, 0, len(item.Images))
		for imageIndex, image := range item.Images {
			imageAssetID, err := parseUUIDValue(image.AssetID, blockField(index, "images."+strconv.Itoa(imageIndex)+".asset_id"))
			if err != nil {
				return nil, err
			}
			images = append(images, domain.Image{
				AssetID: imageAssetID,
				Alt:     image.Alt,
				Caption: image.Caption,
			})
		}
		blocks = append(blocks, domain.Block{
			Type:        domain.BlockType(item.Type),
			Text:        item.Text,
			Level:       item.Level,
			AssetID:     assetID,
			Alt:         item.Alt,
			Caption:     item.Caption,
			LinkURL:     item.LinkURL,
			Images:      images,
			Ordered:     item.Ordered,
			Items:       item.Items,
			Attribution: item.Attribution,
			Title:       item.Title,
			Label:       item.Label,
			URL:         item.URL,
		})
	}
	return blocks, nil
}

func parseOptionalUUID(raw *string, field string) (*uuid.UUID, error) {
	if raw == nil {
		return nil, nil
	}
	value := strings.TrimSpace(*raw)
	if value == "" {
		return nil, nil
	}
	id, err := uuid.Parse(value)
	if err != nil {
		return nil, apperrors.Validation(apperrors.Detail{Field: field, Code: "invalid"})
	}
	return &id, nil
}

func parseUUIDValue(raw, field string) (uuid.UUID, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return uuid.Nil, nil
	}
	id, err := uuid.Parse(value)
	if err != nil {
		return uuid.Nil, apperrors.Validation(apperrors.Detail{Field: field, Code: "invalid"})
	}
	return id, nil
}

func blockField(index int, name string) string {
	return "blocks." + strconv.Itoa(index) + "." + name
}

func entryToSummary(entry domain.Entry, now time.Time) entrySummary {
	return entrySummary{
		ID:                    entry.ID.String(),
		Type:                  entry.Type.String(),
		Slug:                  entry.Slug,
		Title:                 entry.Title,
		Excerpt:               entry.Excerpt,
		Status:                string(entry.EffectiveStatus(now)),
		Version:               entry.Version,
		CoverAssetID:          uuidStringPointer(entry.CoverAssetID),
		Tags:                  tagsOrEmpty(entry.Tags),
		Featured:              entry.Featured,
		PublishedAt:           entry.PublishedAt,
		UpdatedAt:             entry.UpdatedAt,
		HasUnpublishedChanges: entry.HasUnpublishedChanges,
	}
}

func entryToResponse(entry domain.Entry, now time.Time) entryResponse {
	return entryResponse{
		entrySummary: entryToSummary(entry, now),
		Blocks:       blocksToResponse(entry.Blocks),
		SEO:          seoToResponse(entry.SEO),
		Published:    publishedInfo(entry),
		CreatedAt:    entry.CreatedAt,
		ArchivedAt:   entry.ArchivedAt,
	}
}

func publishedInfo(entry domain.Entry) *publishedResponse {
	if entry.PublishedRevisionID == nil {
		return nil
	}
	info := &publishedResponse{RevisionID: entry.PublishedRevisionID.String()}
	if entry.PublishedAt != nil {
		info.PublishedAt = *entry.PublishedAt
	}
	if entry.Published != nil {
		info.Revision = entry.Published.Number
		info.Slug = entry.Published.Slug
		info.CreatedAt = entry.Published.CreatedAt
	}
	return info
}

func publishedToSummary(entry domain.PublishedEntry) publishedEntrySummary {
	return publishedEntrySummary{
		ID:           entry.EntryID.String(),
		Type:         entry.Type.String(),
		Slug:         entry.Revision.Slug,
		Title:        entry.Revision.Title,
		Excerpt:      entry.Revision.Excerpt,
		SEO:          seoToResponse(entry.Revision.SEO),
		CoverAssetID: uuidStringPointer(entry.Revision.CoverAssetID),
		Tags:         tagsOrEmpty(entry.Revision.Tags),
		Featured:     entry.Revision.Featured,
		PublishedAt:  entry.PublishedAt,
		UpdatedAt:    entry.Revision.CreatedAt,
	}
}

func publishedToResponse(entry domain.PublishedEntry) publishedEntryResponse {
	return publishedEntryResponse{
		publishedEntrySummary: publishedToSummary(entry),
		Blocks:                blocksToResponse(entry.Revision.Blocks),
	}
}

func revisionToSummary(revision domain.Revision) revisionSummary {
	return revisionSummary{
		ID:           revision.ID.String(),
		EntryID:      revision.EntryID.String(),
		Revision:     revision.Number,
		Slug:         revision.Slug,
		Title:        revision.Title,
		Excerpt:      revision.Excerpt,
		CoverAssetID: uuidStringPointer(revision.CoverAssetID),
		Tags:         tagsOrEmpty(revision.Tags),
		Featured:     revision.Featured,
		CreatedAt:    revision.CreatedAt,
	}
}

func revisionToResponse(revision domain.Revision) revisionResponse {
	return revisionResponse{
		revisionSummary: revisionToSummary(revision),
		Blocks:          blocksToResponse(revision.Blocks),
		SEO:             seoToResponse(revision.SEO),
	}
}

func blocksToResponse(blocks []domain.Block) []blockResponse {
	response := make([]blockResponse, 0, len(blocks))
	for _, block := range blocks {
		images := make([]imageResponse, 0, len(block.Images))
		for _, image := range block.Images {
			images = append(images, imageResponse{
				AssetID: image.AssetID.String(),
				Alt:     image.Alt,
				Caption: image.Caption,
			})
		}
		response = append(response, blockResponse{
			Type:        block.Type.String(),
			Text:        block.Text,
			Level:       block.Level,
			AssetID:     uuidStringPointer(block.AssetID),
			Alt:         block.Alt,
			Caption:     block.Caption,
			LinkURL:     block.LinkURL,
			Images:      images,
			Ordered:     block.Ordered,
			Items:       block.Items,
			Attribution: block.Attribution,
			Title:       block.Title,
			Label:       block.Label,
			URL:         block.URL,
		})
	}
	return response
}

func seoToResponse(seo domain.SEO) seoResponse {
	return seoResponse{
		Title:        seo.Title,
		Description:  seo.Description,
		CanonicalURL: seo.CanonicalURL,
		OGAssetID:    uuidStringPointer(seo.OGAssetID),
		NoIndex:      seo.NoIndex,
	}
}

func uuidStringPointer(id *uuid.UUID) *string {
	if id == nil {
		return nil
	}
	value := id.String()
	return &value
}

func tagsOrEmpty(tags []string) []string {
	if tags == nil {
		return []string{}
	}
	return tags
}
