package notifications

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/Night565/backend_kit/core/clock"
	"github.com/Night565/backend_kit/core/events"
	"github.com/Night565/backend_kit/core/logger"
	"github.com/Night565/backend_kit/modules/notifications/internal/adapters/audit"
	"github.com/Night565/backend_kit/modules/notifications/internal/adapters/httpapi"
	mailadapter "github.com/Night565/backend_kit/modules/notifications/internal/adapters/mail"
	"github.com/Night565/backend_kit/modules/notifications/internal/adapters/postgres"
	"github.com/Night565/backend_kit/modules/notifications/internal/application"
	"github.com/Night565/backend_kit/modules/notifications/internal/application/ports"
	"github.com/Night565/backend_kit/modules/notifications/internal/domain"
)

type Module struct {
	service         *application.Service
	worker          *application.Worker
	cleaner         *application.Cleaner
	handler         *httpapi.Handler
	sender          ports.Sender
	from            domain.Address
	clock           clock.Clock
	unsubs          []func()
	workerEnabled   bool
	shutdownTimeout time.Duration

	mu      sync.Mutex
	started bool
	closed  bool
	cancel  context.CancelFunc
	wg      sync.WaitGroup
}

func New(cfg Config) (*Module, error) {
	if cfg.DB == nil {
		return nil, fmt.Errorf("notifications: database pool is required")
	}
	if cfg.Access == nil {
		return nil, fmt.Errorf("notifications: authorizer is required")
	}
	if cfg.Logger == nil {
		cfg.Logger = logger.Nop()
	}
	if cfg.Clock == nil {
		cfg.Clock = clock.New()
	}
	if err := normalizeConfig(&cfg); err != nil {
		return nil, err
	}

	from, err := domain.ParseAddress(cfg.From)
	if err != nil {
		return nil, fmt.Errorf("notifications: invalid from address: %w", err)
	}
	if cfg.FromName != "" {
		name := strings.TrimSpace(cfg.FromName)
		if name == "" || strings.ContainsAny(name, "\r\n") {
			return nil, fmt.Errorf("notifications: from name is invalid")
		}
		from.Name = name
	}

	sender, err := newSender(cfg)
	if err != nil {
		return nil, err
	}

	store, err := postgres.NewStore(cfg.DB)
	if err != nil {
		return nil, fmt.Errorf("notifications: %w", err)
	}

	auditor := ports.Auditor(audit.New(cfg.Logger))
	if cfg.Auditor != nil {
		auditor = publicAuditor{auditor: cfg.Auditor}
	}

	service, err := application.New(application.Config{
		Store:            store,
		Clock:            cfg.Clock,
		Logger:           cfg.Logger,
		Auditor:          auditor,
		MaxTemplateBytes: cfg.MaxTemplateBytes,
		MaxMessageBytes:  cfg.MaxMessageBytes,
		MaxDataBytes:     cfg.MaxDataBytes,
		MaxRecipients:    cfg.MaxRecipients,
		MaxAttempts:      cfg.Worker.MaxAttempts,
	})
	if err != nil {
		return nil, fmt.Errorf("notifications: %w", err)
	}

	cleaner, err := application.NewCleaner(application.CleanupConfig{
		Store:     store,
		Clock:     cfg.Clock,
		Logger:    cfg.Logger,
		Retention: cfg.Retention,
	})
	if err != nil {
		return nil, fmt.Errorf("notifications: %w", err)
	}

	worker, err := application.NewWorker(application.WorkerConfig{
		Store:        store,
		Sender:       sender,
		Clock:        cfg.Clock,
		Logger:       cfg.Logger,
		From:         from,
		PollInterval: cfg.Worker.PollInterval,
		BatchSize:    cfg.Worker.BatchSize,
		MaxAttempts:  cfg.Worker.MaxAttempts,
		Lease:        cfg.Worker.Lease,
		BackoffBase:  cfg.Worker.BackoffBase,
		BackoffMax:   cfg.Worker.BackoffMax,
	})
	if err != nil {
		return nil, fmt.Errorf("notifications: %w", err)
	}

	handler, err := httpapi.New(httpapi.Config{
		Service: service,
		Access:  cfg.Access,
		CSRF: httpapi.CSRFConfig{
			Disable:    cfg.CSRF.Disable,
			CookieName: cfg.CSRF.CookieName,
			HeaderName: cfg.CSRF.HeaderName,
			Domain:     cfg.CSRF.Domain,
			Secure:     cfg.CSRF.Secure,
			MaxAge:     cfg.CSRF.MaxAge,
		},
		MaxBodyBytes: cfg.MaxBodyBytes,
	})
	if err != nil {
		return nil, fmt.Errorf("notifications: %w", err)
	}

	module := &Module{
		service:         service,
		worker:          worker,
		cleaner:         cleaner,
		handler:         handler,
		sender:          sender,
		from:            from,
		clock:           cfg.Clock,
		workerEnabled:   !cfg.Worker.Disable,
		shutdownTimeout: cfg.Worker.ShutdownTimeout,
	}

	if err := module.subscribe(cfg); err != nil {
		return nil, err
	}
	return module, nil
}

