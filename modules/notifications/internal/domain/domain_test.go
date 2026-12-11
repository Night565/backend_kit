package domain

import (
	stderrors "errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestNormalizeTemplateAndRender(t *testing.T) {
	template, err := NormalizeTemplate(Template{
		Key:      " Forms.Contact ",
		Name:     " Contact ",
		Subject:  "New: {{ .data.email }}",
		TextBody: "Email: {{ .data.email }}\nName: {{ .data.name }}",
		HTMLBody: "<p>{{ .data.name }}</p>",
	})
	if err != nil {
		t.Fatalf("NormalizeTemplate() error = %v", err)
	}
	if template.Key != "forms.contact" || template.Name != "Contact" {
		t.Fatalf("template = %+v", template)
	}

	compiled, err := CompileTemplate(template)
	if err != nil {
		t.Fatalf("CompileTemplate() error = %v", err)
	}

	rendered, err := compiled.Render(map[string]any{
		"data": map[string]any{
			"email": "alice@example.com",
			"name":  "<Alice>",
		},
	})
	if err != nil {
		t.Fatalf("Render() error = %v", err)
	}
	if rendered.Subject != "New: alice@example.com" {
		t.Fatalf("subject = %q", rendered.Subject)
	}
	if !strings.Contains(rendered.Text, "alice@example.com") {
		t.Fatalf("text = %q", rendered.Text)
	}
	if !strings.Contains(rendered.HTML, "&lt;Alice&gt;") {
		t.Fatalf("html was not escaped: %q", rendered.HTML)
	}
}

func TestNormalizeTemplateRejectsInvalidInput(t *testing.T) {
	tests := []struct {
		name     string
		template Template
		field    string
	}{
		{
			name:     "key",
			template: Template{Key: "Bad Key", Name: "Name", Subject: "Subject", TextBody: "Body"},
			field:    "key",
		},
		{
			name:     "name",
			template: Template{Key: "key", Subject: "Subject", TextBody: "Body"},
			field:    "name",
		},
		{
			name:     "subject",
			template: Template{Key: "key", Name: "Name", TextBody: "Body"},
			field:    "subject",
		},
		{
			name:     "text",
			template: Template{Key: "key", Name: "Name", Subject: "Subject"},
			field:    "text_body",
		},
		{
			name:     "template",
			template: Template{Key: "key", Name: "Name", Subject: "Subject", TextBody: "{{"},
			field:    "text_body",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := NormalizeTemplate(test.template)
			var fieldErr *FieldError
			if !stderrors.As(err, &fieldErr) || fieldErr.Field != test.field {
				t.Fatalf("error = %v, want field %q", err, test.field)
			}
		})
	}
}

func TestRenderSanitizesSubject(t *testing.T) {
	template, err := NormalizeTemplate(Template{
		Key:      "key",
		Name:     "Name",
		Subject:  "Hello\n{{ .name }}\r\n",
		TextBody: "Body",
	})
	if err != nil {
		t.Fatalf("NormalizeTemplate() error = %v", err)
	}
	compiled, err := CompileTemplate(template)
	if err != nil {
		t.Fatalf("CompileTemplate() error = %v", err)
	}
	rendered, err := compiled.Render(map[string]any{"name": "Alice\nBcc: evil@example.com"})
	if err != nil {
		t.Fatalf("Render() error = %v", err)
	}
	if strings.ContainsAny(rendered.Subject, "\r\n") {
		t.Fatalf("subject contains a line break: %q", rendered.Subject)
	}
	if rendered.Subject != "Hello Alice Bcc: evil@example.com" {
		t.Fatalf("subject = %q", rendered.Subject)
	}
}

func TestRenderNotificationMeta(t *testing.T) {
	template, err := NormalizeTemplate(Template{
		Key:      "key",
		Name:     "Name",
		Subject:  "Subject",
		TextBody: "{{ ._notification.event_name }}",
	})
	if err != nil {
		t.Fatalf("NormalizeTemplate() error = %v", err)
	}
	compiled, err := CompileTemplate(template)
	if err != nil {
		t.Fatalf("CompileTemplate() error = %v", err)
	}
	rendered, err := compiled.Render(map[string]any{
		"_notification": map[string]any{"event_name": "forms.submission.created"},
	})
	if err != nil {
		t.Fatalf("Render() error = %v", err)
	}
	if rendered.Text != "forms.submission.created" {
		t.Fatalf("text = %q", rendered.Text)
	}
}

