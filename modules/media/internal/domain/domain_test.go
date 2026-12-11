package domain

import (
	stderrors "errors"
	"strings"
	"testing"
)

func TestParseVisibility(t *testing.T) {
	tests := []struct {
		raw  string
		want Visibility
		err  bool
	}{
		{raw: "", want: VisibilityPrivate},
		{raw: "public", want: VisibilityPublic},
		{raw: " PUBLIC ", want: VisibilityPublic},
		{raw: "private", want: VisibilityPrivate},
		{raw: "hidden", err: true},
	}
	for _, test := range tests {
		got, err := ParseVisibility(test.raw)
		if test.err {
			if err == nil {
				t.Fatalf("ParseVisibility(%q) expected error", test.raw)
			}
			continue
		}
		if err != nil {
			t.Fatalf("ParseVisibility(%q) error = %v", test.raw, err)
		}
		if got != test.want {
			t.Fatalf("ParseVisibility(%q) = %q, want %q", test.raw, got, test.want)
		}
	}
}

func TestSanitizeFilename(t *testing.T) {
	tests := map[string]string{
		"  photo.jpg ":           "photo.jpg",
		"../../etc/passwd":       "passwd",
		"folder\\photo.png":      "photo.png",
		"bad\x00name.png":        "badname.png",
		"...":                    "",
		"":                       "",
		strings.Repeat("a", 300): strings.Repeat("a", MaxOriginalNameRunes),
	}
	for raw, want := range tests {
		if got := SanitizeFilename(raw); got != want {
			t.Fatalf("SanitizeFilename(%q) = %q, want %q", raw, got, want)
		}
	}
}

func TestNormalizeText(t *testing.T) {
	if got, err := NormalizeAlt("  hello  "); err != nil || got != "hello" {
		t.Fatalf("NormalizeAlt() = %q, %v", got, err)
	}
	if _, err := NormalizeAlt(strings.Repeat("a", MaxAltRunes+1)); !stderrors.Is(err, ErrTextTooLong) {
		t.Fatalf("NormalizeAlt() error = %v", err)
	}
	if _, err := NormalizeTitle("bad\x00"); !stderrors.Is(err, ErrTextInvalid) {
		t.Fatalf("NormalizeTitle() error = %v", err)
	}
}

func TestValidateVariantSpecs(t *testing.T) {
	if err := ValidateVariantSpecs(DefaultVariantSpecs()); err != nil {
		t.Fatalf("default variants error = %v", err)
	}
	tests := []struct {
		name string
		spec []VariantSpec
		want error
	}{
		{name: "reserved", spec: []VariantSpec{{Name: VariantOriginal, LongEdge: 100}}, want: ErrVariantName},
		{name: "bad name", spec: []VariantSpec{{Name: "Bad-Name", LongEdge: 100}}, want: ErrVariantName},
		{name: "zero edge", spec: []VariantSpec{{Name: "small", LongEdge: 0}}, want: ErrVariantEdge},
		{name: "duplicate", spec: []VariantSpec{{Name: "small", LongEdge: 100}, {Name: "small", LongEdge: 200}}, want: ErrVariantRepeat},
		{name: "too many", spec: []VariantSpec{
			{Name: "a", LongEdge: 1}, {Name: "b", LongEdge: 1}, {Name: "c", LongEdge: 1},
			{Name: "d", LongEdge: 1}, {Name: "e", LongEdge: 1},
		}, want: ErrVariantLimit},
	}
	for _, test := range tests {
		if err := ValidateVariantSpecs(test.spec); !stderrors.Is(err, test.want) {
			t.Fatalf("%s: error = %v, want %v", test.name, err, test.want)
		}
	}
}