func (m *Module) Handler() http.Handler {
	return m.handler
}

func (m *Module) Start(ctx context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.closed {
		return fmt.Errorf("notifications: module is closed")
	}
	if m.started {
		return nil
	}
	m.started = true
	if !m.workerEnabled {
		return nil
	}

	workerCtx, cancel := context.WithCancel(ctx)
	m.cancel = cancel
	m.wg.Add(1)
	go func() {
		defer m.wg.Done()
		m.worker.Run(workerCtx)
	}()
	return nil
}

func (m *Module) Close() error {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return nil
	}
	m.closed = true
	cancel := m.cancel
	unsubs := m.unsubs
	timeout := m.shutdownTimeout
	m.mu.Unlock()

	if cancel != nil {
		cancel()
	}

	done := make(chan struct{})
	go func() {
		m.wg.Wait()
		close(done)
	}()

	var err error
	select {
	case <-done:
	case <-time.After(timeout):
		err = fmt.Errorf("notifications: close timed out")
	}

	for _, unsubscribe := range unsubs {
		unsubscribe()
	}
	return err
}

func (m *Module) Enqueue(ctx context.Context, req EnqueueRequest) ([]uuid.UUID, error) {
	recipients := make([]domain.Address, 0, len(req.To))
	for _, address := range req.To {
		recipients = append(recipients, domain.Address{Email: address.Email, Name: address.Name})
	}

	var replyTo *domain.Address
	if req.ReplyTo != nil {
		address := domain.Address{Email: req.ReplyTo.Email, Name: req.ReplyTo.Name}
		replyTo = &address
	}

	return m.service.Enqueue(ctx, application.EnqueueInput{
		TemplateKey: req.TemplateKey,
		To:          recipients,
		ReplyTo:     replyTo,
		Data:        req.Data,
		EventName:   req.EventName,
		DedupeKey:   req.DedupeKey,
	})
}

func (m *Module) SendDirect(ctx context.Context, req EnqueueRequest) error {
	recipients := make([]domain.Address, 0, len(req.To))
	for _, address := range req.To {
		recipients = append(recipients, domain.Address{Email: address.Email, Name: address.Name})
	}

	var replyTo *domain.Address
	if req.ReplyTo != nil {
		address := domain.Address{Email: req.ReplyTo.Email, Name: req.ReplyTo.Name}
		replyTo = &address
	}

	messages, err := m.service.RenderDirect(ctx, application.EnqueueInput{
		TemplateKey: req.TemplateKey,
		To:          recipients,
		ReplyTo:     replyTo,
		Data:        req.Data,
		EventName:   req.EventName,
	})
	if err != nil {
		return err
	}

	for _, message := range messages {
		id, err := uuid.NewV7()
		if err != nil {
			return err
		}
		if err := m.sender.Send(ctx, ports.Message{
			From:      m.from,
			To:        message.To,
			ReplyTo:   message.ReplyTo,
			Subject:   message.Subject,
			Text:      message.Text,
			HTML:      message.HTML,
			Date:      m.clock.Now(),
			MessageID: directMessageID(id.String(), m.from.Email),
		}); err != nil {
			return err
		}
	}
	return nil
}

func directMessageID(id, from string) string {
	domainPart := "localhost"
	if _, after, ok := strings.Cut(from, "@"); ok && after != "" {
		domainPart = after
	}
	return "<" + id + "@" + domainPart + ">"
}

func (m *Module) HandleEvent(ctx context.Context, event events.Event) error {
	return m.service.HandleEvent(ctx, event)
}

func (m *Module) ProcessOnce(ctx context.Context) (ProcessResult, error) {
	result, err := m.worker.ProcessOnce(ctx)
	if err != nil {
		return ProcessResult{}, err
	}
	return ProcessResult{
		Claimed:  result.Claimed,
		Sent:     result.Sent,
		Retried:  result.Retried,
		Failed:   result.Failed,
		Released: result.Released,
	}, nil
}

func (m *Module) Cleanup(ctx context.Context, opts CleanupOptions) (CleanupResult, error) {
	result, err := m.cleaner.Run(ctx, application.CleanupOptions{
		Batch:     opts.Batch,
		Retention: opts.Retention,
	})
	if err != nil {
		return CleanupResult{}, err
	}
	return CleanupResult{Deliveries: result.Deliveries}, nil
}

func (m *Module) subscribe(cfg Config) error {
	if len(cfg.Events) == 0 {
		return nil
	}
	if cfg.Bus == nil {
		return fmt.Errorf("notifications: event bus is required when events are configured")
	}

	for _, raw := range cfg.Events {
		name := strings.TrimSpace(raw)
		if name == "" {
			m.unsubscribeAll()
			return fmt.Errorf("notifications: event name must not be empty")
		}
		unsubscribe, err := cfg.Bus.Subscribe(name, m.service.HandleEvent)
		if err != nil {
			m.unsubscribeAll()
			return fmt.Errorf("notifications: subscribe to %q: %w", name, err)
		}
		m.unsubs = append(m.unsubs, unsubscribe)
	}
	return nil
}

