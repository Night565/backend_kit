package mail

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"mime/quotedprintable"
	"net"
	"net/smtp"
	"strings"
	"time"

	"github.com/Night565/backend_kit/modules/notifications/internal/application/ports"
)

const (
	TLSNone     = "none"
	TLSStartTLS = "starttls"
	TLSImplicit = "tls"

	DefaultPort    = 587
	DefaultTimeout = 10 * time.Second
	DefaultHello   = "localhost"
)

type Config struct {
	Host     string
	Port     int
	TLS      string
	Username string
	Password string
	Hello    string
	Timeout  time.Duration
}

type Sender struct {
	cfg  Config
	addr string
}

func New(cfg Config) (*Sender, error) {
	cfg.Host = strings.TrimSpace(cfg.Host)
	if cfg.Host == "" {
		return nil, fmt.Errorf("mail: host is required")
	}
	if cfg.Port < 0 || cfg.Port > 65535 {
		return nil, fmt.Errorf("mail: port is invalid")
	}
	if cfg.Port == 0 {
		cfg.Port = DefaultPort
	}
	cfg.TLS = strings.ToLower(strings.TrimSpace(cfg.TLS))
	if cfg.TLS == "" {
		cfg.TLS = TLSStartTLS
	}
	switch cfg.TLS {
	case TLSNone, TLSStartTLS, TLSImplicit:
	default:
		return nil, fmt.Errorf("mail: tls mode is invalid")
	}
	cfg.Username = strings.TrimSpace(cfg.Username)
	if cfg.Username != "" && cfg.Password == "" {
		return nil, fmt.Errorf("mail: password is required when username is set")
	}
	if cfg.Password != "" && cfg.Username == "" {
		return nil, fmt.Errorf("mail: username is required when password is set")
	}
	if cfg.Username != "" && cfg.TLS == TLSNone {
		return nil, fmt.Errorf("mail: authentication requires TLS")
	}
	cfg.Hello = strings.TrimSpace(cfg.Hello)
	if cfg.Hello == "" {
		cfg.Hello = DefaultHello
	}
	if cfg.Timeout < 0 {
		return nil, fmt.Errorf("mail: timeout must not be negative")
	}
	if cfg.Timeout == 0 {
		cfg.Timeout = DefaultTimeout
	}

	return &Sender{
		cfg:  cfg,
		addr: net.JoinHostPort(cfg.Host, fmt.Sprintf("%d", cfg.Port)),
	}, nil
}

func (s *Sender) Send(ctx context.Context, message ports.Message) error {
	payload, err := Build(message)
	if err != nil {
		return err
	}

	deadline := time.Now().Add(s.cfg.Timeout)
	if ctxDeadline, ok := ctx.Deadline(); ok && ctxDeadline.Before(deadline) {
		deadline = ctxDeadline
	}

	conn, err := s.dial(ctx, deadline)
	if err != nil {
		return fmt.Errorf("mail: dial: %w", err)
	}
	defer func() { _ = conn.Close() }()

	if err := conn.SetDeadline(deadline); err != nil {
		return fmt.Errorf("mail: set deadline: %w", err)
	}
	stop := context.AfterFunc(ctx, func() {
		_ = conn.SetDeadline(time.Now())
	})
	defer stop()

	client, err := smtp.NewClient(conn, s.cfg.Host)
	if err != nil {
		return fmt.Errorf("mail: create smtp client: %w", err)
	}
	defer func() { _ = client.Close() }()

	if err := client.Hello(s.cfg.Hello); err != nil {
		return fmt.Errorf("mail: hello: %w", err)
	}
	if s.cfg.TLS == TLSStartTLS {
		if err := client.StartTLS(&tls.Config{
			ServerName: s.cfg.Host,
			MinVersion: tls.VersionTLS12,
		}); err != nil {
			return fmt.Errorf("mail: starttls: %w", err)
		}
	}
	if s.cfg.Username != "" {
		if err := client.Auth(smtp.PlainAuth("", s.cfg.Username, s.cfg.Password, s.cfg.Host)); err != nil {
			return fmt.Errorf("mail: auth: %w", err)
		}
	}
	if err := client.Mail(message.From.Email); err != nil {
		return fmt.Errorf("mail: mail from: %w", err)
	}
	if err := client.Rcpt(message.To.Email); err != nil {
		return fmt.Errorf("mail: rcpt to: %w", err)
	}

	writer, err := client.Data()
	if err != nil {
		return fmt.Errorf("mail: data: %w", err)
	}
	if _, err := writer.Write(payload); err != nil {
		_ = writer.Close()
		return fmt.Errorf("mail: write message: %w", err)
	}
	if err := writer.Close(); err != nil {
		return fmt.Errorf("mail: close message: %w", err)
	}

	_ = client.Quit()
	return nil
}

func (s *Sender) dial(ctx context.Context, deadline time.Time) (net.Conn, error) {
	if s.cfg.TLS == TLSImplicit {
		dialer := &tls.Dialer{
			NetDialer: &net.Dialer{Deadline: deadline},
			Config: &tls.Config{
				ServerName: s.cfg.Host,
				MinVersion: tls.VersionTLS12,
			},
		}
		return dialer.DialContext(ctx, "tcp", s.addr)
	}

	dialer := &net.Dialer{Deadline: deadline}
	return dialer.DialContext(ctx, "tcp", s.addr)
}

func writeQuotedPrintable(writer io.Writer, value string) error {
	qp := quotedprintable.NewWriter(writer)
	if _, err := qp.Write([]byte(normalizeBody(value))); err != nil {
		_ = qp.Close()
		return fmt.Errorf("mail: encode body: %w", err)
	}
	if err := qp.Close(); err != nil {
		return fmt.Errorf("mail: close body encoding: %w", err)
	}
	return nil
}

func normalizeBody(value string) string {
	value = strings.ReplaceAll(value, "\r\n", "\n")
	value = strings.ReplaceAll(value, "\r", "\n")
	return strings.ReplaceAll(value, "\n", "\r\n")
}

var _ ports.Sender = (*Sender)(nil)
