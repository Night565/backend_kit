package api_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"

	apperrors "github.com/Night565/backend_kit/core/errors"
	"github.com/Night565/backend_kit/examples/company-site/api"
)

func loadSpec(t *testing.T) *openapi3.T {
	t.Helper()
	loader := openapi3.NewLoader()
	doc, err := loader.LoadFromData(api.Spec)
	if err != nil {
		t.Fatalf("load spec: %v", err)
	}
	if err := doc.Validate(context.Background()); err != nil {
		t.Fatalf("validate spec: %v", err)
	}
	return doc
}

func TestSpecIsValid(t *testing.T) {
	doc := loadSpec(t)

	if doc.Info == nil || doc.Info.Version != "1.0.0" {
		t.Fatalf("unexpected info: %+v", doc.Info)
	}

	for _, path := range []string{
		"/api/v1/ping",
		"/api/v1/demo/items",
		"/health/live",
		"/health/ready",
		"/metrics",
		"/openapi.yaml",
		"/api/v1/content/public/pages/{slug}",
		"/api/v1/content/pages/{entryID}",
		"/api/v1/catalog/public/products/{slug}",
		"/api/v1/catalog/products/{productID}",
		"/api/v1/catalog/schema",
	} {
		if doc.Paths.Find(path) == nil {
			t.Errorf("path %s is not documented", path)
		}
	}
}

func TestErrorResponseIsDocumented(t *testing.T) {
	doc := loadSpec(t)

	schema, ok := doc.Components.Schemas["ErrorResponse"]
	if !ok || schema.Value == nil {
		t.Fatal("ErrorResponse schema is missing")
	}
	errorProperty, ok := schema.Value.Properties["error"]
	if !ok || errorProperty.Value == nil {
		t.Fatal("ErrorResponse.error is missing")
	}
	if errorProperty.Ref == "" {
		t.Fatal("ErrorResponse.error must reference the Error schema")
	}
}

func TestErrorEnumMatchesRegistry(t *testing.T) {
	doc := loadSpec(t)

	errorSchema := doc.Components.Schemas["Error"].Value
	codeSchema := errorSchema.Properties["code"].Value

	documented := make(map[string]bool, len(codeSchema.Enum))
	for _, value := range codeSchema.Enum {
		documented[fmt.Sprint(value)] = true
	}

	registered := apperrors.Codes()
	if len(documented) != len(registered) {
		t.Fatalf("documented codes = %d, registered = %d", len(documented), len(registered))
	}
	for _, code := range registered {
		if !documented[string(code)] {
			t.Errorf("code %q is registered but missing from OpenAPI", code)
		}
	}
}