func (m *Module) unsubscribeAll() {
	for _, unsubscribe := range m.unsubs {
		unsubscribe()
	}
	m.unsubs = nil
}

func normalizeConfig(cfg *Config) error {
	if cfg.MaxBodyBytes < 0 {
		return fmt.Errorf("notifications: max body bytes must not be negative")
	}
	if cfg.MaxBodyBytes == 0 {
		cfg.MaxBodyBytes = DefaultMaxBodyBytes
	}
	if cfg.MaxTemplateBytes < 0 {
		return fmt.Errorf("notifications: max template bytes must not be negative")
	}
	if cfg.MaxTemplateBytes == 0 {
		cfg.MaxTemplateBytes = DefaultMaxTemplateBytes
	}
	if cfg.MaxMessageBytes < 0 {
		return fmt.Errorf("notifications: max message bytes must not be negative")
	}
	if cfg.MaxMessageBytes == 0 {
		cfg.MaxMessageBytes = DefaultMaxMessageBytes
	}
	if cfg.MaxDataBytes < 0 {
		return fmt.Errorf("notifications: max data bytes must not be negative")
	}
	if cfg.MaxDataBytes == 0 {
		cfg.MaxDataBytes = DefaultMaxDataBytes
	}
	if cfg.MaxRecipients < 0 {
		return fmt.Errorf("notifications: max recipients must not be negative")
	}
	if cfg.MaxRecipients == 0 {
		cfg.MaxRecipients = DefaultMaxRecipients
	}
	if cfg.MaxAttempts < 0 {
		return fmt.Errorf("notifications: max attempts must not be negative")
	}
	if cfg.MaxAttempts == 0 {
		cfg.MaxAttempts = DefaultMaxAttempts
	}
	if cfg.Retention < 0 {
		return fmt.Errorf("notifications: retention must not be negative")
	}
	if cfg.Retention == 0 {
		cfg.Retention = DefaultRetention
	}
	if cfg.Worker.MaxAttempts == 0 {
		cfg.Worker.MaxAttempts = cfg.MaxAttempts
	}
	if cfg.Worker.MaxAttempts < 0 {
		return fmt.Errorf("notifications: worker max attempts must not be negative")
	}
	if cfg.Worker.PollInterval == 0 {
		cfg.Worker.PollInterval = DefaultPollInterval
	}
	if cfg.Worker.BatchSize == 0 {
		cfg.Worker.BatchSize = DefaultBatchSize
	}
	if cfg.Worker.Lease == 0 {
		cfg.Worker.Lease = DefaultLease
	}
	if cfg.Worker.BackoffBase == 0 {
		cfg.Worker.BackoffBase = DefaultBackoffBase
	}
	if cfg.Worker.BackoffMax == 0 {
		cfg.Worker.BackoffMax = DefaultBackoffMax
	}
	if cfg.Worker.ShutdownTimeout < 0 {
		return fmt.Errorf("notifications: shutdown timeout must not be negative")
	}
	if cfg.Worker.ShutdownTimeout == 0 {
		cfg.Worker.ShutdownTimeout = DefaultShutdownTimeout
	}
	return nil
}

func newSender(cfg Config) (ports.Sender, error) {
	if cfg.Sender != nil {
		return publicSender{sender: cfg.Sender}, nil
	}
	sender, err := mailadapter.New(mailadapter.Config{
		Host:     cfg.SMTP.Host,
		Port:     cfg.SMTP.Port,
		TLS:      cfg.SMTP.TLS,
		Username: cfg.SMTP.Username,
		Password: cfg.SMTP.Password.Reveal(),
		Hello:    cfg.SMTP.Hello,
		Timeout:  cfg.SMTP.Timeout,
	})
	if err != nil {
		return nil, fmt.Errorf("notifications: %w", err)
	}
	return sender, nil
}

type publicSender struct {
	sender Sender
}

func (s publicSender) Send(ctx context.Context, message ports.Message) error {
	public := Message{
		From:      Address{Email: message.From.Email, Name: message.From.Name},
		To:        Address{Email: message.To.Email, Name: message.To.Name},
		Subject:   message.Subject,
		Text:      message.Text,
		HTML:      message.HTML,
		Date:      message.Date,
		MessageID: message.MessageID,
	}
	if message.ReplyTo != nil {
		public.ReplyTo = &Address{Email: message.ReplyTo.Email, Name: message.ReplyTo.Name}
	}
	return s.sender.Send(ctx, public)
}

type publicAuditor struct {
	auditor Auditor
}

func (a publicAuditor) Record(ctx context.Context, event ports.AuditEvent) {
	a.auditor.Record(ctx, AuditEvent{
		Action:     event.Action,
		Outcome:    event.Outcome,
		ActorID:    event.ActorID,
		TemplateID: event.TemplateID,
		RuleID:     event.RuleID,
		DeliveryID: event.DeliveryID,
		Version:    event.Version,
	})
}
