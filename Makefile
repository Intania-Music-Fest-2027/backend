-include .env
export

DATABASE_URL ?= postgres://imf:imf@localhost:5432/imf?sslmode=disable

GOOSE = GOOSE_DRIVER=postgres GOOSE_DBSTRING="$(DATABASE_URL)" GOOSE_MIGRATION_DIR=db/migrations go run github.com/pressly/goose/v3/cmd/goose@v3.30.2 -env=none

GOOSE_SEED = GOOSE_DRIVER=postgres GOOSE_DBSTRING="$(DATABASE_URL)" go run github.com/pressly/goose/v3/cmd/goose@v3.30.2 -env=none -dir db/seeds -no-versioning

.PHONY: db-up db-down migrate migrate-down migrate-status migration seed sqlc dev test build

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

seed:
	@rest=$$(echo "$(DATABASE_URL)" | sed -E 's|^[^:]*://||; s|[/?].*$$||; s|^.*@||'); \
	case "$$rest" in \
		localhost|localhost:*|127.0.0.1|127.0.0.1:*|\[::1\]|\[::1\]:*) ;; \
		*) echo "seed: refusing to reset a non-local database (host: $$rest). Point DATABASE_URL at localhost."; exit 1 ;; \
	esac
	@$(GOOSE_SEED) up

sqlc:
	@if ls db/queries/*.sql >/dev/null 2>&1; then \
		go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.31.1 generate; \
	else \
		echo "sqlc: no .sql files in db/queries, skipping"; \
	fi

dev:
	go run github.com/air-verse/air@v1.67.5

test: db-up
	go test ./...

build:
	go build -o bin/api ./cmd/api
