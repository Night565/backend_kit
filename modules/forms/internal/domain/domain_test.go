package domain

import (
	stderrors "errors"
	"testing"
)

func TestNormalizeSlug(t *testing.T) {
	valid := []string{"contact", "callback-form", "a1b"}
	for _, value := range valid {
		if _, err := NormalizeSlug(value); err != nil {
			t.Errorf("NormalizeSlug(%q) error = %v", value, err)
		}
	}

	invalid := []string{"", "ab", "-contact", "contact-", "contact form", "contact_form"}
	for _, value := range invalid {
		if _, err := NormalizeSlug(value); err == nil {
			t.Errorf("NormalizeSlug(%q) expected an error", value)
		}
	}

	normalized, err := NormalizeSlug(" Contact ")
	if err != nil || normalized != "contact" {
		t.Fatalf("NormalizeSlug(\" Contact \") = %q, %v", normalized, err)
	}
}

func TestNormalizeForm(t *testing.T) {
	form := Form{
		Slug:   "contact",
		Title:  "Contact",
		Status: StatusActive,
		Fields: []Field{
			{Key: "email", Type: FieldTypeEmail, Label: "Email", Required: true},
		},
		Settings: Settings{RedirectURL: "/thanks"},
	}
	normalized, err := NormalizeForm(form)
	if err != nil {
		t.Fatalf("NormalizeForm() error = %v", err)
	}
	if normalized.Slug != "contact" || normalized.Fields[0].Key != "email" {
		t.Fatalf("normalized form = %+v", normalized)
	}

	cases := []struct {
		name   string
		mutate func(*Form)
	}{
		{name: "missing title", mutate: func(f *Form) { f.Title = "" }},
		{name: "active without fields", mutate: func(f *Form) { f.Fields = nil }},
		{name: "honeypot collision", mutate: func(f *Form) { f.Settings.HoneypotField = "email" }},
		{name: "invalid redirect", mutate: func(f *Form) { f.Settings.RedirectURL = "//evil.example" }},
		{name: "invalid status", mutate: func(f *Form) { f.Status = "deleted" }},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			value := form
			test.mutate(&value)
			if _, err := NormalizeForm(value); err == nil {
				t.Fatal("expected an error")
			}
		})
	}
}

func TestNormalizeFields(t *testing.T) {
	fields := []Field{
		{
			Key:     "topic",
			Type:    FieldTypeSelect,
			Label:   "Topic",
			Options: []Option{{Value: "sales", Label: "Sales"}, {Value: "support", Label: "Support"}},
		},
		{Key: "message", Type: FieldTypeTextarea, Label: "Message", MinLength: 10, MaxLength: 500},
		{Key: "amount", Type: FieldTypeNumber, Label: "Amount", Min: floatPtr(10), Max: floatPtr(100)},
	}
	normalized, err := NormalizeFields(fields)
	if err != nil {
		t.Fatalf("NormalizeFields() error = %v", err)
	}
	if len(normalized) != len(fields) {
		t.Fatalf("fields = %d", len(normalized))
	}

	cases := []struct {
		name   string
		fields []Field
	}{
		{name: "duplicate key", fields: []Field{{Key: "name", Type: FieldTypeText, Label: "Name"}, {Key: "name", Type: FieldTypeText, Label: "Name"}}},
		{name: "bad key", fields: []Field{{Key: "Bad Key", Type: FieldTypeText, Label: "Name"}}},
		{name: "unknown type", fields: []Field{{Key: "name", Type: "json", Label: "Name"}}},
		{name: "missing options", fields: []Field{{Key: "topic", Type: FieldTypeSelect, Label: "Topic"}}},
		{name: "duplicate option", fields: []Field{{Key: "topic", Type: FieldTypeSelect, Label: "Topic", Options: []Option{{Value: "a", Label: "A"}, {Value: "a", Label: "A"}}}}},
		{name: "options on text", fields: []Field{{Key: "name", Type: FieldTypeText, Label: "Name", Options: []Option{{Value: "a", Label: "A"}}}}},
		{name: "length on select", fields: []Field{{Key: "topic", Type: FieldTypeSelect, Label: "Topic", MinLength: 1, Options: []Option{{Value: "a", Label: "A"}}}}},
		{name: "number range", fields: []Field{{Key: "amount", Type: FieldTypeNumber, Label: "Amount", Min: floatPtr(10), Max: floatPtr(5)}}},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			if _, err := NormalizeFields(test.fields); err == nil {
				t.Fatal("expected an error")
			}
		})
	}
}

