package application

import (
	"encoding/base64"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/modules/content/internal/application/ports"
)

func encodeTimeCursor(at time.Time, id uuid.UUID) string {
	value := at.UTC().Format(time.RFC3339Nano) + "|" + id.String()
	return base64.RawURLEncoding.EncodeToString([]byte(value))
}

func decodeTimeCursor(value string) (time.Time, uuid.UUID, error) {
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

func decodeEntryCursor(value string) (ports.EntryCursor, error) {
	at, id, err := decodeTimeCursor(value)
	if err != nil {
		return ports.EntryCursor{}, err
	}
	return ports.EntryCursor{UpdatedAt: at, ID: id}, nil
}

func decodePublishedCursor(value string) (ports.PublishedCursor, error) {
	at, id, err := decodeTimeCursor(value)
	if err != nil {
		return ports.PublishedCursor{}, err
	}
	return ports.PublishedCursor{PublishedAt: at, ID: id}, nil
}

func encodeRevisionCursor(number int) string {
	return base64.RawURLEncoding.EncodeToString([]byte(strconv.Itoa(number)))
}

func decodeRevisionCursor(value string) (ports.RevisionCursor, error) {
	raw, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil {
		return ports.RevisionCursor{}, err
	}
	number, err := strconv.Atoi(string(raw))
	if err != nil || number <= 0 {
		return ports.RevisionCursor{}, fmt.Errorf("cursor revision is invalid")
	}
	return ports.RevisionCursor{Number: number}, nil
}
