GO ?= go

DATABASE_URL ?= postgres://studio:studio@localhost:5432/backend_kit?sslmode=disable
export DATABASE_URL

.PHONY: up down build run test test-integration race fmt fmt-check vet check migrate-up migrate-down migrate-status migrate-version idempotency-cleanup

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

check: fmt-check vet test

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
