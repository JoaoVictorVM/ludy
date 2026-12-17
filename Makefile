# Development commands. Make is a development tool only: installing and
# running Ludy needs just Docker Compose. Developed on Linux/WSL2.

COMPOSE      := docker compose
TEST_COMPOSE := docker compose -f compose.test.yaml
TEST_DB_URL  := postgres://ludy_test:ludy_test@127.0.0.1:55432/ludy_test?sslmode=disable
# Pinned and built by the local Go: nothing to install, same version as CI.
GOLANGCI     := go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0
GOOSE        := go run github.com/pressly/goose/v3/cmd/goose@v3.30.2

.DEFAULT_GOAL := help

.PHONY: help dev down logs fmt lint test test-integration test-db-up test-db-down check build migration

help: ## Show available targets
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  %-18s %s\n", $$1, $$2}'

dev: ## Build and start PostgreSQL and the bot in the background
	$(COMPOSE) up --build -d

down: ## Stop the services (keeps data volumes)
	$(COMPOSE) down

logs: ## Follow the services' logs
	$(COMPOSE) logs -f

fmt: ## Format the Go code
	cd backend && $(GOLANGCI) fmt

lint: ## Check formatting and run the linters
	cd backend && $(GOLANGCI) run

test: ## Run unit tests (no database, no paid APIs)
	cd backend && go test ./...

test-db-up: ## Start the disposable test PostgreSQL
	$(TEST_COMPOSE) up -d --wait postgres-test

test-db-down: ## Stop the disposable test PostgreSQL
	$(TEST_COMPOSE) rm -sf postgres-test

test-integration: test-db-up ## Run integration tests against the disposable test PostgreSQL
	cd backend && LUDY_TEST_DATABASE_URL='$(TEST_DB_URL)' go test -tags integration -count=1 ./...

# The integration run includes the unit tests. Nothing here calls paid APIs.
check: lint test-integration ## Run everything CI checks: formatting, lint and all tests

build: ## Build the backend image
	docker build -t ludy-backend:dev backend

migration: ## Create a new SQL migration: make migration name=add_games
	@test -n "$(name)" || { echo 'usage: make migration name=<snake_case_name>'; exit 1; }
	cd backend && $(GOOSE) -dir migrations -s create $(name) sql
