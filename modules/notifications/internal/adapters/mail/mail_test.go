package mail

import (
	"bytes"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"strings"
	"testing"
	"time"

	"github.com/Night565/backend_kit/modules/notifications/internal/application/ports"
	"github.com/Night565/backend_kit/modules/notifications/internal/domain"
)

func TestBuildPlainMessage(t *testing.T) {
	payload, err := Build(ports.Message{
		From:      domain.Address{Email: "no-reply@example.com", Name: "Studio"},
		To:        domain.Address{Email: "alice@example.com", Name: "Alice"},
		ReplyTo:   &domain.Address{Email: "support@example.com"},
		Subject:   "Привет, Alice",
		Text:      "Line one\nLine two",
		Date:      time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC),
		MessageID: "<id@example.com>",
	})
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}

	message, err := mail.ReadMessage(bytes.NewReader(payload))
	if err != nil {
		t.Fatalf("ReadMessage() error = %v", err)
	}
	if got := message.Header.Get("From"); !strings.Contains(got, "no-reply@example.com") {
		t.Fatalf("From = %q", got)
	}
	replyTo, err := mail.ParseAddress(message.Header.Get("Reply-To"))
	if err != nil || replyTo.Address != "support@example.com" {
		t.Fatalf("Reply-To = %q, err = %v", message.Header.Get("Reply-To"), err)
	}
	decoded, err := new(mime.WordDecoder).DecodeHeader(message.Header.Get("Subject"))
	if err != nil {
		t.Fatalf("DecodeHeader() error = %v", err)
	}
	if decoded != "Привет, Alice" {
		t.Fatalf("Subject = %q", decoded)
	}

	body, err := io.ReadAll(quotedprintable.NewReader(message.Body))
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	if string(body) != "Line one\r\nLine two" {
		t.Fatalf("body = %q", body)
	}
}

func TestBuildMultipartMessage(t *testing.T) {
	payload, err := Build(ports.Message{
		From:      domain.Address{Email: "no-reply@example.com"},
		To:        domain.Address{Email: "alice@example.com"},
		Subject:   "Subject",
		Text:      "Plain",
		HTML:      "<p>HTML</p>",
		Date:      time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC),
		MessageID: "<id@example.com>",
	})
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}

	message, err := mail.ReadMessage(bytes.NewReader(payload))
	if err != nil {
		t.Fatalf("ReadMessage() error = %v", err)
	}
	mediaType, params, err := mime.ParseMediaType(message.Header.Get("Content-Type"))
	if err != nil {
		t.Fatalf("ParseMediaType() error = %v", err)
	}
	if mediaType != "multipart/alternative" {
		t.Fatalf("media type = %q", mediaType)
	}

	reader := multipart.NewReader(message.Body, params["boundary"])
	text, err := reader.NextPart()
	if err != nil {
		t.Fatalf("NextPart() text error = %v", err)
	}
	textBody, err := io.ReadAll(quotedprintable.NewReader(text))
	if err != nil {
		t.Fatalf("read text part: %v", err)
	}
	if string(textBody) != "Plain" {
		t.Fatalf("text = %q", textBody)
	}

	html, err := reader.NextPart()
	if err != nil {
		t.Fatalf("NextPart() html error = %v", err)
	}
	htmlBody, err := io.ReadAll(quotedprintable.NewReader(html))
	if err != nil {
		t.Fatalf("read html part: %v", err)
	}
	if string(htmlBody) != "<p>HTML</p>" {
		t.Fatalf("html = %q", htmlBody)
	}
}

func TestBuildRejectsHeaderInjection(t *testing.T) {
	_, err := Build(ports.Message{
		From:      domain.Address{Email: "no-reply@example.com"},
		To:        domain.Address{Email: "alice@example.com"},
		Subject:   "Hello\r\nBcc: evil@example.com",
		Text:      "Body",
		Date:      time.Now(),
		MessageID: "<id@example.com>",
	})
	if err == nil {
		t.Fatal("expected an error")
	}
}

func TestNewSMTPConfig(t *testing.T) {
	if _, err := New(Config{Host: "localhost"}); err != nil {
		t.Fatalf("New() error = %v", err)
	}
	if _, err := New(Config{}); err == nil {
		t.Fatal("host is required")
	}
	if _, err := New(Config{Host: "localhost", Username: "user", Password: "pass", TLS: TLSNone}); err == nil {
		t.Fatal("authentication without TLS must fail")
	}
	if _, err := New(Config{Host: "localhost", TLS: "bad"}); err == nil {
		t.Fatal("invalid tls mode must fail")
	}
}
