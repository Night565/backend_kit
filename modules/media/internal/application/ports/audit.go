package ports

import (
	"context"

	"github.com/google/uuid"
)

const (
	ActionAssetUploaded = "media.asset.uploaded"
	ActionAssetUpdated  = "media.asset.updated"
	ActionAssetDeleted  = "media.asset.deleted"

	AuditOutcomeSuccess = "success"
	AuditOutcomeFailure = "failure"
)

type AuditEvent struct {
	Action     string
	Outcome    string
	ActorID    uuid.UUID
	AssetID    uuid.UUID
	Version    int64
	Visibility string
	Reason     string
}

type Auditor interface {
	Record(ctx context.Context, event AuditEvent)
}

type NoopAuditor struct{}

func (NoopAuditor) Record(context.Context, AuditEvent) {}
