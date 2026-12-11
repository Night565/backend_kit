package forms

import (
	"github.com/Night565/backend_kit/modules/forms/internal/application/ports"
	"github.com/Night565/backend_kit/modules/forms/internal/domain"
)

const (
	PermissionFormRead   = domain.PermissionFormRead
	PermissionFormManage = domain.PermissionFormManage

	PermissionSubmissionRead   = domain.PermissionSubmissionRead
	PermissionSubmissionManage = domain.PermissionSubmissionManage
)

const EventSubmissionCreated = ports.EventSubmissionCreated

type SubmissionCreatedEvent = ports.SubmissionCreatedEvent
