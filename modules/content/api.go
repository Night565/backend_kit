package content

import (
	"time"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/modules/content/internal/application/ports"
	"github.com/Night565/backend_kit/modules/content/internal/domain"
)

const (
	PermissionPageRead   = domain.PermissionPageRead
	PermissionPageManage = domain.PermissionPageManage

	PermissionArticleRead   = domain.PermissionArticleRead
	PermissionArticleManage = domain.PermissionArticleManage
)

const (
	EventEntryPublished   = ports.EventEntryPublished
	EventEntryScheduled   = ports.EventEntryScheduled
	EventEntryUnpublished = ports.EventEntryUnpublished
)

type EntryPublishedEvent = ports.EntryPublishedEvent
type EntryScheduledEvent = ports.EntryScheduledEvent
type EntryUnpublishedEvent = ports.EntryUnpublishedEvent

type PublishedRef struct {
	EntryID     uuid.UUID
	Type        string
	Slug        string
	PublishedAt time.Time
	NoIndex     bool
}

type PublishedRefsPage struct {
	Refs       []PublishedRef
	NextCursor string
}
