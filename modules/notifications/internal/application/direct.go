package application

import (
	"context"
	"strings"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/modules/notifications/internal/domain"
)

type DirectMessage struct {
	To      domain.Address
	ReplyTo *domain.Address
	Subject string
	Text    string
	HTML    string
}

func (s *Service) RenderDirect(ctx context.Context, in EnqueueInput) ([]DirectMessage, error) {
	key, err := domain.NormalizeTemplateKey(in.TemplateKey)
	if err != nil {
		return nil, validationError(err)
	}

	recipients, err := s.normalizeRecipients(in.To)
	if err != nil {
		return nil, err
	}

	eventName := strings.TrimSpace(in.EventName)
	if eventName == "" {
		eventName = "notification.direct"
	}
	eventName, err = domain.NormalizeEventName(eventName)
	if err != nil {
		return nil, validationError(err)
	}

	data, err := s.normalizeData(in.Data)
	if err != nil {
		return nil, err
	}

	template, compiled, err := s.loadTemplate(ctx, key)
	if err != nil {
		return nil, err
	}

	var replyTo *domain.Address
	if in.ReplyTo != nil {
		address, err := domain.ParseAddress(in.ReplyTo.String())
		if err != nil {
			return nil, apperrors.Validation(apperrors.Detail{Field: "reply_to", Code: "email"})
		}
		replyTo = &address
	}

	now := s.clock.Now()
	messages := make([]DirectMessage, 0, len(recipients))
	for _, recipient := range recipients {
		rendered, err := s.render(template, compiled, data, eventName, recipient, now)
		if err != nil {
			return nil, validationError(err)
		}
		messages = append(messages, DirectMessage{
			To:      recipient,
			ReplyTo: replyTo,
			Subject: rendered.Subject,
			Text:    rendered.Text,
			HTML:    rendered.HTML,
		})
	}
	return messages, nil
}
