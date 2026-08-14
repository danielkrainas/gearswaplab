BINARY   := gearswaplab-api
CMD      := ./cmd/gearswaplab-api
SPEC     := api/openapi.yaml
GEN      := internal/api/api.gen.go
VERSION  ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
MIGRATIONS := migrations
GOOSE    := go tool goose -dir $(MIGRATIONS) postgres "$(GSL_DATABASE_URL)"
TEST_DB_NAME ?= gsl-test-db
TEST_DB_PORT ?= 55432
LDFLAGS  := -X github.com/danielkrainas/gearswaplab/backend/internal/config.Version=$(VERSION)

# Where `make dev` runs, for machines where 8080 and 3000 already belong to
# something else. DEV_WEB_ORIGIN has to be the origin the Nuxt dev server
# actually serves from, or the browser's requests fail CORS — the frontend's
# `pnpm dev:local` uses the same pair, and the database is the one from the
# compose file at the repository root.
DEV_ADDR       ?= :8099
DEV_WEB_ORIGIN ?= http://localhost:3002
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
dev: generate ## Run the API on the development ports (8099, frontend on 3002)
	GSL_ADDR=$(DEV_ADDR) \
	GSL_CORS_ALLOWED_ORIGINS=$(DEV_WEB_ORIGIN) \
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
