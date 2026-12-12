GO ?= go
GOLANGCI_LINT ?= golangci-lint
GOLANGCI_LINT_VERSION ?= v2.10.0
GOVULNCHECK_VERSION ?= v1.4.0

DATABASE_URL ?= postgres://studio:studio@localhost:5432/backend_kit?sslmode=disable
export DATABASE_URL

.PHONY: up down build run test test-integration race fmt fmt-check vet lint vuln tools check migrate-up migrate-down migrate-status migrate-version idempotency-cleanup media-cleanup forms-cleanup content-cleanup catalog-cleanup catalog-schema-check cart-cleanup notifications-cleanup auth-cleanup

up:
	docker compose up -d

down:
	docker compose down

build:
	$(GO) build ./...

run:
	$(GO) run ./examples/company-site

test:
	$(GO) test ./...

test-integration:
	TEST_DATABASE_URL="$(DATABASE_URL)" $(GO) test -count=1 ./...

race:
	$(GO) test -race ./...

fmt:
	gofmt -w .

fmt-check:
	@files="$$(gofmt -l .)"; if [ -n "$$files" ]; then echo "gofmt required for:"; echo "$$files"; exit 1; fi

vet:
	$(GO) vet ./...

lint:
	@command -v $(GOLANGCI_LINT) >/dev/null || { echo "golangci-lint not found; run 'make tools' or install $(GOLANGCI_LINT_VERSION)"; exit 1; }
	$(GOLANGCI_LINT) run

vuln:
	$(GO) run golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION) ./...

tools:
	$(GO) install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)
	$(GO) install golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION)

check: fmt-check vet test lint

migrate-up:
	$(GO) run ./examples/company-site/cmd/migrate up

migrate-down:
	$(GO) run ./examples/company-site/cmd/migrate down

migrate-status:
	$(GO) run ./examples/company-site/cmd/migrate status

migrate-version:
	$(GO) run ./examples/company-site/cmd/migrate version

idempotency-cleanup:
	$(GO) run ./examples/company-site/cmd/idempotency-cleanup

media-cleanup:
	$(GO) run ./examples/company-site/cmd/media-cleanup

forms-cleanup:
	$(GO) run ./examples/company-site/cmd/forms-cleanup

content-cleanup:
	$(GO) run ./examples/company-site/cmd/content-cleanup

catalog-cleanup:
	$(GO) run ./examples/company-site/cmd/catalog-cleanup

catalog-schema-check:
	$(GO) run ./examples/company-site/cmd/catalog-schema-check

cart-cleanup:
	$(GO) run ./examples/company-site/cmd/cart-cleanup

notifications-cleanup:
	$(GO) run ./examples/company-site/cmd/notifications-cleanup

auth-cleanup:
	$(GO) run ./examples/company-site/cmd/auth-cleanup
