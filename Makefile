.PHONY: help dev dev-worker dev-no-air build test test-ci test-integration lint lint-casbin-sql lint-migration-fixture openapi-drift vuln clean migrate-up migrate-down migrate-create sqlc docker-up docker-down worker-build new-module new k6-baseline

# Default target
help:
	@echo "Available commands:"
	@echo "  make dev              - Run API with hot-reload (air)"
	@echo "  make dev-worker       - Run worker with hot-reload (air)"
	@echo "  make dev-no-air       - Run API without hot-reload (go run)"
	@echo "  make worker           - Run worker without hot-reload (go run)"
	@echo "  make build            - Build API and worker binaries"
	@echo "  make test             - Run tests"
	@echo "  make test-integration - Run integration tests (requires Docker)"
	@echo "  make lint             - Run linter"
	@echo "  make vuln             - Run govulncheck vulnerability scanner"
	@echo "  make clean            - Clean build artifacts"
	@echo "  make migrate-up       - Run database migrations up"
	@echo "  make migrate-down     - Rollback last migration"
	@echo "  make migrate-create   - Create new migration (NAME=migration_name)"
	@echo "  make sqlc             - Generate SQLC code"
	@echo "  make docker-up        - Start Docker services"
	@echo "  make docker-down      - Stop Docker services"
	@echo "  make docker-full      - Start all Docker services (including Redis, RabbitMQ)"
	@echo "  make seed             - Seed database with initial data"
	@echo "  make install-tools    - Install development tools"
	@echo "  make new              - Create issue + branch + link to project (TYPE=feat TITLE=... BODY=...)"

# Variables
APP_NAME := goscratch
BINARY := ./bin/$(APP_NAME)
MAIN_PATH := ./cmd/api
DATABASE_URL ?= postgres://postgres:postgres@localhost:5432/goscratch?sslmode=disable
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -w -s -X github.com/14mdzk/goscratch/internal/platform/version.Version=$(VERSION)

# Development (with hot-reload)
dev:
	@echo "Starting API server with hot-reload..."
	@air -c .air.api.toml

dev-worker:
	@echo "Starting worker with hot-reload..."
	@air -c .air.worker.toml

# Development (without hot-reload)
dev-no-air:
	@echo "Starting development server..."
	@go run $(MAIN_PATH)/main.go

# Worker (without hot-reload)
worker:
	@echo "Starting worker..."
	@go run ./cmd/worker/main.go

worker-build:
	@echo "Building worker..."
	@mkdir -p bin
	@go build -ldflags="$(LDFLAGS)" -o ./bin/worker ./cmd/worker
	@echo "Worker binary built at ./bin/worker"

# Build
build:
	@echo "Building $(APP_NAME)..."
	@mkdir -p bin
	@go build -ldflags="$(LDFLAGS)" -o $(BINARY) $(MAIN_PATH)
	@go build -ldflags="$(LDFLAGS)" -o ./bin/worker ./cmd/worker
	@echo "Binaries built at bin/"

# Test
test:
	@echo "Running tests..."
	@go test -v -race -cover ./...

test-ci:
	@echo "Running CI tests with coverage..."
	@go test -v -race -coverprofile=coverage.out ./...

test-integration:
	@echo "Running integration tests..."
	@go test -v -race -tags=integration -count=1 ./...

test-coverage:
	@echo "Running tests with coverage..."
	@go test -v -race -coverprofile=coverage.out ./...
	@go tool cover -html=coverage.out -o coverage.html
	@echo "Coverage report: coverage.html"

# Load baseline (Tier F2): needs a live seeded stack —
#   docker compose up -d postgres redis && make migrate-up seed && go run ./cmd/api
# then `make k6-baseline`. Not a CI gate (no live stack in CI).
k6-baseline:
	@echo "Running k6 load baseline (BASE_URL=$${BASE_URL:-http://localhost:8080})..."
	@k6 run k6/baseline.js

# Vulnerability scanning
vuln:
	@echo "Installing govulncheck@v1.3.0..."
	@go install golang.org/x/vuln/cmd/govulncheck@v1.3.0
	@echo "Running govulncheck..."
	@govulncheck ./...

# Lint
lint: lint-casbin-sql lint-migration-fixture openapi-drift
	@echo "Running linter..."
	@golangci-lint run ./...

lint-casbin-sql:
	@bash scripts/lint-casbin-sql.sh

lint-migration-fixture:
	@bash scripts/lint-migration-fixture.sh

openapi-drift:
	@echo "Running OpenAPI route drift check..."
	@go run ./cmd/openapi-drift

# Clean
clean:
	@echo "Cleaning..."
	@rm -rf bin/
	@rm -rf tmp/
	@rm -f coverage.out coverage.html
	@echo "Clean complete"

# Migrations
migrate-up:
	@echo "Running migrations up..."
	@migrate -path migrations -database "$(DATABASE_URL)" up

migrate-down:
	@echo "Rolling back last migration..."
	@migrate -path migrations -database "$(DATABASE_URL)" down 1

migrate-create:
ifndef NAME
	@echo "Error: NAME is required. Usage: make migrate-create NAME=migration_name"
	@exit 1
endif
	@echo "Creating migration: $(NAME)"
	@migrate create -ext sql -dir migrations -seq $(NAME)

