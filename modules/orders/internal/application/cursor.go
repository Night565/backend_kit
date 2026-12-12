package application

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/modules/orders/internal/application/ports"
)

type cursorPayload struct {
	CreatedAt string `json:"t"`
	ID        string `json:"id"`
}

func encodeCursor(cursor ports.OrderCursor) (string, error) {
	payload := cursorPayload{
		CreatedAt: cursor.CreatedAt.UTC().Format(time.RFC3339Nano),
		ID:        cursor.ID.String(),
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

func decodeCursor(value string) (ports.OrderCursor, error) {
	raw, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil {
		return ports.OrderCursor{}, fmt.Errorf("cursor is invalid")
	}
	var payload cursorPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return ports.OrderCursor{}, fmt.Errorf("cursor is invalid")
	}
	at, err := time.Parse(time.RFC3339Nano, payload.CreatedAt)
	if err != nil {
		return ports.OrderCursor{}, fmt.Errorf("cursor is invalid")
	}
	id, err := uuid.Parse(payload.ID)
	if err != nil || id == uuid.Nil {
		return ports.OrderCursor{}, fmt.Errorf("cursor is invalid")
	}
	return ports.OrderCursor{CreatedAt: at, ID: id}, nil
}
