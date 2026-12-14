# Development commands. Make is a development tool only: installing and
# running Ludy needs just Docker Compose. Developed on Linux/WSL2.

COMPOSE      := docker compose
TEST_COMPOSE := docker compose -f compose.test.yaml
TEST_DB_URL  := postgres://ludy_test:ludy_test@127.0.0.1:55432/ludy_test?sslmode=disable

.DEFAULT_GOAL := help

.PHONY: help dev down logs test test-integration test-db-up test-db-down

help: ## Show available targets
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  %-18s %s\n", $$1, $$2}'

dev: ## Build and start PostgreSQL and the bot in the background
	$(COMPOSE) up --build -d

down: ## Stop the services (keeps data volumes)
	$(COMPOSE) down

logs: ## Follow the services' logs
	$(COMPOSE) logs -f

test: ## Run unit tests (no database, no paid APIs)
	cd backend && go test ./...

test-db-up: ## Start the disposable test PostgreSQL
	$(TEST_COMPOSE) up -d --wait postgres-test

test-db-down: ## Stop the disposable test PostgreSQL
	$(TEST_COMPOSE) rm -sf postgres-test

test-integration: test-db-up ## Run integration tests against the disposable test PostgreSQL
	cd backend && LUDY_TEST_DATABASE_URL='$(TEST_DB_URL)' go test -tags integration -count=1 ./...
