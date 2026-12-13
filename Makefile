.PHONY: run setup db-up db-down check test build

run:
	go run ./cmd/bot

setup:
	@set -eu; umask 077; set -C; \
	password=$$(openssl rand -hex 24); \
	sed "s/^POSTGRES_PASSWORD=$$/POSTGRES_PASSWORD=$$password/" .env.example > .env

db-up:
	docker compose up -d --wait postgres

db-down:
	docker compose down

check:
	@test -z "$$(gofmt -l cmd internal)" || { gofmt -l cmd internal; exit 1; }
	go vet ./...
	go test -race ./...

test:
	go test ./...

build:
	go build -o bin/ton-ledger ./cmd/bot
