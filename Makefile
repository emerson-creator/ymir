-include .env
export

DATABASE_URL ?= postgres://ymir:ymir@localhost:5432/ymir?sslmode=disable

.PHONY: db-up db-down migrate-up migrate-down run test

db-up:
	docker compose -f docker-compose.dev.yml up -d

db-down:
	docker compose -f docker-compose.dev.yml down

migrate-up:
	goose -dir migrations postgres "$(DATABASE_URL)" up

migrate-down:
	goose -dir migrations postgres "$(DATABASE_URL)" down

ifeq ($(OS),Windows_NT)
run:
	set "YMIR_DATABASE_URL=$(DATABASE_URL)" && go run ./cmd/ymir
else
run:
	YMIR_DATABASE_URL="$(DATABASE_URL)" go run ./cmd/ymir
endif

test:
	go test ./...

sqlc:
	sqlc generate