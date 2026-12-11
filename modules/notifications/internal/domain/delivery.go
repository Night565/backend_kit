package domain

import (
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

type DeliveryStatus string

const (
	DeliveryPending DeliveryStatus = "pending"
	DeliverySending DeliveryStatus = "sending"
	DeliverySent    DeliveryStatus = "sent"
	DeliveryFailed  DeliveryStatus = "failed"
)

func ParseDeliveryStatus(raw string) (DeliveryStatus, error) {
	switch DeliveryStatus(strings.TrimSpace(raw)) {
	case DeliveryPending:
		return DeliveryPending, nil
	case DeliverySending:
		return DeliverySending, nil
	case DeliverySent:
		return DeliverySent, nil
	case DeliveryFailed:
		return DeliveryFailed, nil
	default:
		return "", fmt.Errorf("delivery status is invalid")
	}
}

func (s DeliveryStatus) String() string {
	return string(s)
}

func (s DeliveryStatus) Terminal() bool {
	return s == DeliverySent || s == DeliveryFailed
}

type Delivery struct {
	ID              uuid.UUID
	RuleID          *uuid.UUID
	RuleName        string
	EventName       string
	TemplateKey     string
	TemplateVersion int64
	Recipient       string
	RecipientName   string
	ReplyTo         string
	Subject         string
	BodyText        string
	BodyHTML        string
	Status          DeliveryStatus
	Attempts        int
	MaxAttempts     int
	NextAttemptAt   time.Time
	LockedUntil     *time.Time
	LastError       string
	DedupeKey       string
	CreatedAt       time.Time
	UpdatedAt       time.Time
	FinishedAt      *time.Time
}

func ValidateDelivery(delivery Delivery) error {
	if delivery.ID == uuid.Nil {
		return fmt.Errorf("delivery id is required")
	}
	if strings.TrimSpace(delivery.RuleName) == "" {
		return fmt.Errorf("rule name is required")
	}
	if strings.TrimSpace(delivery.EventName) == "" {
		return fmt.Errorf("event name is required")
	}
	if _, err := NormalizeTemplateKey(delivery.TemplateKey); err != nil {
		return fmt.Errorf("template key is invalid")
	}
	if delivery.TemplateVersion <= 0 {
		return fmt.Errorf("template version must be positive")
	}
	if !(Address{Email: delivery.Recipient, Name: delivery.RecipientName}).Valid() {
		return fmt.Errorf("recipient is invalid")
	}
	if delivery.ReplyTo != "" {
		if _, err := ParseAddress(delivery.ReplyTo); err != nil {
			return fmt.Errorf("reply-to is invalid")
		}
	}
	if delivery.Subject == "" || strings.ContainsAny(delivery.Subject, "\r\n") || len(delivery.Subject) > MaxSubjectLength {
		return fmt.Errorf("subject is invalid")
	}
	if strings.TrimSpace(delivery.BodyText) == "" {
		return fmt.Errorf("text body is required")
	}
	if delivery.Attempts < 0 {
		return fmt.Errorf("attempts must not be negative")
	}
	if delivery.MaxAttempts <= 0 {
		return fmt.Errorf("max attempts must be positive")
	}
	if delivery.CreatedAt.IsZero() || delivery.UpdatedAt.IsZero() {
		return fmt.Errorf("timestamps are required")
	}
	if !delivery.Status.Valid() {
		return fmt.Errorf("delivery status is invalid")
	}
	return nil
}

func (s DeliveryStatus) Valid() bool {
	switch s {
	case DeliveryPending, DeliverySending, DeliverySent, DeliveryFailed:
		return true
	default:
		return false
	}
}

func (d Delivery) CanRetry() bool {
	return d.Status == DeliveryFailed
}

func Backoff(attempt int, base, maximum time.Duration) time.Duration {
	if base <= 0 {
		return 0
	}
	if attempt < 1 {
		attempt = 1
	}
	if attempt > 62 {
		attempt = 62
	}

	value := base
	for i := 1; i < attempt; i++ {
		if maximum > 0 && value >= maximum/2 {
			return maximum
		}
		if value > time.Duration(1<<62) {
			if maximum > 0 {
				return maximum
			}
			return value
		}
		value *= 2
	}
	if maximum > 0 && value > maximum {
		return maximum
	}
	return value
}
