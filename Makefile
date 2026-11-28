# Dev defaults match compose.yaml. .env (gitignored) may override them.
DEFAULT_DB := postgres://repetition:repetition@localhost:5432/repetition?sslmode=disable
LOAD_ENV := set -a; [ ! -f .env ] || . ./.env; set +a; export DATABASE_URL=$${DATABASE_URL:-$(DEFAULT_DB)};

.PHONY: up migrate test run seed export-disputes check check-go check-web

# Pinned linter version (latest release seen 2026-11-26; v2.15.0 is unverified beyond that).
GOLANGCI_LINT := go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0
# Only code changed since qa can fail the linter. Old findings are left alone.
LINT_BASE ?= origin/qa

# One command for agents and CI. Needs Postgres up (make up) for the Go tests.
check: check-go check-web

check-go:
	go vet ./...
	$(GOLANGCI_LINT) run --new-from-rev=$(LINT_BASE) ./...
	@$(LOAD_ENV) go test -race ./...

check-web:
	cd web && npm ci && npm test


up:
	docker compose up -d --wait

migrate:
	@$(LOAD_ENV) go run ./cmd/migrate

test:
	@$(LOAD_ENV) go test ./...

# Dev serves plain http on localhost, so the cookie may not be Secure here. Production leaves COOKIE_SECURE unset.
run:
	@$(LOAD_ENV) COOKIE_SECURE=false go run ./cmd/api

seed:
	@$(LOAD_ENV) go run ./cmd/seed

# Every "I think this check is wrong" note as CSV, for Dino.
export-disputes:
	@$(LOAD_ENV) go run ./cmd/export -disputes
