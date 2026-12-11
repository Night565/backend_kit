package domain

import (
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
)

const (
	MaxRuleNameLength = 200
	MaxEventNameLen   = 128
	MaxRecipients     = 50
	MaxPathLength     = 256
)

var (
	eventNamePattern = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)+$`)
	dataPathPattern  = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_-]*(\.[A-Za-z0-9_][A-Za-z0-9_-]*)*$`)
)

type Recipients struct {
	Static     []string `json:"static"`
	EventPaths []string `json:"event_paths"`
}

type Rule struct {
	ID          uuid.UUID
	Name        string
	EventName   string
	TemplateKey string
	Enabled     bool
	Recipients  Recipients
	ReplyToPath string
	Version     int64
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

func NormalizeRule(rule Rule) (Rule, error) {
	rule.Name = strings.TrimSpace(rule.Name)
	if rule.Name == "" {
		return Rule{}, &FieldError{Field: "name", Code: "required"}
	}
	if len(rule.Name) > MaxRuleNameLength {
		return Rule{}, &FieldError{Field: "name", Code: "max"}
	}

	eventName, err := NormalizeEventName(rule.EventName)
	if err != nil {
		return Rule{}, err
	}
	rule.EventName = eventName

	key, err := NormalizeTemplateKey(rule.TemplateKey)
	if err != nil {
		return Rule{}, &FieldError{Field: "template_key", Code: "format"}
	}
	rule.TemplateKey = key

	recipients, err := NormalizeRecipients(rule.Recipients)
	if err != nil {
		return Rule{}, err
	}
	rule.Recipients = recipients

	rule.ReplyToPath = strings.TrimSpace(rule.ReplyToPath)
	if rule.ReplyToPath != "" {
		if err := ValidateDataPath(rule.ReplyToPath); err != nil {
			return Rule{}, &FieldError{Field: "reply_to_path", Code: "format"}
		}
	}

	return rule, nil
}

func NormalizeRecipients(recipients Recipients) (Recipients, error) {
	static := make([]string, 0, len(recipients.Static))
	seen := make(map[string]struct{}, len(recipients.Static))
	for _, raw := range recipients.Static {
		address, err := ParseAddress(raw)
		if err != nil {
			return Recipients{}, &FieldError{Field: "recipients.static", Code: "email"}
		}
		key := address.Key()
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		static = append(static, address.String())
	}
	if len(static) > MaxRecipients {
		return Recipients{}, &FieldError{Field: "recipients.static", Code: "max"}
	}

	paths := make([]string, 0, len(recipients.EventPaths))
	pathSeen := make(map[string]struct{}, len(recipients.EventPaths))
	for _, raw := range recipients.EventPaths {
		path := strings.TrimSpace(raw)
		if path == "" {
			continue
		}
		if err := ValidateDataPath(path); err != nil {
			return Recipients{}, &FieldError{Field: "recipients.event_paths", Code: "format"}
		}
		if _, ok := pathSeen[path]; ok {
			continue
		}
		pathSeen[path] = struct{}{}
		paths = append(paths, path)
	}
	if len(paths) > MaxRecipients {
		return Recipients{}, &FieldError{Field: "recipients.event_paths", Code: "max"}
	}

	if len(static) == 0 && len(paths) == 0 {
		return Recipients{}, &FieldError{Field: "recipients", Code: "required"}
	}

	return Recipients{Static: static, EventPaths: paths}, nil
}

func NormalizeEventName(raw string) (string, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return "", &FieldError{Field: "event_name", Code: "required"}
	}
	if len(value) > MaxEventNameLen || !eventNamePattern.MatchString(value) {
		return "", &FieldError{Field: "event_name", Code: "format"}
	}
	return value, nil
}

func ValidateDataPath(path string) error {
	if path == "" || len(path) > MaxPathLength {
		return &FieldError{Field: "path", Code: "format"}
	}
	if !dataPathPattern.MatchString(path) {
		return &FieldError{Field: "path", Code: "format"}
	}
	return nil
}
