package domain

import (
	"regexp"
	"time"

	"github.com/google/uuid"
)

var (
	slugPattern = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,62}[a-z0-9])?$`)
	tagPattern  = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,30}[a-z0-9])?$`)
)

type Revision struct {
	ID           uuid.UUID
	EntryID      uuid.UUID
	Number       int
	Slug         string
	Title        string
	Excerpt      string
	Blocks       []Block
	SEO          SEO
	CoverAssetID *uuid.UUID
	Tags         []string
	Featured     bool
	CreatedBy    *uuid.UUID
	CreatedAt    time.Time
}

func (r Revision) Draft() Draft {
	return Draft{
		Slug:         r.Slug,
		Title:        r.Title,
		Excerpt:      r.Excerpt,
		Blocks:       r.Blocks,
		SEO:          r.SEO,
		CoverAssetID: r.CoverAssetID,
		Tags:         r.Tags,
		Featured:     r.Featured,
	}
}

type PublishedEntry struct {
	EntryID     uuid.UUID
	Type        EntryType
	Revision    Revision
	PublishedAt time.Time
}
