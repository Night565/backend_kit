package application

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/Night565/backend_kit/core/clock"
	"github.com/Night565/backend_kit/core/logger"
	"github.com/Night565/backend_kit/modules/notifications/internal/application/ports"
	"github.com/Night565/backend_kit/modules/notifications/internal/domain"
)

const (
	DefaultPollInterval = 5 * time.Second
	DefaultBatchSize    = 20
	DefaultLease        = 2 * time.Minute
	DefaultBackoffBase  = 30 * time.Second
	DefaultBackoffMax   = 6 * time.Hour
)

type WorkerConfig struct {
	Store        ports.Store
	Sender       ports.Sender
	Clock        clock.Clock
	Logger       *slog.Logger
	From         domain.Address
	PollInterval time.Duration
	BatchSize    int
	MaxAttempts  int
	Lease        time.Duration
	BackoffBase  time.Duration
	BackoffMax   time.Duration
}

type ProcessResult struct {
	Claimed  int
	Sent     int
	Retried  int
	Failed   int
	Released int
}

type Worker struct {
	store        ports.Store
	sender       ports.Sender
	clock        clock.Clock
	log          *slog.Logger
	from         domain.Address
	pollInterval time.Duration
	batchSize    int
	lease        time.Duration
	backoffBase  time.Duration
	backoffMax   time.Duration
}

func NewWorker(cfg WorkerConfig) (*Worker, error) {
	if cfg.Store == nil {
		return nil, fmt.Errorf("notifications: worker store is required")
	}
	if cfg.Sender == nil {
		return nil, fmt.Errorf("notifications: worker sender is required")
	}
	if cfg.Clock == nil {
		cfg.Clock = clock.New()
	}
	if cfg.Logger == nil {
		cfg.Logger = logger.Nop()
	}
	if !cfg.From.Valid() {
		return nil, fmt.Errorf("notifications: worker from address is invalid")
	}
	if cfg.PollInterval < 0 {
		return nil, fmt.Errorf("notifications: poll interval must not be negative")
	}
	if cfg.PollInterval == 0 {
		cfg.PollInterval = DefaultPollInterval
	}
	if cfg.BatchSize < 0 {
		return nil, fmt.Errorf("notifications: batch size must not be negative")
	}
	if cfg.BatchSize == 0 {
		cfg.BatchSize = DefaultBatchSize
	}
	if cfg.MaxAttempts < 0 {
		return nil, fmt.Errorf("notifications: max attempts must not be negative")
	}
	if cfg.Lease < 0 {
		return nil, fmt.Errorf("notifications: lease must not be negative")
	}
	if cfg.Lease == 0 {
		cfg.Lease = DefaultLease
	}
	if cfg.BackoffBase < 0 || cfg.BackoffMax < 0 {
		return nil, fmt.Errorf("notifications: backoff must not be negative")
	}
	if cfg.BackoffBase == 0 {
		cfg.BackoffBase = DefaultBackoffBase
	}
	if cfg.BackoffMax == 0 {
		cfg.BackoffMax = DefaultBackoffMax
	}
	if cfg.BackoffMax < cfg.BackoffBase {
		return nil, fmt.Errorf("notifications: max backoff must not be less than base")
	}

	return &Worker{
		store:        cfg.Store,
		sender:       cfg.Sender,
		clock:        cfg.Clock,
		log:          cfg.Logger,
		from:         cfg.From,
		pollInterval: cfg.PollInterval,
		batchSize:    cfg.BatchSize,
		lease:        cfg.Lease,
		backoffBase:  cfg.BackoffBase,
		backoffMax:   cfg.BackoffMax,
	}, nil
}

