package domain

import (
	"path"
	"strings"
	"unicode/utf8"
)

const (
	MaxAltRunes          = 500
	MaxTitleRunes        = 200
	MaxOriginalNameRunes = 255
)

func NormalizeAlt(raw string) (string, error) {
	return normalizeText(raw, MaxAltRunes)
}

func NormalizeTitle(raw string) (string, error) {
	return normalizeText(raw, MaxTitleRunes)
}

func normalizeText(raw string, limit int) (string, error) {
	value := strings.TrimSpace(raw)
	if !utf8.ValidString(value) {
		return "", ErrTextInvalid
	}
	if strings.ContainsRune(value, 0) {
		return "", ErrTextInvalid
	}
	if utf8.RuneCountInString(value) > limit {
		return "", ErrTextTooLong
	}
	return value, nil
}

func SanitizeFilename(raw string) string {
	value := strings.TrimSpace(strings.ReplaceAll(raw, "\\", "/"))
	value = path.Base(value)
	if value == "." || value == ".." || value == "/" {
		return ""
	}

	var builder strings.Builder
	for _, char := range value {
		if char < 0x20 || char == 0x7f {
			continue
		}
		builder.WriteRune(char)
	}

	value = strings.Trim(strings.TrimSpace(builder.String()), ".")
	if value == "" {
		return ""
	}
	runes := []rune(value)
	if len(runes) > MaxOriginalNameRunes {
		runes = runes[:MaxOriginalNameRunes]
	}
	return string(runes)
}
