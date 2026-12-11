package httpapi

import (
	"time"

	"github.com/Night565/backend_kit/modules/notifications/internal/domain"
)

type templateRequest struct {
	Key      string `json:"key" validate:"required"`
	Name     string `json:"name" validate:"required"`
	Subject  string `json:"subject" validate:"required"`
	TextBody string `json:"text_body" validate:"required"`
	HTMLBody string `json:"html_body"`
}

type templateUpdateRequest struct {
	Name     string `json:"name" validate:"required"`
	Subject  string `json:"subject" validate:"required"`
	TextBody string `json:"text_body" validate:"required"`
	HTMLBody string `json:"html_body"`
}

type ruleRequest struct {
	Name        string            `json:"name" validate:"required"`
	EventName   string            `json:"event_name" validate:"required"`
	TemplateKey string            `json:"template_key" validate:"required"`
	Enabled     *bool             `json:"enabled"`
	Recipients  recipientsRequest `json:"recipients"`
	ReplyToPath string            `json:"reply_to_path"`
}

type recipientsRequest struct {
	Static     []string `json:"static"`
	EventPaths []string `json:"event_paths"`
}

type previewRequest struct {
	Data map[string]any `json:"data"`
}

type testRequest struct {
	To   []string       `json:"to" validate:"required,min=1"`
	Data map[string]any `json:"data"`
}

type templateResponse struct {
	ID        string    `json:"id"`
	Key       string    `json:"key"`
	Name      string    `json:"name"`
	Subject   string    `json:"subject"`
	TextBody  string    `json:"text_body"`
	HTMLBody  string    `json:"html_body"`
	Version   int64     `json:"version"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type ruleResponse struct {
	ID          string             `json:"id"`
	Name        string             `json:"name"`
	EventName   string             `json:"event_name"`
	TemplateKey string             `json:"template_key"`
	Enabled     bool               `json:"enabled"`
	Recipients  recipientsResponse `json:"recipients"`
	ReplyToPath string             `json:"reply_to_path,omitempty"`
	Version     int64              `json:"version"`
	CreatedAt   time.Time          `json:"created_at"`
	UpdatedAt   time.Time          `json:"updated_at"`
}

type recipientsResponse struct {
	Static     []string `json:"static"`
	EventPaths []string `json:"event_paths"`
}

type renderedResponse struct {
	Subject string `json:"subject"`
	Text    string `json:"text"`
	HTML    string `json:"html"`
}

type testResponse struct {
	DeliveryIDs []string `json:"delivery_ids"`
}

type deliverySummary struct {
	ID              string     `json:"id"`
	RuleID          *string    `json:"rule_id,omitempty"`
	RuleName        string     `json:"rule_name"`
	EventName       string     `json:"event_name"`
	TemplateKey     string     `json:"template_key"`
	TemplateVersion int64      `json:"template_version"`
	Recipient       string     `json:"recipient"`
	RecipientName   string     `json:"recipient_name,omitempty"`
	Status          string     `json:"status"`
	Attempts        int        `json:"attempts"`
	MaxAttempts     int        `json:"max_attempts"`
	NextAttemptAt   time.Time  `json:"next_attempt_at"`
	LastError       string     `json:"last_error,omitempty"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
	FinishedAt      *time.Time `json:"finished_at,omitempty"`
}

type deliveryResponse struct {
	deliverySummary
	ReplyTo string `json:"reply_to,omitempty"`
	Subject string `json:"subject"`
	Text    string `json:"text"`
	HTML    string `json:"html"`
}

type listTemplatesResponse struct {
	Templates []templateResponse `json:"templates"`
}

type listRulesResponse struct {
	Rules []ruleResponse `json:"rules"`
}

type listDeliveriesResponse struct {
	Deliveries []deliverySummary `json:"deliveries"`
}

func templateToResponse(template domain.Template) templateResponse {
	return templateResponse{
		ID:        template.ID.String(),
		Key:       template.Key,
		Name:      template.Name,
		Subject:   template.Subject,
		TextBody:  template.TextBody,
		HTMLBody:  template.HTMLBody,
		Version:   template.Version,
		CreatedAt: template.CreatedAt,
		UpdatedAt: template.UpdatedAt,
	}
}

func ruleToResponse(rule domain.Rule) ruleResponse {
	static := append([]string(nil), rule.Recipients.Static...)
	if static == nil {
		static = []string{}
	}
	paths := append([]string(nil), rule.Recipients.EventPaths...)
	if paths == nil {
		paths = []string{}
	}
	return ruleResponse{
		ID:          rule.ID.String(),
		Name:        rule.Name,
		EventName:   rule.EventName,
		TemplateKey: rule.TemplateKey,
		Enabled:     rule.Enabled,
		Recipients:  recipientsResponse{Static: static, EventPaths: paths},
		ReplyToPath: rule.ReplyToPath,
		Version:     rule.Version,
		CreatedAt:   rule.CreatedAt,
		UpdatedAt:   rule.UpdatedAt,
	}
}

func recipientsFromRequest(request recipientsRequest) domain.Recipients {
	return domain.Recipients{
		Static:     append([]string(nil), request.Static...),
		EventPaths: append([]string(nil), request.EventPaths...),
	}
}

func deliveryToSummary(delivery domain.Delivery) deliverySummary {
	var ruleID *string
	if delivery.RuleID != nil {
		value := delivery.RuleID.String()
		ruleID = &value
	}
	return deliverySummary{
		ID:              delivery.ID.String(),
		RuleID:          ruleID,
		RuleName:        delivery.RuleName,
		EventName:       delivery.EventName,
		TemplateKey:     delivery.TemplateKey,
		TemplateVersion: delivery.TemplateVersion,
		Recipient:       delivery.Recipient,
		RecipientName:   delivery.RecipientName,
		Status:          delivery.Status.String(),
		Attempts:        delivery.Attempts,
		MaxAttempts:     delivery.MaxAttempts,
		NextAttemptAt:   delivery.NextAttemptAt,
		LastError:       delivery.LastError,
		CreatedAt:       delivery.CreatedAt,
		UpdatedAt:       delivery.UpdatedAt,
		FinishedAt:      delivery.FinishedAt,
	}
}

func deliveryToResponse(delivery domain.Delivery) deliveryResponse {
	return deliveryResponse{
		deliverySummary: deliveryToSummary(delivery),
		ReplyTo:         delivery.ReplyTo,
		Subject:         delivery.Subject,
		Text:            delivery.BodyText,
		HTML:            delivery.BodyHTML,
	}
}
