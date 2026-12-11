package domain

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

var (
	testAsset = uuid.MustParse("11111111-1111-7111-8111-111111111111")
	testCover = uuid.MustParse("22222222-2222-7222-8222-222222222222")
	testNow   = time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
)

func TestNormalizeSlug(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
		ok    bool
	}{
		{name: "simple", input: "About", want: "about", ok: true},
		{name: "single character", input: "a", want: "a", ok: true},
		{name: "hyphen", input: "company-news", want: "company-news", ok: true},
		{name: "empty", input: " ", ok: false},
		{name: "leading hyphen", input: "-about", ok: false},
		{name: "trailing hyphen", input: "about-", ok: false},
		{name: "space", input: "about us", ok: false},
		{name: "too long", input: strings.Repeat("a", MaxSlugLength+1), ok: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := NormalizeSlug(test.input)
			if test.ok {
				if err != nil || got != test.want {
					t.Fatalf("NormalizeSlug(%q) = %q, %v; want %q", test.input, got, err, test.want)
				}
				return
			}
			if err == nil {
				t.Fatalf("NormalizeSlug(%q) = %q, want error", test.input, got)
			}
		})
	}
}

func TestNormalizeBlocks(t *testing.T) {
	blocks, err := NormalizeBlocks([]Block{
		{Type: BlockTypeHeading, Text: "  Title  ", Level: 0},
		{Type: BlockTypeParagraph, Text: " First line\nSecond line ", Level: 4},
		{Type: BlockTypeImage, AssetID: &testAsset, Alt: "Logo", LinkURL: "/company"},
		{Type: BlockTypeGallery, Images: []Image{{AssetID: testAsset, Alt: "One"}}},
		{Type: BlockTypeQuote, Text: "Quote", Attribution: "Author"},
		{Type: BlockTypeList, Ordered: true, Items: []string{"one", "two"}},
		{Type: BlockTypeCTA, Title: "Call us", Label: "Contact", URL: "https://example.com/contact"},
	}, 1<<20)
	if err != nil {
		t.Fatalf("NormalizeBlocks() error = %v", err)
	}
	if len(blocks) != 7 {
		t.Fatalf("blocks = %d, want 7", len(blocks))
	}
	if blocks[0].Level != 2 || blocks[0].Text != "Title" {
		t.Fatalf("heading = %+v", blocks[0])
	}
	if blocks[1].Level != 0 || blocks[1].Text != "First line\nSecond line" {
		t.Fatalf("paragraph = %+v", blocks[1])
	}
	if blocks[3].Images[0].AssetID != testAsset {
		t.Fatalf("gallery = %+v", blocks[3])
	}
	if !blocks[5].Ordered || len(blocks[5].Items) != 2 {
		t.Fatalf("list = %+v", blocks[5])
	}
}

func TestNormalizeBlocksRejectsInvalid(t *testing.T) {
	tests := []struct {
		name  string
		block Block
	}{
		{name: "unknown type", block: Block{Type: "video"}},
		{name: "heading without text", block: Block{Type: BlockTypeHeading}},
		{name: "heading level", block: Block{Type: BlockTypeHeading, Text: "Title", Level: 7}},
		{name: "paragraph without text", block: Block{Type: BlockTypeParagraph}},
		{name: "image without asset", block: Block{Type: BlockTypeImage}},
		{name: "image unsafe link", block: Block{Type: BlockTypeImage, AssetID: &testAsset, LinkURL: "javascript:alert(1)"}},
		{name: "gallery without images", block: Block{Type: BlockTypeGallery}},
		{name: "gallery nil asset", block: Block{Type: BlockTypeGallery, Images: []Image{{}}}},
		{name: "quote without text", block: Block{Type: BlockTypeQuote}},
		{name: "list without items", block: Block{Type: BlockTypeList}},
		{name: "empty list item", block: Block{Type: BlockTypeList, Items: []string{" "}}},
		{name: "cta without label", block: Block{Type: BlockTypeCTA, URL: "/contact"}},
		{name: "cta without url", block: Block{Type: BlockTypeCTA, Label: "Contact"}},
		{name: "cta protocol relative", block: Block{Type: BlockTypeCTA, Label: "Contact", URL: "//evil.example"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := NormalizeBlocks([]Block{test.block}, 1<<20); err == nil {
				t.Fatal("expected a validation error")
			}
		})
	}
}

