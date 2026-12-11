package domain

import (
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
)

var slugPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,62}[a-z0-9]$`)

type Settings struct {
	SuccessMessage string `json:"success_message,omitempty"`
	RedirectURL    string `json:"redirect_url,omitempty"`
	SubmitLabel    string `json:"submit_label,omitempty"`
	HoneypotField  string `json:"honeypot_field,omitempty"`
}

type Form struct {
	ID          uuid.UUID
	Slug        string
	Title       string
	Description string
	Status      Status
	Fields      []Field
	Settings    Settings
	Version     int64
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

func (f Form) Active() bool {
	return f.Status == StatusActive
}

func NormalizeForm(form Form) (Form, error) {
	slug, err := NormalizeSlug(form.Slug)
	if err != nil {
		return Form{}, err
	}
	form.Slug = slug

	title, err := normalizeSingleLine(form.Title, MaxTitleLength, "title")
	if err != nil {
		return Form{}, err
	}
	if title == "" {
		return Form{}, &FieldError{Field: "title", Code: "required"}
	}
	form.Title = title

	description, err := normalizeText(form.Description, MaxDescriptionLength, "description")
	if err != nil {
		return Form{}, err
	}
	form.Description = description

	status := form.Status
	if status == "" {
		status = StatusDraft
	}
	if !status.Valid() {
		return Form{}, &FieldError{Field: "status", Code: "oneof"}
	}
	form.Status = status

	fields, err := NormalizeFields(form.Fields)
	if err != nil {
		return Form{}, err
	}
	form.Fields = fields

	if form.Status == StatusActive && len(form.Fields) == 0 {
		return Form{}, &FieldError{Field: "fields", Code: "required"}
	}

	settings, err := NormalizeSettings(form.Settings)
	if err != nil {
		return Form{}, err
	}
	if settings.HoneypotField != "" {
		for _, field := range form.Fields {
			if field.Key == settings.HoneypotField {
				return Form{}, &FieldError{Field: "settings.honeypot_field", Code: "duplicate"}
			}
		}
	}
	form.Settings = settings

	return form, nil
}

func NormalizeSlug(raw string) (string, error) {
	value := strings.ToLower(strings.TrimSpace(raw))
	if !slugPattern.MatchString(value) {
		return "", &FieldError{Field: "slug", Code: "invalid"}
	}
	return value, nil
}

func NormalizeSettings(settings Settings) (Settings, error) {
	successMessage, err := normalizeText(settings.SuccessMessage, MaxSuccessMessageLength, "settings.success_message")
	if err != nil {
		return Settings{}, err
	}
	settings.SuccessMessage = successMessage

	submitLabel, err := normalizeSingleLine(settings.SubmitLabel, MaxSubmitLabelLength, "settings.submit_label")
	if err != nil {
		return Settings{}, err
	}
	settings.SubmitLabel = submitLabel

	redirectURL, err := normalizeRedirectURL(settings.RedirectURL)
	if err != nil {
		return Settings{}, err
	}
	settings.RedirectURL = redirectURL

	honeypot := strings.TrimSpace(settings.HoneypotField)
	if honeypot != "" && !honeypotKeyPattern.MatchString(honeypot) {
		return Settings{}, &FieldError{Field: "settings.honeypot_field", Code: "invalid"}
	}
	settings.HoneypotField = honeypot

	return settings, nil
}

func normalizeRedirectURL(raw string) (string, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return "", nil
	}
	if len(value) > MaxRedirectURLLength || hasControl(value) {
		return "", &FieldError{Field: "settings.redirect_url", Code: "invalid"}
	}
	if strings.HasPrefix(value, "/") {
		if strings.HasPrefix(value, "//") {
			return "", &FieldError{Field: "settings.redirect_url", Code: "invalid"}
		}
		return value, nil
	}

	parsed, err := url.Parse(value)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" || parsed.User != nil {
		return "", &FieldError{Field: "settings.redirect_url", Code: "invalid"}
	}
	return value, nil
}
