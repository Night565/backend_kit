package ports

import (
	"context"
	stderrors "errors"
	"time"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/modules/notifications/internal/domain"
)

var (
	ErrNotFound         = stderrors.New("not found")
	ErrConflict         = stderrors.New("conflict")
	ErrTemplateNotFound = stderrors.New("template not found")
	ErrTemplateKeyTaken = stderrors.New("template key taken")
	ErrTemplateInUse    = stderrors.New("template in use")
)

type TemplateCursor struct {
	UpdatedAt time.Time
	ID        uuid.UUID
}

type TemplateListFilter struct {
	Limit  int
	Cursor TemplateCursor
}

type RuleCursor struct {
	UpdatedAt time.Time
	ID        uuid.UUID
}

type RuleListFilter struct {
	Limit     int
	Cursor    RuleCursor
	EventName string
	Enabled   *bool
}

type DeliveryCursor struct {
	CreatedAt time.Time
	ID        uuid.UUID
}

type DeliveryListFilter struct {
	Limit     int
	Cursor    DeliveryCursor
	Status    domain.DeliveryStatus
	EventName string
	RuleID    *uuid.UUID
	From      *time.Time
	To        *time.Time
}

type TemplateRepository interface {
	Insert(ctx context.Context, template domain.Template) error
	Get(ctx context.Context, id uuid.UUID) (domain.Template, error)
	GetByKey(ctx context.Context, key string) (domain.Template, error)
	List(ctx context.Context, filter TemplateListFilter) ([]domain.Template, error)
	Update(ctx context.Context, template domain.Template, expectedVersion int64) (domain.Template, error)
	Delete(ctx context.Context, id uuid.UUID, expectedVersion int64) error
}

type RuleRepository interface {
	Insert(ctx context.Context, rule domain.Rule) error
	Get(ctx context.Context, id uuid.UUID) (domain.Rule, error)
	List(ctx context.Context, filter RuleListFilter) ([]domain.Rule, error)
	ListEnabledByEvent(ctx context.Context, eventName string) ([]domain.Rule, error)
	Update(ctx context.Context, rule domain.Rule, expectedVersion int64) (domain.Rule, error)
	Delete(ctx context.Context, id uuid.UUID, expectedVersion int64) error
}

type DeliveryRepository interface {
	Insert(ctx context.Context, delivery domain.Delivery) (bool, error)
	Get(ctx context.Context, id uuid.UUID) (domain.Delivery, error)
	List(ctx context.Context, filter DeliveryListFilter) ([]domain.Delivery, error)
	Claim(ctx context.Context, now time.Time, limit int, lease time.Duration) ([]domain.Delivery, error)
	RecoverStale(ctx context.Context, now time.Time) (int, error)
	MarkSent(ctx context.Context, id uuid.UUID, now time.Time) error
	MarkFailure(ctx context.Context, id uuid.UUID, now time.Time, nextAttemptAt time.Time, terminal bool, lastError string) error
	Release(ctx context.Context, id uuid.UUID, now time.Time) error
	Retry(ctx context.Context, id uuid.UUID, now time.Time, maxAttempts int) (domain.Delivery, error)
	Purge(ctx context.Context, olderThan time.Time, limit int) (int, error)
}

type Store interface {
	Templates() TemplateRepository
	Rules() RuleRepository
	Deliveries() DeliveryRepository
	InTx(ctx context.Context, fn func(context.Context, Store) error) error
}

type Message struct {
	From      domain.Address
	To        domain.Address
	ReplyTo   *domain.Address
	Subject   string
	Text      string
	HTML      string
	Date      time.Time
	MessageID string
}

type Sender interface {
	Send(ctx context.Context, message Message) error
}
