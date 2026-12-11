package media

import (
	"context"

	"github.com/google/uuid"
)

const (
	AuditActionAssetUploaded = "media.asset.uploaded"
	AuditActionAssetUpdated  = "media.asset.updated"
	AuditActionAssetDeleted  = "media.asset.deleted"

	AuditOutcomeSuccess = "success"
)

type AuditEvent struct {
	Action     string
	Outcome    string
	ActorID    uuid.UUID
	AssetID    uuid.UUID
	Version    int64
	Visibility string
}

type Auditor interface {
	Record(ctx context.Context, event AuditEvent)
}