func TestNormalizeRule(t *testing.T) {
	rule, err := NormalizeRule(Rule{
		Name:        " Contact ",
		EventName:   "forms.submission.created",
		TemplateKey: "Forms.Contact",
		Recipients: Recipients{
			Static:     []string{"Ops <ops@example.com>", "ops@example.com"},
			EventPaths: []string{"data.email", "data.email"},
		},
		ReplyToPath: "data.email",
	})
	if err != nil {
		t.Fatalf("NormalizeRule() error = %v", err)
	}
	if rule.Name != "Contact" || rule.TemplateKey != "forms.contact" {
		t.Fatalf("rule = %+v", rule)
	}
	if len(rule.Recipients.Static) != 1 || len(rule.Recipients.EventPaths) != 1 {
		t.Fatalf("recipients = %+v", rule.Recipients)
	}
	if rule.Recipients.Static[0] != `"Ops" <ops@example.com>` {
		t.Fatalf("static = %q", rule.Recipients.Static[0])
	}
}

func TestNormalizeRuleRejectsInvalidInput(t *testing.T) {
	tests := []struct {
		name string
		rule Rule
	}{
		{name: "event", rule: Rule{Name: "Name", EventName: "Forms", TemplateKey: "key", Recipients: Recipients{Static: []string{"a@example.com"}}}},
		{name: "recipients", rule: Rule{Name: "Name", EventName: "forms.submission.created", TemplateKey: "key"}},
		{name: "path", rule: Rule{Name: "Name", EventName: "forms.submission.created", TemplateKey: "key", Recipients: Recipients{EventPaths: []string{"data..email"}}}},
		{name: "reply", rule: Rule{Name: "Name", EventName: "forms.submission.created", TemplateKey: "key", Recipients: Recipients{Static: []string{"a@example.com"}}, ReplyToPath: "data..email"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := NormalizeRule(test.rule); err == nil {
				t.Fatal("expected a validation error")
			}
		})
	}
}

func TestLookupPath(t *testing.T) {
	data := map[string]any{
		"data": map[string]any{
			"email": "alice@example.com",
			"items": []any{map[string]any{"value": "one"}, map[string]any{"value": "two"}},
			"tags":  []any{"a", "b"},
		},
	}
	if value, ok := LookupPath(data, "data.items.1.value"); !ok || value != "two" {
		t.Fatalf("LookupPath() = %v, %v", value, ok)
	}
	if values := StringsAtPath(data, "data.tags"); len(values) != 2 || values[1] != "b" {
		t.Fatalf("StringsAtPath() = %v", values)
	}
	if _, ok := LookupPath(data, "data.missing"); ok {
		t.Fatal("missing path must not resolve")
	}
}

func TestBackoff(t *testing.T) {
	base := 30 * time.Second
	maximum := 5 * time.Minute
	if got := Backoff(1, base, maximum); got != base {
		t.Fatalf("Backoff(1) = %v", got)
	}
	if got := Backoff(3, base, maximum); got != 2*time.Minute {
		t.Fatalf("Backoff(3) = %v", got)
	}
	if got := Backoff(10, base, maximum); got != maximum {
		t.Fatalf("Backoff(10) = %v", got)
	}
}

func TestParseAddress(t *testing.T) {
	address, err := ParseAddress("Alice <alice@example.com>")
	if err != nil {
		t.Fatalf("ParseAddress() error = %v", err)
	}
	if address.Email != "alice@example.com" || address.Name != "Alice" {
		t.Fatalf("address = %+v", address)
	}
	if !address.Valid() {
		t.Fatal("address must be valid")
	}
	if _, err := ParseAddress("bad\naddress"); err == nil {
		t.Fatal("address with line break must fail")
	}
	if (Address{Email: "alice@example.com", Name: "Alice\r\nBcc: evil@example.com"}).Valid() {
		t.Fatal("address with a line break in the name must fail")
	}
}

func TestValidateDelivery(t *testing.T) {
	now := time.Now().UTC()
	delivery := Delivery{
		ID:              uuid.New(),
		RuleName:        "rule",
		EventName:       "forms.submission.created",
		TemplateKey:     "key",
		TemplateVersion: 1,
		Recipient:       "alice@example.com",
		Subject:         "Subject",
		BodyText:        "Body",
		Status:          DeliveryPending,
		MaxAttempts:     3,
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	if err := ValidateDelivery(delivery); err != nil {
		t.Fatalf("ValidateDelivery() error = %v", err)
	}
	delivery.Subject = "bad\nsubject"
	if err := ValidateDelivery(delivery); err == nil {
		t.Fatal("expected an error")
	}
}