func (w *Worker) Run(ctx context.Context) {
	ticker := time.NewTicker(w.pollInterval)
	defer ticker.Stop()

	for {
		if _, err := w.ProcessOnce(ctx); err != nil && ctx.Err() == nil {
			w.log.Error("notifications: worker iteration failed", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (w *Worker) ProcessOnce(ctx context.Context) (ProcessResult, error) {
	now := w.clock.Now()

	if recovered, err := w.store.Deliveries().RecoverStale(ctx, now); err != nil {
		w.log.Error("notifications: recover stale deliveries failed", "error", err)
	} else if recovered > 0 {
		w.log.Warn("notifications: recovered stale deliveries", "count", recovered)
	}

	deliveries, err := w.store.Deliveries().Claim(ctx, now, w.batchSize, w.lease)
	if err != nil {
		return ProcessResult{}, fmt.Errorf("notifications: claim deliveries: %w", err)
	}

	result := ProcessResult{Claimed: len(deliveries)}
	for _, delivery := range deliveries {
		if ctx.Err() != nil {
			w.release(ctx, delivery, &result)
			continue
		}

		now := w.clock.Now()
		message := w.message(delivery, now)
		if err := w.sender.Send(ctx, message); err != nil {
			if ctx.Err() != nil {
				w.release(ctx, delivery, &result)
				continue
			}
			w.fail(ctx, delivery, err, now, &result)
			continue
		}

		if err := w.store.Deliveries().MarkSent(context.WithoutCancel(ctx), delivery.ID, now); err != nil {
			w.log.Error("notifications: mark delivery sent failed",
				"delivery_id", delivery.ID.String(),
				"error", err,
			)
			continue
		}
		result.Sent++
		w.log.Info("notifications: delivery sent",
			"delivery_id", delivery.ID.String(),
			"rule_id", ruleID(delivery),
			"attempt", delivery.Attempts,
		)
	}
	return result, nil
}

func (w *Worker) release(ctx context.Context, delivery domain.Delivery, result *ProcessResult) {
	if err := w.store.Deliveries().Release(context.WithoutCancel(ctx), delivery.ID, w.clock.Now()); err != nil {
		w.log.Error("notifications: release delivery failed",
			"delivery_id", delivery.ID.String(),
			"error", err,
		)
		return
	}
	result.Released++
}

func (w *Worker) fail(ctx context.Context, delivery domain.Delivery, cause error, now time.Time, result *ProcessResult) {
	terminal := delivery.Attempts >= delivery.MaxAttempts
	nextAttemptAt := now.Add(domain.Backoff(delivery.Attempts, w.backoffBase, w.backoffMax))
	if terminal {
		nextAttemptAt = now
	}

	if err := w.store.Deliveries().MarkFailure(context.WithoutCancel(ctx), delivery.ID, now, nextAttemptAt, terminal, domain.TruncateError(cause)); err != nil {
		w.log.Error("notifications: mark delivery failure failed",
			"delivery_id", delivery.ID.String(),
			"error", err,
		)
		return
	}

	if terminal {
		result.Failed++
		w.log.Warn("notifications: delivery failed permanently",
			"delivery_id", delivery.ID.String(),
			"rule_id", ruleID(delivery),
			"attempt", delivery.Attempts,
		)
		return
	}

	result.Retried++
	w.log.Warn("notifications: delivery scheduled for retry",
		"delivery_id", delivery.ID.String(),
		"rule_id", ruleID(delivery),
		"attempt", delivery.Attempts,
		"next_attempt_at", nextAttemptAt,
	)
}

func (w *Worker) message(delivery domain.Delivery, now time.Time) ports.Message {
	var replyTo *domain.Address
	if delivery.ReplyTo != "" {
		if address, err := domain.ParseAddress(delivery.ReplyTo); err == nil {
			replyTo = &address
		}
	}

	return ports.Message{
		From:      w.from,
		To:        domain.Address{Email: delivery.Recipient, Name: delivery.RecipientName},
		ReplyTo:   replyTo,
		Subject:   delivery.Subject,
		Text:      delivery.BodyText,
		HTML:      delivery.BodyHTML,
		Date:      now,
		MessageID: messageID(delivery.ID.String(), w.from.Email),
	}
}

func messageID(id, from string) string {
	domainPart := "localhost"
	if _, after, ok := strings.Cut(from, "@"); ok && after != "" {
		domainPart = after
	}
	return "<" + id + "@" + domainPart + ">"
}

func ruleID(delivery domain.Delivery) string {
	if delivery.RuleID == nil {
		return ""
	}
	return delivery.RuleID.String()
}
