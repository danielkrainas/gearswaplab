BINARY   := gearswaplab-api
CMD      := ./cmd/gearswaplab-api
SPEC     := api/openapi.yaml
GEN      := internal/api/api.gen.go
VERSION  ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
MIGRATIONS := migrations
DOTENV   := .env

# The service reads .env itself; goose does not, so the migration targets take
# the database URL from the same file when the environment does not already
# carry one — otherwise `make migrate-up` would be the one command that still
# needs the URL exported by hand. `?=` leaves an exported value alone, and the
# export is conditional because an empty variable counts as set: exporting one
# would stop the service reading the file at all.
GSL_DATABASE_URL ?= $(shell test -f $(DOTENV) && sed -n 's/^ *GSL_DATABASE_URL *= *//p' $(DOTENV) | tail -1 | tr -d "\"'")
ifneq ($(strip $(GSL_DATABASE_URL)),)
export GSL_DATABASE_URL
endif

GOOSE    := go tool goose -dir $(MIGRATIONS) postgres "$(GSL_DATABASE_URL)"
TEST_DB_NAME ?= gsl-test-db
TEST_DB_PORT ?= 55432
LDFLAGS  := -X github.com/danielkrainas/gearswaplab/backend/internal/config.Version=$(VERSION)

# `make dev` runs on the default ports and against the database from the
# compose file at the repository root.
DEV_DATABASE_URL ?= postgres://postgres:postgres@127.0.0.1:5433/gearswaplab?sslmode=disable

.DEFAULT_GOAL := help

.PHONY: help
help: ## List targets
	@grep -hE '^[a-z-]+:.*?## ' $(MAKEFILE_LIST) | awk -F':.*?## ' '{printf "  \033[36m%-16s\033[0m %s\n", $$1, $$2}'

.PHONY: generate
generate: $(GEN) ## Regenerate server code from the OpenAPI document

$(GEN): $(SPEC) oapi-codegen.yaml
	go tool oapi-codegen -config oapi-codegen.yaml $(SPEC)

.PHONY: verify-generate
verify-generate: ## Fail if the generated code is stale (for CI)
	@go tool oapi-codegen -config oapi-codegen.yaml $(SPEC)
	@git diff --exit-code -- $(GEN) \
		|| (echo "$(GEN) is out of date; run 'make generate' and commit the result" && exit 1)

.PHONY: build
build: generate ## Build the API binary into bin/
	go build -ldflags "$(LDFLAGS)" -o bin/$(BINARY) $(CMD)

.PHONY: run
run: generate ## Run the API service
	go run -ldflags "$(LDFLAGS)" $(CMD)

.PHONY: dev
dev: generate ## Run the API against the compose database
	GSL_DATABASE_URL=$${GSL_DATABASE_URL:-$(DEV_DATABASE_URL)} \
	go run -ldflags "$(LDFLAGS)" $(CMD)

.PHONY: test
test: generate ## Run tests (database integration tests are skipped)
	go test ./...

.PHONY: test-integration
test-integration: generate ## Run all tests, including database integration tests
	@test -n "$(GSL_TEST_DATABASE_URL)" \
		|| (echo "set GSL_TEST_DATABASE_URL to a throwaway database, e.g. make test-db && make test-integration" && exit 1)
	GSL_TEST_DATABASE_URL=$(GSL_TEST_DATABASE_URL) go test ./... -count=1

.PHONY: test-db
test-db: ## Start a throwaway PostgreSQL for integration tests
	docker run --rm -d -p 127.0.0.1:$(TEST_DB_PORT):5432 \
		-e POSTGRES_PASSWORD=postgres --name $(TEST_DB_NAME) postgres:17
	@# The image runs a socket-only server while it initializes and then
	@# restarts, so wait on a TCP connection rather than the default socket
	@# check, which would go green too early.
	@for i in $$(seq 1 60); do \
		docker exec $(TEST_DB_NAME) pg_isready -h 127.0.0.1 -q 2>/dev/null && break; \
		sleep 1; \
	done
	@docker exec $(TEST_DB_NAME) pg_isready -h 127.0.0.1 \
		|| (echo "database did not become ready" && exit 1)
	@echo "GSL_TEST_DATABASE_URL=postgres://postgres:postgres@127.0.0.1:$(TEST_DB_PORT)/postgres?sslmode=disable"

.PHONY: test-db-stop
test-db-stop: ## Stop the throwaway PostgreSQL
	docker rm -f $(TEST_DB_NAME)

# ---------------------------------------------------------------- migrations --

.PHONY: migrate-up
migrate-up: ## Apply pending migrations
	$(GOOSE) up

.PHONY: migrate-down
migrate-down: ## Roll back the most recent migration
	$(GOOSE) down

.PHONY: migrate-status
migrate-status: ## Show migration status
	$(GOOSE) status

.PHONY: migrate-create
migrate-create: ## Create a migration: make migrate-create NAME=add_projects
	@test -n "$(NAME)" || (echo "usage: make migrate-create NAME=add_projects" && exit 1)
	go tool goose -dir $(MIGRATIONS) create $(NAME) sql

.PHONY: cover
cover: generate ## Run tests with a coverage report
	go test -coverprofile=coverage.out ./...
	go tool cover -func=coverage.out | tail -1

.PHONY: fmt
fmt: ## Format the source
	go fmt ./...

.PHONY: vet
vet: generate ## Run go vet
	go vet ./...

.PHONY: lint
lint: vet ## Vet plus golangci-lint when it is installed
	@command -v golangci-lint >/dev/null && golangci-lint run || echo "golangci-lint not installed, skipping"

.PHONY: tidy
tidy: ## Tidy the module
	go mod tidy

.PHONY: clean
clean: ## Remove build output
	rm -rf bin coverage.out
