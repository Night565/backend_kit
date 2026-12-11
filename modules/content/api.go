package content

import (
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