func TestNormalizeSubmissionData(t *testing.T) {
	form := Form{
		Slug:   "contact",
		Title:  "Contact",
		Status: StatusActive,
		Fields: []Field{
			{Key: "name", Type: FieldTypeText, Label: "Name", Required: true, MinLength: 2, MaxLength: 10},
			{Key: "email", Type: FieldTypeEmail, Label: "Email", Required: true},
			{Key: "phone", Type: FieldTypeTel, Label: "Phone"},
			{Key: "site", Type: FieldTypeURL, Label: "Site"},
			{Key: "topic", Type: FieldTypeSelect, Label: "Topic", Options: []Option{{Value: "sales", Label: "Sales"}}},
			{Key: "services", Type: FieldTypeCheckboxGroup, Label: "Services", Options: []Option{{Value: "seo", Label: "SEO"}, {Value: "ads", Label: "Ads"}}},
			{Key: "amount", Type: FieldTypeNumber, Label: "Amount", Min: floatPtr(1), Max: floatPtr(10)},
			{Key: "date", Type: FieldTypeDate, Label: "Date"},
			{Key: "consent", Type: FieldTypeCheckbox, Label: "Consent", Required: true},
		},
		Settings: Settings{HoneypotField: "_hp"},
	}

	data := map[string]any{
		"name":     " Alice ",
		"email":    "alice@example.com",
		"phone":    "+7 (999) 123-45-67",
		"site":     "https://example.com",
		"topic":    "sales",
		"services": []any{"seo", "ads"},
		"amount":   float64(5),
		"date":     "2026-12-11",
		"consent":  true,
		"_hp":      "",
	}
	normalized, err := NormalizeSubmissionData(form, data)
	if err != nil {
		t.Fatalf("NormalizeSubmissionData() error = %v", err)
	}
	if normalized["name"] != "Alice" || normalized["amount"] != float64(5) {
		t.Fatalf("normalized data = %+v", normalized)
	}
	if _, ok := normalized["_hp"]; ok {
		t.Fatal("honeypot must not be stored")
	}

	cases := []struct {
		name string
		data map[string]any
		code string
	}{
		{name: "unknown key", data: map[string]any{"name": "Alice", "email": "a@example.com", "consent": true, "extra": "x"}, code: "unknown"},
		{name: "missing required", data: map[string]any{"name": "Alice", "consent": true}, code: "required"},
		{name: "bad email", data: map[string]any{"name": "Alice", "email": "not-an-email", "consent": true}, code: "email"},
		{name: "bad url", data: map[string]any{"name": "Alice", "email": "a@example.com", "site": "ftp://example.com", "consent": true}, code: "url"},
		{name: "bad phone", data: map[string]any{"name": "Alice", "email": "a@example.com", "phone": "abc", "consent": true}, code: "tel"},
		{name: "bad option", data: map[string]any{"name": "Alice", "email": "a@example.com", "topic": "other", "consent": true}, code: "oneof"},
		{name: "bad group", data: map[string]any{"name": "Alice", "email": "a@example.com", "services": []any{"seo", "other"}, "consent": true}, code: "oneof"},
		{name: "number min", data: map[string]any{"name": "Alice", "email": "a@example.com", "amount": float64(0), "consent": true}, code: "min"},
		{name: "bad date", data: map[string]any{"name": "Alice", "email": "a@example.com", "date": "11.12.2026", "consent": true}, code: "date"},
		{name: "consent false", data: map[string]any{"name": "Alice", "email": "a@example.com", "consent": false}, code: "required"},
		{name: "too short", data: map[string]any{"name": "A", "email": "a@example.com", "consent": true}, code: "min"},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			_, err := NormalizeSubmissionData(form, test.data)
			var fieldErr *FieldError
			if !stderrors.As(err, &fieldErr) {
				t.Fatalf("error = %v, want FieldError", err)
			}
			if fieldErr.Code != test.code {
				t.Fatalf("code = %q, want %q", fieldErr.Code, test.code)
			}
		})
	}
}

func TestHoneypotFilled(t *testing.T) {
	form := Form{Settings: Settings{HoneypotField: "_hp"}}
	for _, value := range []any{"bot", true, float64(1), []any{"x"}} {
		if !HoneypotFilled(form, map[string]any{"_hp": value}) {
			t.Errorf("HoneypotFilled(%v) = false", value)
		}
	}
	for _, value := range []any{"", false, float64(0), []any{}} {
		if HoneypotFilled(form, map[string]any{"_hp": value}) {
			t.Errorf("HoneypotFilled(%v) = true", value)
		}
	}
	if HoneypotFilled(Form{}, map[string]any{"_hp": "bot"}) {
		t.Fatal("form without honeypot must not be filled")
	}
}

func floatPtr(value float64) *float64 {
	return &value
}
