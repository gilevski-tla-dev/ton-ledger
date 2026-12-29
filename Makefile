.PHONY: run config-check setup redis-setup redis-up test-redis db-up db-down migrate test-db generate check test build web-dev web-build run-web

run:
	go run ./cmd/bot

web-dev:
	npm --prefix web run dev -- --host 127.0.0.1

web-build:
	npm --prefix web run build

run-web: web-build
	go run ./cmd/bot -web 127.0.0.1:8080

.PHONY: cloudpub-up cloudpub-down
export CLOUDPUB_TAG ?= $(if $(filter arm64 aarch64,$(shell uname -m)),latest-arm64,latest)

cloudpub-up:
	@test -n "$$CLOUDPUB_TOKEN" || grep -Eq '^CLOUDPUB_TOKEN=[^[:space:]]+' .env || { echo "Set CLOUDPUB_TOKEN in .env"; exit 1; }
	@curl -fsS --max-time 5 http://127.0.0.1:8080/ | grep -q '<title>TON Ledger</title>' || { echo "Start make run-web first"; exit 1; }
	docker compose up -d cloudpub
	@for attempt in 1 2 3 4 5 6 7 8 9 10; do \
		url=$$(docker compose logs --no-log-prefix --no-color cloudpub | grep -F 'host.docker.internal:8080' | grep -Eo 'https://[a-zA-Z0-9.-]+' | tail -1); \
		if test -n "$$url"; then echo "$$url"; exit 0; fi; \
		sleep 1; \
	done; echo "No URL yet. Check docker compose logs cloudpub"; exit 1

cloudpub-down:
	docker compose stop cloudpub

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
