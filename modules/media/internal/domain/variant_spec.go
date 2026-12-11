package domain

import (
	"regexp"
	"strings"
)

var variantNamePattern = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

func ValidateVariantSpecs(specs []VariantSpec) error {
	if len(specs) > MaxVariants {
		return ErrVariantLimit
	}

	seen := make(map[string]struct{}, len(specs))
	for _, spec := range specs {
		name := strings.TrimSpace(spec.Name)
		if name == "" || len(name) > MaxVariantNameLen || !variantNamePattern.MatchString(name) {
			return ErrVariantName
		}
		if name == VariantOriginal {
			return ErrVariantName
		}
		if spec.LongEdge < MinVariantEdge || spec.LongEdge > MaxVariantEdge {
			return ErrVariantEdge
		}
		if _, ok := seen[name]; ok {
			return ErrVariantRepeat
		}
		seen[name] = struct{}{}
	}
	return nil
}
