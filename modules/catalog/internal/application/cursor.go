package application

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/modules/catalog/internal/application/ports"
	"github.com/Night565/backend_kit/modules/catalog/internal/domain"
)

type productCursorPayload struct {
	Sort  string `json:"s"`
	Time  string `json:"t,omitempty"`
	Price int64  `json:"p"`
	Title string `json:"ti,omitempty"`
	ID    string `json:"id"`
}

func encodeProductCursor(cursor ports.ProductCursor) (string, error) {
	payload := productCursorPayload{
		Sort:  cursor.Sort.String(),
		Price: cursor.Price,
		Title: cursor.Title,
		ID:    cursor.ID.String(),
	}
	if !cursor.Time.IsZero() {
		payload.Time = cursor.Time.UTC().Format(time.RFC3339Nano)
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(encoded), nil
}

func decodeProductCursor(value string, sort domain.ProductSort) (ports.ProductCursor, error) {
	raw, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil {
		return ports.ProductCursor{}, err
	}
	var payload productCursorPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return ports.ProductCursor{}, err
	}
	if payload.Sort != sort.String() {
		return ports.ProductCursor{}, fmt.Errorf("cursor sort does not match the request")
	}
	id, err := uuid.Parse(payload.ID)
	if err != nil {
		return ports.ProductCursor{}, err
	}
	cursor := ports.ProductCursor{
		Sort:  sort,
		Price: payload.Price,
		Title: payload.Title,
		ID:    id,
	}
	if payload.Time != "" {
		parsed, err := time.Parse(time.RFC3339Nano, payload.Time)
		if err != nil {
			return ports.ProductCursor{}, err
		}
		cursor.Time = parsed
	}
	return cursor, nil
}

func nextProductCursor(items []ports.ProductListItem, sort domain.ProductSort, public bool) (string, error) {
	if len(items) == 0 {
		return "", nil
	}
	last := items[len(items)-1]
	cursor := ports.ProductCursor{Sort: sort, ID: last.ID}
	switch sort {
	case domain.ProductSortNew:
		if public {
			if last.PublishedAt == nil {
				return "", fmt.Errorf("published product has no published_at")
			}
			cursor.Time = *last.PublishedAt
		} else {
			cursor.Time = last.UpdatedAt
		}
	case domain.ProductSortPriceAsc, domain.ProductSortPriceDesc:
		if last.PriceFromAmount != nil {
			cursor.Price = *last.PriceFromAmount
		}
	case domain.ProductSortTitle:
		cursor.Title = strings.ToLower(last.Title)
	}
	return encodeProductCursor(cursor)
}

type sitemapCursorPayload struct {
	Kind string `json:"k"`
	Slug string `json:"s"`
}

func encodeSitemapCursor(cursor ports.SitemapCursor) (string, error) {
	encoded, err := json.Marshal(sitemapCursorPayload{Kind: cursor.Kind, Slug: cursor.Slug})
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(encoded), nil
}

func decodeSitemapCursor(value string) (ports.SitemapCursor, error) {
	raw, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil {
		return ports.SitemapCursor{}, err
	}
	var payload sitemapCursorPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return ports.SitemapCursor{}, err
	}
	if payload.Kind == "" || payload.Slug == "" {
		return ports.SitemapCursor{}, fmt.Errorf("cursor is incomplete")
	}
	return ports.SitemapCursor{Kind: payload.Kind, Slug: payload.Slug}, nil
}

func nextSitemapCursor(refs []ports.SitemapRef) (string, error) {
	if len(refs) == 0 {
		return "", nil
	}
	last := refs[len(refs)-1]
	return encodeSitemapCursor(ports.SitemapCursor{Kind: last.Kind, Slug: last.Slug})
}
