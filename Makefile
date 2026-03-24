SHELL := /bin/bash

COMPOSE ?= docker compose
GO ?= go

POSTGRES_DB ?= postgres
POSTGRES_USER ?= postgres
POSTGRES_PASSWORD ?= postgres
POSTGRES_PORT ?= 5433

GOPHERSPASS_TEST_POSTGRES_DSN ?= postgres://$(POSTGRES_USER):$(POSTGRES_PASSWORD)@127.0.0.1:$(POSTGRES_PORT)/$(POSTGRES_DB)?sslmode=disable

.PHONY: help dev-up dev-down dev-logs dev-ps db-wait db-reset test test-unit test-integration build fmt

help:
	@printf "%s\n" \
		"Available targets:" \
		"  make dev-up             - start PostgreSQL in Docker" \
		"  make dev-down           - stop PostgreSQL and remove containers" \
		"  make dev-logs           - stream PostgreSQL logs" \
		"  make dev-ps             - show compose services" \
		"  make db-wait            - wait until PostgreSQL is healthy" \
		"  make db-reset           - recreate PostgreSQL volume from scratch" \
		"  make fmt                - run gofmt on the repo" \
		"  make build              - build all packages" \
		"  make test               - run the full go test ./... suite" \
		"  make test-unit          - currently same as make test (go test ./...)" \
		"  make test-integration   - start PostgreSQL and rerun server integration tests"

dev-up:
	$(COMPOSE) up -d postgres

dev-down:
	$(COMPOSE) down

dev-logs:
	$(COMPOSE) logs -f postgres

dev-ps:
	$(COMPOSE) ps

db-wait: dev-up
	@until $(COMPOSE) exec -T postgres pg_isready -U "$(POSTGRES_USER)" -d "$(POSTGRES_DB)" >/dev/null 2>&1; do \
		echo "waiting for postgres..."; \
		sleep 1; \
	done

db-reset:
	$(COMPOSE) down -v
	$(COMPOSE) up -d postgres

fmt:
	$(GO) fmt ./...

build:
	$(GO) build ./...

test: test-unit

test-unit:
	$(GO) test ./...

test-integration: db-wait
	GOPHERSPASS_RUN_INTEGRATION=1 GOPHERSPASS_TEST_POSTGRES_DSN="$(GOPHERSPASS_TEST_POSTGRES_DSN)" $(GO) test ./internal/server -count=1
