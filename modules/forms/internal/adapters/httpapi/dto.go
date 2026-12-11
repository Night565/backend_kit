package httpapi

import (
	"time"

	"github.com/Night565/backend_kit/modules/forms/internal/domain"
)

type formRequest struct {
	Slug        string          `json:"slug" validate:"required"`
	Title       string          `json:"title" validate:"required"`
	Description string          `json:"description"`
	Status      string          `json:"status" validate:"required"`
	Fields      []fieldRequest  `json:"fields"`
	Settings    settingsRequest `json:"settings"`
}

type fieldRequest struct {
	Key         string          `json:"key"`
	Type        string          `json:"type"`
	Label       string          `json:"label"`
	Placeholder string          `json:"placeholder"`
	Help        string          `json:"help"`
	Required    bool            `json:"required"`
	Options     []optionRequest `json:"options"`
	MinLength   int             `json:"min_length"`
	MaxLength   int             `json:"max_length"`
	Min         *float64        `json:"min"`
	Max         *float64        `json:"max"`
}

type optionRequest struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

type settingsRequest struct {
	SuccessMessage string `json:"success_message"`
	RedirectURL    string `json:"redirect_url"`
	SubmitLabel    string `json:"submit_label"`
	HoneypotField  string `json:"honeypot_field"`
}

type submitRequest struct {
	Data map[string]any `json:"data" validate:"required"`
}

type updateSubmissionRequest struct {
	Status string `json:"status" validate:"required"`
}

type formResponse struct {
	ID          string           `json:"id"`
	Slug        string           `json:"slug"`
	Title       string           `json:"title"`
	Description string           `json:"description"`
	Status      string           `json:"status"`
	Fields      []fieldResponse  `json:"fields"`
	Settings    settingsResponse `json:"settings"`
	Version     int64            `json:"version"`
	CreatedAt   time.Time        `json:"created_at"`
	UpdatedAt   time.Time        `json:"updated_at"`
}

type publicFormResponse struct {
	Slug        string           `json:"slug"`
	Title       string           `json:"title"`
	Description string           `json:"description"`
	Fields      []fieldResponse  `json:"fields"`
	Settings    settingsResponse `json:"settings"`
	Version     int64            `json:"version"`
}

type fieldResponse struct {
	Key         string           `json:"key"`
	Type        string           `json:"type"`
	Label       string           `json:"label"`
	Placeholder string           `json:"placeholder,omitempty"`
	Help        string           `json:"help,omitempty"`
	Required    bool             `json:"required"`
	Options     []optionResponse `json:"options,omitempty"`
	MinLength   int              `json:"min_length,omitempty"`
	MaxLength   int              `json:"max_length,omitempty"`
	Min         *float64         `json:"min,omitempty"`
	Max         *float64         `json:"max,omitempty"`
}

type optionResponse struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

type settingsResponse struct {
	SuccessMessage string `json:"success_message,omitempty"`
	RedirectURL    string `json:"redirect_url,omitempty"`
	SubmitLabel    string `json:"submit_label,omitempty"`
	HoneypotField  string `json:"honeypot_field,omitempty"`
}

