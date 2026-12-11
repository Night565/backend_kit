package application

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/core/events"
	"github.com/Night565/backend_kit/modules/notifications/internal/domain"
)

func (s *Service) normalizeData(raw map[string]any) (map[string]any, error) {
	if raw == nil {
		raw = map[string]any{}
	}
	encoded, err := json.Marshal(raw)
	if err != nil {
		return nil, apperrors.Validation(apperrors.Detail{Field: "data", Code: "json"}).WithCause(err)
	}
	if len(encoded) > s.maxDataBytes {
		return nil, apperrors.Validation(apperrors.Detail{Field: "data", Code: "max"})
	}

	var normalized map[string]any
	if err := json.Unmarshal(encoded, &normalized); err != nil {
		return nil, apperrors.Validation(apperrors.Detail{Field: "data", Code: "json"}).WithCause(err)
	}
	return normalized, nil
}

func (s *Service) eventData(event events.Event) (map[string]any, error) {
	if event == nil {
		return nil, fmt.Errorf("notifications: event is required")
	}
	encoded, err := json.Marshal(event)
	if err != nil {
		return nil, fmt.Errorf("notifications: encode event: %w", err)
	}
	if len(encoded) > s.maxDataBytes {
		return nil, fmt.Errorf("notifications: event payload exceeds data limit")
	}

	var payload map[string]any
	if err := json.Unmarshal(encoded, &payload); err != nil {
		return nil, fmt.Errorf("notifications: decode event payload: %w", err)
	}
	return payload, nil
}

func notificationMeta(eventName string, now time.Time, recipient domain.Address) map[string]any {
	return map[string]any{
		"event_name":  eventName,
		"occurred_at": now.UTC().Format(time.RFC3339Nano),
		"recipient": map[string]any{
			"email": recipient.Email,
			"name":  recipient.Name,
		},
	}
}

func (s *Service) render(
	template domain.Template,
	compiled *domain.CompiledTemplate,
	data map[string]any,
	eventName string,
	recipient domain.Address,
	now time.Time,
) (domain.Rendered, error) {
	payload := domain.CloneMap(data)
	payload["_notification"] = notificationMeta(eventName, now, recipient)

	rendered, err := compiled.Render(payload)
	if err != nil {
		return domain.Rendered{}, err
	}
	if len(rendered.Text)+len(rendered.HTML) > s.maxMessageBytes {
		return domain.Rendered{}, apperrors.Validation(apperrors.Detail{Field: "body", Code: "max"})
	}
	return rendered, nil
}

func (s *Service) loadTemplate(ctx context.Context, key string) (domain.Template, *domain.CompiledTemplate, error) {
	template, err := s.store.Templates().GetByKey(ctx, key)
	if err != nil {
		return domain.Template{}, nil, mapTemplateError(err, "Template not found")
	}
	compiled, err := domain.CompileTemplate(template)
	if err != nil {
		return domain.Template{}, nil, fmt.Errorf("notifications: compile template %q: %w", key, err)
	}
	return template, compiled, nil
}
