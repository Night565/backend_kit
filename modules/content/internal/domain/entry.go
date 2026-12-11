package domain

import (
	"encoding/json"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

type EntryType string

const (
	EntryTypePage    EntryType = "page"
	EntryTypeArticle EntryType = "article"
)

func ParseEntryType(raw string) (EntryType, error) {
	value := EntryType(strings.ToLower(strings.TrimSpace(raw)))
	switch value {
	case EntryTypePage, EntryTypeArticle:
		return value, nil
	default:
		return "", &FieldError{Field: "type", Code: "oneof"}
	}
}

func (t EntryType) Valid() bool {
	return t == EntryTypePage || t == EntryTypeArticle
}

func (t EntryType) String() string {
	return string(t)
}

type Draft struct {
	Slug         string     `json:"slug"`
	Title        string     `json:"title"`
	Excerpt      string     `json:"excerpt"`
	Blocks       []Block    `json:"blocks"`
	SEO          SEO        `json:"seo"`
	CoverAssetID *uuid.UUID `json:"cover_asset_id,omitempty"`
	Tags         []string   `json:"tags"`
	Featured     bool       `json:"featured"`
}

type Entry struct {
	ID                    uuid.UUID
	Type                  EntryType
	Slug                  string
	Title                 string
	Excerpt               string
	Blocks                []Block
	SEO                   SEO
	CoverAssetID          *uuid.UUID
	Tags                  []string
	Featured              bool
	Status                Status
	Version               int64
	PublishedRevisionID   *uuid.UUID
	PublishedSlug         string
	PublishedAt           *time.Time
	CreatedBy             *uuid.UUID
	CreatedAt             time.Time
	UpdatedAt             time.Time
	ArchivedAt            *time.Time
	Published             *Revision
	HasUnpublishedChanges bool
}

func (e Entry) Draft() Draft {
	return Draft{
		Slug:         e.Slug,
		Title:        e.Title,
		Excerpt:      e.Excerpt,
		Blocks:       e.Blocks,
		SEO:          e.SEO,
		CoverAssetID: e.CoverAssetID,
		Tags:         e.Tags,
		Featured:     e.Featured,
	}
}

func (e *Entry) ApplyDraft(draft Draft) {
	e.Slug = draft.Slug
	e.Title = draft.Title
	e.Excerpt = draft.Excerpt
	e.Blocks = draft.Blocks
	e.SEO = draft.SEO
	e.CoverAssetID = draft.CoverAssetID
	e.Tags = draft.Tags
	e.Featured = draft.Featured
}

func (e Entry) DraftChanged() bool {
	if e.Published == nil {
		return false
	}
	return !DraftsEqual(e.Draft(), e.Published.Draft())
}

func DraftsEqual(first, second Draft) bool {
	return first.Slug == second.Slug &&
		first.Title == second.Title &&
		first.Excerpt == second.Excerpt &&
		first.SEO.Equal(second.SEO) &&
		uuidPointerEqual(first.CoverAssetID, second.CoverAssetID) &&
		first.Featured == second.Featured &&
		slices.Equal(first.Tags, second.Tags) &&
		reflect.DeepEqual(first.Blocks, second.Blocks)
}

func NormalizeDraft(entryType EntryType, draft Draft, maxContentBytes int) (Draft, error) {
	if !entryType.Valid() {
		return Draft{}, &FieldError{Field: "type", Code: "oneof"}
	}
	if maxContentBytes <= 0 {
		maxContentBytes = MaxBlockBytes
	}

	slug, err := NormalizeSlug(draft.Slug)
	if err != nil {
		return Draft{}, err
	}
	draft.Slug = slug

	title, err := normalizeSingleLine(draft.Title, "title", MaxTitleLength)
	if err != nil {
		return Draft{}, err
	}
	if title == "" {
		return Draft{}, &FieldError{Field: "title", Code: "required"}
	}
	draft.Title = title

	excerpt, err := normalizeText(draft.Excerpt, "excerpt", MaxExcerptLength)
	if err != nil {
		return Draft{}, err
	}
	draft.Excerpt = excerpt

	blocks, err := NormalizeBlocks(draft.Blocks, maxContentBytes)
	if err != nil {
		return Draft{}, err
	}
	draft.Blocks = blocks

	seo, err := NormalizeSEO(draft.SEO)
	if err != nil {
		return Draft{}, err
	}
	draft.SEO = seo

	if entryType == EntryTypeArticle {
		tags, err := NormalizeTags(draft.Tags)
		if err != nil {
			return Draft{}, err
		}
		draft.Tags = tags
		if draft.CoverAssetID != nil && *draft.CoverAssetID == uuid.Nil {
			return Draft{}, &FieldError{Field: "cover_asset_id", Code: "invalid"}
		}
	} else {
		if len(draft.Tags) > 0 {
			return Draft{}, &FieldError{Field: "tags", Code: "invalid"}
		}
		draft.Tags = []string{}
		if draft.CoverAssetID != nil {
			return Draft{}, &FieldError{Field: "cover_asset_id", Code: "invalid"}
		}
		if draft.Featured {
			return Draft{}, &FieldError{Field: "featured", Code: "invalid"}
		}
	}

	encoded, err := json.Marshal(draft)
	if err != nil {
		return Draft{}, err
	}
	if len(encoded) > maxContentBytes {
		return Draft{}, &FieldError{Field: "content", Code: "max"}
	}
	return draft, nil
}

func ValidatePublish(draft Draft) error {
	if strings.TrimSpace(draft.Title) == "" {
		return &FieldError{Field: "title", Code: "required"}
	}
	if strings.TrimSpace(draft.Slug) == "" {
		return &FieldError{Field: "slug", Code: "required"}
	}
	if len(draft.Blocks) == 0 {
		return &FieldError{Field: "blocks", Code: "required"}
	}
	return nil
}

func NormalizeSlug(raw string) (string, error) {
	value := strings.ToLower(strings.TrimSpace(raw))
	if value == "" {
		return "", &FieldError{Field: "slug", Code: "required"}
	}
	if len(value) > MaxSlugLength || !slugPattern.MatchString(value) {
		return "", &FieldError{Field: "slug", Code: "invalid"}
	}
	return value, nil
}

func NormalizeTag(raw string) (string, error) {
	value := strings.ToLower(strings.TrimSpace(raw))
	if value == "" {
		return "", &FieldError{Field: "tag", Code: "required"}
	}
	if len(value) > MaxTagLength || !tagPattern.MatchString(value) {
		return "", &FieldError{Field: "tag", Code: "invalid"}
	}
	return value, nil
}

func NormalizeTags(raw []string) ([]string, error) {
	if len(raw) > MaxTags {
		return nil, &FieldError{Field: "tags", Code: "max"}
	}
	tags := make([]string, 0, len(raw))
	seen := make(map[string]struct{}, len(raw))
	for index, tag := range raw {
		value, err := NormalizeTag(tag)
		if err != nil {
			return nil, &FieldError{Field: "tags." + strconv.Itoa(index), Code: "invalid"}
		}
		if _, exists := seen[value]; exists {
			continue
		}
		seen[value] = struct{}{}
		tags = append(tags, value)
	}
	return tags, nil
}

func uuidPointerEqual(first, second *uuid.UUID) bool {
	if first == nil || second == nil {
		return first == nil && second == nil
	}
	return *first == *second
}