migrate-force:
ifndef VERSION
	@echo "Error: VERSION is required. Usage: make migrate-force VERSION=1"
	@exit 1
endif
	@echo "Forcing migration version to $(VERSION)..."
	@migrate -path migrations -database "$(DATABASE_URL)" force $(VERSION)

# SQLC
sqlc:
	@echo "Generating SQLC code..."
	@sqlc generate
	@echo "SQLC generation complete"

# Docker
docker-up:
	@echo "Starting Docker services..."
	@docker compose up -d postgres
	@echo "Waiting for PostgreSQL..."
	@until docker compose exec -T postgres pg_isready -U postgres > /dev/null 2>&1; do sleep 1; done
	@echo "PostgreSQL is ready"

docker-down:
	@echo "Stopping Docker services..."
	@docker compose down
	@echo "Docker services stopped"

docker-full:
	@echo "Starting all Docker services..."
	@docker compose --profile full up -d
	@echo "All Docker services started"

docker-observability:
	@echo "Starting observability stack..."
	@docker compose --profile observability up -d
	@echo "Observability stack started"
	@echo "Grafana: http://localhost:3001 (admin/admin)"
	@echo "Prometheus: http://localhost:9090"

docker-tools:
	@echo "Running migrations in Docker..."
	@docker compose --profile tools up migrate

docker-logs:
	@docker compose logs -f

# Database
db-reset:
	@echo "Resetting database..."
	@docker compose down -v postgres
	@docker compose up -d postgres
	@echo "Waiting for PostgreSQL..."
	@until docker compose exec -T postgres pg_isready -U postgres > /dev/null 2>&1; do sleep 1; done
	@make migrate-up
	@echo "Database reset complete"

# Seeding
seed:
	@echo "Seeding database..."
	@go run ./scripts/seed/main.go
	@echo "Seeding complete"

seed-fresh: db-reset seed
	@echo "Fresh seed complete"

# Installation helpers
install-tools:
	@echo "Installing development tools..."
	@go install github.com/air-verse/air@latest
	@go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0
	@go install github.com/sqlc-dev/sqlc/cmd/sqlc@latest
	@go install -tags 'postgres' github.com/golang-migrate/migrate/v4/cmd/migrate@latest
	@echo "Tools installed successfully"

# Dependencies
deps:
	@echo "Downloading dependencies..."
	@go mod download
	@go mod tidy
	@echo "Dependencies updated"

# All-in-one setup
setup: install-tools deps docker-up migrate-up
	@echo "Setup complete! Run 'make dev' to start the server."

.PHONY: new-module
new-module: ## Scaffold a new module (usage: make new-module name=foo)
	@go run ./cmd/scaffold module $(name)

# --- Workflow: create issue → branch → code → PR ---
# Usage:
#   make new TITLE="Add user avatar upload" TYPE=feat
#   make new TITLE="Fix login rate limit" TYPE=fix LABEL=bug
#   make new TITLE="Refactor config loader" TYPE=refactor BODY="Closes #12"
#
# TYPE defaults to feat. LABEL defaults based on TYPE.
# The branch name is {TYPE}/{issue-number}-{slugified-title}.
.PHONY: new
new:
ifndef TITLE
	@echo "Error: TITLE is required. Usage: make new TITLE=\"Your issue title\" [TYPE=feat] [BODY=...] [LABEL=...]"
	@exit 1
endif
	@TYPE=$${TYPE:-feat}; \
	BODY=$${BODY:-}; \
	LABEL=$${LABEL:-}; \
	if [ -z "$$LABEL" ]; then \
		case "$$TYPE" in \
			feat) LABEL=enhancement;; \
			fix)  LABEL=bug;; \
			docs) LABEL=documentation;; \
			*)    LABEL=$$TYPE;; \
		esac; \
	fi; \
	URL=$$(gh issue create \
		--title "$(TITLE)" \
		--body "$$BODY" \
		--label "$$LABEL" 2>&1); \
	if [ $$? -ne 0 ]; then \
		echo "$$URL"; \
		exit 1; \
	fi; \
	NUMBER=$$(echo "$$URL" | grep -o '[0-9]*$$'); \
	SLUG=$$(echo "$(TITLE)" | tr '[:upper:]' '[:lower:]' | sed 's/[^a-z0-9]/-/g' | sed 's/-\+/-/g' | sed 's/^-//;s/-$$//'); \
	BRANCH="$$TYPE/$${NUMBER}-$${SLUG}"; \
	git switch -c "$$BRANCH" 2>&1 || exit 1; \
	if gh project item-add 8 --owner 14mdzk --url "$$URL" 2>/dev/null; then \
		echo ""; \
	else \
		echo "  (project link skipped — verify gh auth has project scope)"; \
	fi; \
	echo ""; \
	echo "🚀 Ready to code"; \
	echo "   Issue : #$$NUMBER — $(TITLE)"; \
	echo "   Branch: $$BRANCH"; \
	echo "   URL   : $$URL"; \
	echo ""; \
	echo "Next: commit your changes, then:"; \
	echo "  git push -u origin $$BRANCH"; \
	echo "  gh pr create --title \"$$TYPE: $(TITLE)\" --body \"Closes #$$NUMBER\""
