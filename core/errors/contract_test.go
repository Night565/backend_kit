package errors

import (
	"os"
	"regexp"
	"strconv"
	"testing"
)

var documentedCodePattern = regexp.MustCompile("(?m)^\\| `([a-z_]+)` \\| ([0-9]{3}) \\|")

func TestRegistryIsComplete(t *testing.T) {
	seen := make(map[Code]bool, len(allCodes))
	for _, code := range allCodes {
		if seen[code] {
			t.Errorf("duplicate code %q", code)
		}
		seen[code] = true

		if _, ok := statusByCode[code]; !ok {
			t.Errorf("code %q has no HTTP status", code)
		}
		if DefaultMessage(code) == "" {
			t.Errorf("code %q has no default message", code)
		}
	}

	for code := range statusByCode {
		if !seen[code] {
			t.Errorf("status mapping for %q is missing from allCodes", code)
		}
	}
	for code := range defaultMessages() {
		if !seen[code] {
			t.Errorf("default message for %q is missing from allCodes", code)
		}
	}
}

func TestCodesReturnsCopy(t *testing.T) {
	first := Codes()
	if len(first) != len(allCodes) {
		t.Fatalf("Codes length = %d", len(first))
	}
	first[0] = "mutated"
	if Codes()[0] == "mutated" {
		t.Fatal("Codes returned the internal slice")
	}
}

func TestDocumentedCodesMatchRegistry(t *testing.T) {
	document, err := os.ReadFile("../../core/docs/error-codes.md")
	if err != nil {
		t.Fatalf("read core/docs/error-codes.md: %v", err)
	}

	documented := make(map[Code]int)
	for _, match := range documentedCodePattern.FindAllStringSubmatch(string(document), -1) {
		code := Code(match[1])
		status, err := strconv.Atoi(match[2])
		if err != nil {
			t.Fatalf("parse status for %q: %v", code, err)
		}
		if previous, exists := documented[code]; exists && previous != status {
			t.Errorf("code %q is documented with conflicting statuses %d and %d", code, previous, status)
		}
		documented[code] = status
	}

	for _, code := range allCodes {
		status, ok := documented[code]
		if !ok {
			t.Errorf("code %q is not documented", code)
			continue
		}
		if want := statusByCode[code]; status != want {
			t.Errorf("code %q documented as %d, want %d", code, status, want)
		}
	}

	for code := range documented {
		if !seenCode(code) {
			t.Errorf("documented code %q is not registered", code)
		}
	}
}

func seenCode(code Code) bool {
	for _, candidate := range allCodes {
		if candidate == code {
			return true
		}
	}
	return false
}
