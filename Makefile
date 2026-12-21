.PHONY: help web api gateway dev check-env db-up db-down db-migrate reset-db fmt fmt-go fmt-web lint lint-go lint-web test test-go test-authorization install-hooks pre-commit

.DEFAULT_GOAL := help

# Required settings for the local development services.
required-env = POSTGRES_HOST POSTGRES_PORT POSTGRES_USER POSTGRES_PASSWORD POSTGRES_DB POSTGRES_SSLMODE \
	REDIS_HOST REDIS_PORT API_PORT GATEWAY_PORT SESSION_COOKIE_NAME \
	NEXT_PUBLIC_API_URL NEXT_PUBLIC_GATEWAY_URL LIVEKIT_URL LIVEKIT_API_KEY LIVEKIT_API_SECRET \
	S3_ACCESS_KEY S3_SECRET_KEY

# Validate and export the root .env before entering an app directory.
load-env = set -e; \
	if [ ! -f .env ]; then echo "Missing .env. Copy .env.example to .env and configure it." >&2; exit 1; fi; \
	unset $(required-env); \
	set -a; . ./.env; set +a; \
	missing=""; \
	for name in $(required-env); do \
		if [ -z "$$(printenv "$$name")" ]; then missing="$$missing $$name"; fi; \
	done; \
	if [ -n "$$missing" ]; then echo "Missing required .env variables:$$missing" >&2; exit 1; fi

help:
	@echo "Available commands:"
	@echo "  help            - Show this help message"
	@echo "  db-up           - Start infrastructure (postgres, redis, localstack, livekit)"
	@echo "  db-down         - Stop infrastructure"
	@echo "  db-down-data    - Stop infrastructure and remove data volumes"
	@echo "  db-migrate      - Run database migrations"
	@echo "  reset-db        - Reset database (WARNING: deletes all data)"
	@echo "  localstack-init - Initialize localstack"
	@echo "  dev             - Run API, Gateway, Relay, and Web concurrently"
	@echo "  check-env       - Validate required development environment variables"
	@echo "  api             - Run API server"
	@echo "  gateway         - Run Gateway server"
	@echo "  relay           - Run Relay server"
	@echo "  web             - Run Web client"
	@echo "  fmt             - Format code"
	@echo "  lint            - Lint code"
	@echo "  test            - Run tests"
	@echo "  test-authorization - Run PostgreSQL authorization regression tests"
	@echo "  pre-commit      - Run all pre-commit checks"
	@echo "  install-hooks   - Install git pre-commit hooks"

db-up:
	@$(load-env); \
	case "$${LIVEKIT_MODE:-}:$$LIVEKIT_URL" in \
		cloud:*|:*.livekit.cloud*) docker-compose up -d postgres redis localstack ;; \
		*) docker-compose up -d postgres redis localstack livekit ;; \
	esac
	@echo "Waiting for localstack to be ready..."
	@sleep 5
	$(MAKE) localstack-init

localstack-init:
	@$(load-env); docker-compose exec -T localstack bash /etc/localstack/init/ready.d/init.sh

db-down:
	docker-compose down

db-down-data:
	docker-compose down -v

db-migrate:
	@echo "Running migrations with goose..."
	$(load-env); export PGHOST="$$POSTGRES_HOST" PGPORT="$$POSTGRES_PORT" PGUSER="$$POSTGRES_USER" PGPASSWORD="$$POSTGRES_PASSWORD" PGDATABASE="$$POSTGRES_DB"; \
	cd apps/api && go run github.com/pressly/goose/v3/cmd/goose@latest -dir migrations postgres "sslmode=$$POSTGRES_SSLMODE" up

reset-db: check-env
	docker-compose down -v
	$(MAKE) db-up
	@echo "Waiting for database to be ready..."
	@sleep 5
	$(MAKE) db-migrate

api:
	$(load-env); cd apps/api && go run cmd/server/main.go

gateway:
	$(load-env); cd apps/gateway && go run cmd/server/main.go

relay:
	$(load-env); cd apps/relay && go run cmd/server/main.go

web:
	$(load-env); cd apps/web && pnpm run dev

check-env:
	@$(load-env)

dev: check-env
	$(MAKE) -j4 api gateway relay web

# Formatting
fmt: fmt-go fmt-web

fmt-go:
	cd packages/permissions && go fmt ./...
	cd packages/httpauth && go fmt ./...
	cd packages/safelog && go fmt ./...
	cd packages/ratelimit && go fmt ./...
	cd apps/api && go fmt ./...
	cd apps/gateway && go fmt ./...
	cd apps/relay && go fmt ./...

fmt-web:
	cd apps/web && pnpm run format

# Linting
lint: lint-go lint-web

lint-go:
	cd packages/permissions && go vet ./...
	cd packages/httpauth && go vet ./...
	cd packages/safelog && go vet ./...
	cd packages/ratelimit && go vet ./...
	cd apps/api && go vet ./...
	cd apps/gateway && go vet ./...
	cd apps/relay && go vet ./...

lint-web:
	cd apps/web && pnpm run lint

# Testing
test: test-go

test-go:
	cd packages/permissions && go test ./...
	cd packages/httpauth && go test ./...
	cd packages/safelog && go test ./...
	cd packages/ratelimit && go test ./...
	cd apps/api && go test ./...
	cd apps/gateway && go test ./...
	cd apps/relay && go test ./...

test-authorization:
	@if [ -z "$$TEST_AUTHORIZATION_POSTGRES_DSN" ]; then echo "Set TEST_AUTHORIZATION_POSTGRES_DSN to a test PostgreSQL database." >&2; exit 1; fi
	cd apps/api && go test ./internal/router -run '^TestPostgresAuthorizationRegression$$' -count=1
	cd apps/gateway && go test ./internal/websocket -run '^TestPostgresGatewayAuthorizationRegression$$' -count=1
	cd apps/api && go test ./internal/voice -run '^TestPostgresJoinGrantLifecycle$$' -count=1

# Git Hooks & Pre-commit
install-hooks:
	git config core.hooksPath .githooks
	chmod +x .githooks/pre-commit scripts/pre-commit.sh
	cp .githooks/pre-commit .git/hooks/pre-commit
	chmod +x .git/hooks/pre-commit
	@echo "✓ Git pre-commit hooks installed successfully!"

pre-commit:
	./scripts/pre-commit.sh

