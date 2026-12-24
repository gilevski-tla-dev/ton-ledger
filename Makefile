.PHONY: run config-check setup redis-setup redis-up test-redis db-up db-down migrate test-db generate check test build

run:
	go run ./cmd/bot

config-check:
	go run ./cmd/bot -check

setup:
	@set -eu; umask 077; set -C; \
	password=$$(openssl rand -hex 24); \
	redis_password=$$(openssl rand -hex 24); \
	sed -e "s/^POSTGRES_PASSWORD=$$/POSTGRES_PASSWORD=$$password/" -e "s/^REDIS_PASSWORD=$$/REDIS_PASSWORD=$$redis_password/" .env.example > .env

# Upgrade a pre-Redis .env without changing any existing settings.
redis-setup:
	@set -eu; test -f .env || { echo "Run make setup first"; exit 1; }; \
	if ! grep -Eq '^[[:space:]]*(export[[:space:]]+)?REDIS_PASSWORD[[:space:]]*=' .env; then \
		password=$$(openssl rand -hex 24); \
		printf '\nREDIS_PASSWORD=%s\n' "$$password" >> .env; \
	fi

redis-up: redis-setup
	docker compose up -d --wait redis

test-redis:
	go test -race -count=1 -tags=integration ./internal/cache

db-up:
	docker compose up -d --wait postgres

db-down:
	docker compose down

migrate:
	go run ./cmd/bot -migrate

test-db:
	go test -race -count=1 -tags=integration ./internal/storage

SQLC ?= go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.31.1

generate:
	$(SQLC) generate

check:
	@test -z "$$(gofmt -l cmd internal)" || { gofmt -l cmd internal; exit 1; }
	go vet ./...
	go test -race ./...

test:
	go test ./...

build:
	go build -o bin/ton-ledger ./cmd/bot
