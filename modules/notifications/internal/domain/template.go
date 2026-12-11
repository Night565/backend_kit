package domain

import (
	"bytes"
	"encoding/json"
	htmltmpl "html/template"
	"regexp"
	"strings"
	texttmpl "text/template"
	"time"

	"github.com/google/uuid"
)

const (
	MaxTemplateKeyLength   = 64
	MaxTemplateNameLength  = 200
	MaxSubjectLength       = 998
	MaxTemplateBodyBytes   = 128 << 10
	MaxDeliveryErrorLength = 2000
)

var templateKeyPattern = regexp.MustCompile(`^[a-z][a-z0-9_.-]{0,63}$`)

type Template struct {
	ID        uuid.UUID
	Key       string
	Name      string
	Subject   string
	TextBody  string
	HTMLBody  string
	Version   int64
	CreatedAt time.Time
	UpdatedAt time.Time
}

type Rendered struct {
	Subject string
	Text    string
	HTML    string
}

type CompiledTemplate struct {
	key     string
	subject *texttmpl.Template
	text    *texttmpl.Template
	html    *htmltmpl.Template
}

func FuncMap() texttmpl.FuncMap {
	return texttmpl.FuncMap{
		"json": func(value any) (string, error) {
			encoded, err := json.Marshal(value)
			if err != nil {
				return "", err
			}
			return string(encoded), nil
		},
	}
}

func NormalizeTemplateKey(raw string) (string, error) {
	value := strings.ToLower(strings.TrimSpace(raw))
	if value == "" {
		return "", &FieldError{Field: "key", Code: "required"}
	}
	if len(value) > MaxTemplateKeyLength || !templateKeyPattern.MatchString(value) {
		return "", &FieldError{Field: "key", Code: "format"}
	}
	return value, nil
}

func NormalizeTemplate(template Template) (Template, error) {
	key, err := NormalizeTemplateKey(template.Key)
	if err != nil {
		return Template{}, err
	}
	template.Key = key
	template.Name = strings.TrimSpace(template.Name)
	if template.Name == "" {
		return Template{}, &FieldError{Field: "name", Code: "required"}
	}
	if len(template.Name) > MaxTemplateNameLength {
		return Template{}, &FieldError{Field: "name", Code: "max"}
	}

	template.Subject = strings.TrimSpace(template.Subject)
	if template.Subject == "" {
		return Template{}, &FieldError{Field: "subject", Code: "required"}
	}
	if len(template.Subject) > MaxSubjectLength {
		return Template{}, &FieldError{Field: "subject", Code: "max"}
	}

	if strings.TrimSpace(template.TextBody) == "" {
		return Template{}, &FieldError{Field: "text_body", Code: "required"}
	}
	if len(template.TextBody) > MaxTemplateBodyBytes {
		return Template{}, &FieldError{Field: "text_body", Code: "max"}
	}

	if strings.TrimSpace(template.HTMLBody) == "" {
		template.HTMLBody = ""
	}
	if len(template.HTMLBody) > MaxTemplateBodyBytes {
		return Template{}, &FieldError{Field: "html_body", Code: "max"}
	}

	if _, err := CompileTemplate(template); err != nil {
		return Template{}, err
	}
	return template, nil
}

func CompileTemplate(template Template) (*CompiledTemplate, error) {
	funcs := FuncMap()

	subject, err := texttmpl.New(template.Key + ".subject").Funcs(funcs).
		Option("missingkey=default").Parse(template.Subject)
	if err != nil {
		return nil, &FieldError{Field: "subject", Code: "template"}
	}

	text, err := texttmpl.New(template.Key + ".text").Funcs(funcs).
		Option("missingkey=default").Parse(template.TextBody)
	if err != nil {
		return nil, &FieldError{Field: "text_body", Code: "template"}
	}

	compiled := &CompiledTemplate{
		key:     template.Key,
		subject: subject,
		text:    text,
	}

	if template.HTMLBody != "" {
		htmlTemplate, err := htmltmpl.New(template.Key + ".html").Funcs(funcs).
			Option("missingkey=default").Parse(template.HTMLBody)
		if err != nil {
			return nil, &FieldError{Field: "html_body", Code: "template"}
		}
		compiled.html = htmlTemplate
	}

	return compiled, nil
}

func (c *CompiledTemplate) Render(data map[string]any) (Rendered, error) {
	var subject bytes.Buffer
	if err := c.subject.Execute(&subject, data); err != nil {
		return Rendered{}, &FieldError{Field: "subject", Code: "template"}
	}
	normalizedSubject := NormalizeSubject(subject.String())
	if normalizedSubject == "" {
		return Rendered{}, &FieldError{Field: "subject", Code: "required"}
	}
	if len(normalizedSubject) > MaxSubjectLength {
		return Rendered{}, &FieldError{Field: "subject", Code: "max"}
	}

	var text bytes.Buffer
	if err := c.text.Execute(&text, data); err != nil {
		return Rendered{}, &FieldError{Field: "text_body", Code: "template"}
	}
	if strings.TrimSpace(text.String()) == "" {
		return Rendered{}, &FieldError{Field: "text_body", Code: "required"}
	}

	rendered := Rendered{
		Subject: normalizedSubject,
		Text:    text.String(),
	}

	if c.html != nil {
		var html bytes.Buffer
		if err := c.html.Execute(&html, data); err != nil {
			return Rendered{}, &FieldError{Field: "html_body", Code: "template"}
		}
		rendered.HTML = html.String()
	}

	return rendered, nil
}

func NormalizeSubject(raw string) string {
	value := strings.Map(func(r rune) rune {
		switch {
		case r == '\r' || r == '\n' || r == '\t':
			return ' '
		case r < 0x20 || r == 0x7f:
			return -1
		default:
			return r
		}
	}, raw)
	return strings.Join(strings.Fields(value), " ")
}

func (c *CompiledTemplate) Key() string {
	return c.key
}

func TruncateError(err error) string {
	if err == nil {
		return ""
	}
	value := err.Error()
	if len(value) <= MaxDeliveryErrorLength {
		return value
	}
	return value[:MaxDeliveryErrorLength]
}
