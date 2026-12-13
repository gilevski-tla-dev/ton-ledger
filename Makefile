.PHONY: run config-check setup db-up db-down migrate test-db generate check test build

run:
	go run ./cmd/bot

config-check:
	go run ./cmd/bot -check

setup:
	@set -eu; umask 077; set -C; \
	password=$$(openssl rand -hex 24); \
	sed "s/^POSTGRES_PASSWORD=$$/POSTGRES_PASSWORD=$$password/" .env.example > .env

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