type submissionSummary struct {
	ID          string    `json:"id"`
	FormID      string    `json:"form_id"`
	FormSlug    string    `json:"form_slug"`
	FormTitle   string    `json:"form_title"`
	FormVersion int64     `json:"form_version"`
	Status      string    `json:"status"`
	SourceURL   string    `json:"source_url,omitempty"`
	UserAgent   string    `json:"user_agent,omitempty"`
	Version     int64     `json:"version"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type submissionResponse struct {
	submissionSummary
	Schema []fieldResponse `json:"schema"`
	Data   map[string]any  `json:"data"`
}

type listFormsResponse struct {
	Forms []formResponse `json:"forms"`
}

type listSubmissionsResponse struct {
	Submissions []submissionSummary `json:"submissions"`
}

type submitResponse struct {
	ID        string    `json:"id"`
	CreatedAt time.Time `json:"created_at"`
}

func fieldsFromRequest(fields []fieldRequest) []domain.Field {
	result := make([]domain.Field, 0, len(fields))
	for _, field := range fields {
		options := make([]domain.Option, 0, len(field.Options))
		for _, option := range field.Options {
			options = append(options, domain.Option{Value: option.Value, Label: option.Label})
		}
		result = append(result, domain.Field{
			Key:         field.Key,
			Type:        domain.FieldType(field.Type),
			Label:       field.Label,
			Placeholder: field.Placeholder,
			Help:        field.Help,
			Required:    field.Required,
			Options:     options,
			MinLength:   field.MinLength,
			MaxLength:   field.MaxLength,
			Min:         field.Min,
			Max:         field.Max,
		})
	}
	return result
}

func settingsFromRequest(settings settingsRequest) domain.Settings {
	return domain.Settings{
		SuccessMessage: settings.SuccessMessage,
		RedirectURL:    settings.RedirectURL,
		SubmitLabel:    settings.SubmitLabel,
		HoneypotField:  settings.HoneypotField,
	}
}

func formToResponse(form domain.Form) formResponse {
	response := formResponse{
		ID:          form.ID.String(),
		Slug:        form.Slug,
		Title:       form.Title,
		Description: form.Description,
		Status:      form.Status.String(),
		Fields:      fieldsToResponse(form.Fields),
		Settings:    settingsToResponse(form.Settings),
		Version:     form.Version,
		CreatedAt:   form.CreatedAt,
		UpdatedAt:   form.UpdatedAt,
	}
	return response
}

func publicFormToResponse(form domain.Form) publicFormResponse {
	return publicFormResponse{
		Slug:        form.Slug,
		Title:       form.Title,
		Description: form.Description,
		Fields:      fieldsToResponse(form.Fields),
		Settings:    settingsToResponse(form.Settings),
		Version:     form.Version,
	}
}

func fieldsToResponse(fields []domain.Field) []fieldResponse {
	result := make([]fieldResponse, 0, len(fields))
	for _, field := range fields {
		options := make([]optionResponse, 0, len(field.Options))
		for _, option := range field.Options {
			options = append(options, optionResponse{Value: option.Value, Label: option.Label})
		}
		result = append(result, fieldResponse{
			Key:         field.Key,
			Type:        string(field.Type),
			Label:       field.Label,
			Placeholder: field.Placeholder,
			Help:        field.Help,
			Required:    field.Required,
			Options:     options,
			MinLength:   field.MinLength,
			MaxLength:   field.MaxLength,
			Min:         field.Min,
			Max:         field.Max,
		})
	}
	return result
}

func settingsToResponse(settings domain.Settings) settingsResponse {
	return settingsResponse{
		SuccessMessage: settings.SuccessMessage,
		RedirectURL:    settings.RedirectURL,
		SubmitLabel:    settings.SubmitLabel,
		HoneypotField:  settings.HoneypotField,
	}
}

func submissionToSummary(submission domain.Submission) submissionSummary {
	return submissionSummary{
		ID:          submission.ID.String(),
		FormID:      submission.FormID.String(),
		FormSlug:    submission.FormSlug,
		FormTitle:   submission.FormTitle,
		FormVersion: submission.FormVersion,
		Status:      submission.Status.String(),
		SourceURL:   submission.SourceURL,
		UserAgent:   submission.UserAgent,
		Version:     submission.Version,
		CreatedAt:   submission.CreatedAt,
		UpdatedAt:   submission.UpdatedAt,
	}
}

func submissionToResponse(submission domain.Submission) submissionResponse {
	return submissionResponse{
		submissionSummary: submissionToSummary(submission),
		Schema:            fieldsToResponse(submission.Schema),
		Data:              submission.Data,
	}
}