func TestNormalizeBlocksSizeLimit(t *testing.T) {
	block := Block{Type: BlockTypeParagraph, Text: strings.Repeat("a", 1_000)}
	if _, err := NormalizeBlocks([]Block{block}, 10); err == nil {
		t.Fatal("expected a size error")
	}
}

func TestNormalizeDraft(t *testing.T) {
	draft, err := NormalizeDraft(EntryTypeArticle, Draft{
		Slug:    "Company-News",
		Title:   "News",
		Excerpt: "Short",
		Blocks:  []Block{{Type: BlockTypeParagraph, Text: "Body"}},
		SEO: SEO{
			Title:        "SEO",
			Description:  "Description",
			CanonicalURL: "https://example.com/news",
			OGAssetID:    &testAsset,
		},
		CoverAssetID: &testCover,
		Tags:         []string{"Go", "go", "news"},
		Featured:     true,
	}, 1<<20)
	if err != nil {
		t.Fatalf("NormalizeDraft() error = %v", err)
	}
	if draft.Slug != "company-news" || len(draft.Tags) != 2 || draft.Tags[0] != "go" || draft.Tags[1] != "news" {
		t.Fatalf("draft = %+v", draft)
	}
}

func TestNormalizeDraftRejectsPageOnlyFields(t *testing.T) {
	tests := []Draft{
		{Slug: "about", Title: "About", Tags: []string{"news"}},
		{Slug: "about", Title: "About", CoverAssetID: &testCover},
		{Slug: "about", Title: "About", Featured: true},
	}
	for index, draft := range tests {
		if _, err := NormalizeDraft(EntryTypePage, draft, 1<<20); err == nil {
			t.Fatalf("case %d: expected a validation error", index)
		}
	}
}

func TestNormalizeDraftRejectsUnsafeSEO(t *testing.T) {
	if _, err := NormalizeDraft(EntryTypePage, Draft{
		Slug:   "about",
		Title:  "About",
		Blocks: []Block{{Type: BlockTypeParagraph, Text: "Body"}},
		SEO:    SEO{CanonicalURL: "javascript:alert(1)"},
	}, 1<<20); err == nil {
		t.Fatal("expected a validation error")
	}
}

func TestNormalizeTags(t *testing.T) {
	tags, err := NormalizeTags([]string{" News ", "news", "Company-Events"})
	if err != nil {
		t.Fatalf("NormalizeTags() error = %v", err)
	}
	if len(tags) != 2 || tags[0] != "news" || tags[1] != "company-events" {
		t.Fatalf("tags = %v", tags)
	}
	if _, err := NormalizeTags([]string{"bad tag"}); err == nil {
		t.Fatal("expected a validation error")
	}
}

func TestEntryEffectiveStatus(t *testing.T) {
	publishedAt := testNow.Add(-time.Hour)
	revisionID := uuid.New()
	entry := Entry{Status: StatusPublished, PublishedRevisionID: &revisionID, PublishedAt: &publishedAt}
	if status := entry.EffectiveStatus(testNow); status != EffectiveStatusPublished {
		t.Fatalf("status = %q, want published", status)
	}
	if !entry.Visible(testNow) {
		t.Fatal("entry must be visible")
	}

	future := testNow.Add(time.Hour)
	entry.PublishedAt = &future
	if status := entry.EffectiveStatus(testNow); status != EffectiveStatusScheduled {
		t.Fatalf("status = %q, want scheduled", status)
	}
	if entry.Visible(testNow) {
		t.Fatal("scheduled entry must not be visible")
	}

	entry.Status = StatusArchived
	if status := entry.EffectiveStatus(testNow); status != EffectiveStatusArchived {
		t.Fatalf("status = %q, want archived", status)
	}
}

func TestDraftsEqual(t *testing.T) {
	first := Draft{
		Slug:         "about",
		Title:        "About",
		Blocks:       []Block{{Type: BlockTypeParagraph, Text: "Body"}},
		SEO:          SEO{OGAssetID: &testAsset},
		Tags:         []string{"news"},
		CoverAssetID: &testCover,
	}
	second := first
	second.Blocks = []Block{{Type: BlockTypeParagraph, Text: "Body"}}
	if !DraftsEqual(first, second) {
		t.Fatal("drafts must be equal")
	}
	second.Blocks[0].Text = "Other"
	if DraftsEqual(first, second) {
		t.Fatal("drafts must differ")
	}
}
