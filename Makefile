-include .env
export

TEST_DATABASE_URL ?= postgres://imf:imf@localhost:5432/postgres?sslmode=disable

GOOSE = GOOSE_DRIVER=postgres GOOSE_DBSTRING="$(DATABASE_URL)" GOOSE_MIGRATION_DIR=db/migrations go run github.com/pressly/goose/v3/cmd/goose@v3.30.2 -env=none

.PHONY: db-up db-down migrate migrate-down migrate-status migration sqlc dev test build

db-up:
	docker compose up -d --wait

db-down:
	docker compose down

migrate:
	@$(GOOSE) up

migrate-down:
	@$(GOOSE) down

migrate-status:
	@$(GOOSE) status

# Usage: make migration name=create_users
migration:
	@test -n "$(name)" || (echo "usage: make migration name=<name>" && exit 1)
	@$(GOOSE) -s create $(name) sql

sqlc:
	@if ls db/queries/*.sql >/dev/null 2>&1; then \
		go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.31.1 generate; \
	else \
		echo "sqlc: no .sql files in db/queries, skipping"; \
	fi

dev:
	go run ./cmd/api

test: db-up
	TEST_DATABASE_URL="$(TEST_DATABASE_URL)" go test ./...

build:
	go build -o bin/api ./cmd/api
