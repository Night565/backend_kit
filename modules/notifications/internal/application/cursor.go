package application

import (
	"encoding/base64"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/modules/notifications/internal/application/ports"
)

func encodeCursor(at time.Time, id uuid.UUID) string {
	value := at.UTC().Format(time.RFC3339Nano) + "|" + id.String()
	return base64.RawURLEncoding.EncodeToString([]byte(value))
}

func decodeTemplateCursor(value string) (ports.TemplateCursor, error) {
	at, id, err := decodeCursor(value)
	if err != nil {
		return ports.TemplateCursor{}, err
	}
	return ports.TemplateCursor{UpdatedAt: at, ID: id}, nil
}

func decodeRuleCursor(value string) (ports.RuleCursor, error) {
	at, id, err := decodeCursor(value)
	if err != nil {
		return ports.RuleCursor{}, err
	}
	return ports.RuleCursor{UpdatedAt: at, ID: id}, nil
}

func decodeDeliveryCursor(value string) (ports.DeliveryCursor, error) {
	at, id, err := decodeCursor(value)
	if err != nil {
		return ports.DeliveryCursor{}, err
	}
	return ports.DeliveryCursor{CreatedAt: at, ID: id}, nil
}

func decodeCursor(value string) (time.Time, uuid.UUID, error) {
	raw, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil {
		return time.Time{}, uuid.Nil, err
	}
	left, right, ok := strings.Cut(string(raw), "|")
	if !ok {
		return time.Time{}, uuid.Nil, fmt.Errorf("cursor separator is missing")
	}
	at, err := time.Parse(time.RFC3339Nano, left)
	if err != nil {
		return time.Time{}, uuid.Nil, err
	}
	id, err := uuid.Parse(right)
	if err != nil {
		return time.Time{}, uuid.Nil, err
	}
	return at, id, nil
}
