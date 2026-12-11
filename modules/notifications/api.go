package notifications

import (
	"github.com/Night565/backend_kit/modules/notifications/internal/domain"
)

const (
	PermissionTemplateRead   = domain.PermissionTemplateRead
	PermissionTemplateManage = domain.PermissionTemplateManage
	PermissionRuleRead       = domain.PermissionRuleRead
	PermissionRuleManage     = domain.PermissionRuleManage
	PermissionDeliveryRead   = domain.PermissionDeliveryRead
	PermissionDeliveryManage = domain.PermissionDeliveryManage
)

type EnqueueRequest struct {
	TemplateKey string
	To          []Address
	ReplyTo     *Address
	Data        map[string]any
	EventName   string
	DedupeKey   string
}

type ProcessResult struct {
	Claimed  int
	Sent     int
	Retried  int
	Failed   int
	Released int
}
