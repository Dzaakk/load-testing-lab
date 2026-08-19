-include .env
export

PRODUCTS ?= 10000

.PHONY: run test test-integration build docker-up docker-down migrate-up migrate-down seed

run:
	go run ./cmd/api

test:
	go test ./...

test-integration:
	go test -count=1 ./internal/repository

build:
	go build -trimpath -o bin/api ./cmd/api
	go build -trimpath -o bin/seed ./cmd/seed

docker-up:
	docker compose up --build

docker-down:
	docker compose down

migrate-up:
	docker compose exec -T postgres sh -c 'psql -v ON_ERROR_STOP=1 -U "$$POSTGRES_USER" -d "$$POSTGRES_DB" -f /migrations/000001_init.up.sql'

migrate-down:
	docker compose exec -T postgres sh -c 'psql -v ON_ERROR_STOP=1 -U "$$POSTGRES_USER" -d "$$POSTGRES_DB" -f /migrations/000001_init.down.sql'

seed:
	go run ./cmd/seed --products=$(PRODUCTS)
