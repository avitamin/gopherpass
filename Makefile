SHELL := /bin/bash

COMPOSE ?= docker compose
GO ?= go
BIN_DIR ?= bin
GO_BUILD_CACHE ?= $(CURDIR)/.cache/go-build
GO_MOD_CACHE ?= $(CURDIR)/.cache/go-mod
VERSION ?= dev
BUILD_DATE ?= $(shell date -u +"%Y-%m-%dT%H:%M:%SZ")
BENCH_DIR ?= $(CURDIR)/.cache/bench
BENCH_RUN_ID ?= $(shell date -u +"%Y%m%dT%H%M%SZ")
BENCH_OUT_DIR ?= $(BENCH_DIR)/$(BENCH_RUN_ID)

POSTGRES_DB ?= postgres
POSTGRES_USER ?= postgres
POSTGRES_PASSWORD ?= postgres
POSTGRES_PORT ?= 5433

GOPHERSPASS_TEST_POSTGRES_DSN ?= postgres://$(POSTGRES_USER):$(POSTGRES_PASSWORD)@127.0.0.1:$(POSTGRES_PORT)/$(POSTGRES_DB)?sslmode=disable
GOPHERSPASS_SMOKE_POSTGRES_DSN ?= $(GOPHERSPASS_TEST_POSTGRES_DSN)
GOPHERSPASS_SMOKE_TIMEOUT ?= 2m

.PHONY: help dev-up dev-down dev-logs dev-ps db-wait db-reset test test-unit test-integration bench bench-crypto bench-store build smoke smoke-ci fmt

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
		"  make build              - build CLI, server, and smoke binaries into $(BIN_DIR)/" \
		"  make smoke              - run the smoke binary against local PostgreSQL" \
		"  make smoke-ci           - run the smoke binary against an existing PostgreSQL" \
		"  make bench              - run crypto and store benchmarks and save results under .cache/bench/" \
		"  make bench-crypto       - run crypto benchmarks and save results to a benchmark artifact file" \
		"  make bench-store        - run PostgreSQL-backed store benchmarks and save results to a benchmark artifact file" \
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
	@mkdir -p "$(BIN_DIR)" "$(GO_BUILD_CACHE)" "$(GO_MOD_CACHE)"
	GOCACHE="$(GO_BUILD_CACHE)" GOMODCACHE="$(GO_MOD_CACHE)" $(GO) build -ldflags "\
		-X github.com/avitamin/gopherspass/internal/buildinfo.Version=$(VERSION) \
		-X github.com/avitamin/gopherspass/internal/buildinfo.BuildDate=$(BUILD_DATE)" \
		-o "$(BIN_DIR)/gopherspass" .
	GOCACHE="$(GO_BUILD_CACHE)" GOMODCACHE="$(GO_MOD_CACHE)" $(GO) build -ldflags "\
		-X github.com/avitamin/gopherspass/internal/buildinfo.Version=$(VERSION) \
		-X github.com/avitamin/gopherspass/internal/buildinfo.BuildDate=$(BUILD_DATE)" \
		-o "$(BIN_DIR)/gopherspass-server" ./cmd/gopherspass-server
	GOCACHE="$(GO_BUILD_CACHE)" GOMODCACHE="$(GO_MOD_CACHE)" $(GO) build -ldflags "\
		-X github.com/avitamin/gopherspass/internal/buildinfo.Version=$(VERSION) \
		-X github.com/avitamin/gopherspass/internal/buildinfo.BuildDate=$(BUILD_DATE)" \
		-o "$(BIN_DIR)/gopherspass-smoke" ./cmd/gopherspass-smoke

smoke: build db-wait
	GOPHERSPASS_SMOKE_POSTGRES_DSN="$(GOPHERSPASS_SMOKE_POSTGRES_DSN)" GOPHERSPASS_SMOKE_TIMEOUT="$(GOPHERSPASS_SMOKE_TIMEOUT)" "./$(BIN_DIR)/gopherspass-smoke"

smoke-ci: build
	GOPHERSPASS_SMOKE_POSTGRES_DSN="$(GOPHERSPASS_SMOKE_POSTGRES_DSN)" GOPHERSPASS_SMOKE_TIMEOUT="$(GOPHERSPASS_SMOKE_TIMEOUT)" "./$(BIN_DIR)/gopherspass-smoke"

test: test-unit

test-unit:
	$(GO) test ./...

test-integration: db-wait
	GOPHERSPASS_RUN_INTEGRATION=1 GOPHERSPASS_TEST_POSTGRES_DSN="$(GOPHERSPASS_TEST_POSTGRES_DSN)" $(GO) test ./internal/server -count=1

bench: bench-crypto bench-store
	@printf "Benchmark results saved under %s\n" "$(BENCH_OUT_DIR)"

bench-crypto:
	@mkdir -p "$(BENCH_OUT_DIR)"
	@set -o pipefail; $(GO) test ./internal/crypto -run '^$$' -bench . -benchmem -count=5 -cpu=1 | tee "$(BENCH_OUT_DIR)/crypto.txt"

bench-store: db-wait
	@mkdir -p "$(BENCH_OUT_DIR)"
	@set -o pipefail; GOPHERSPASS_RUN_BENCH_INTEGRATION=1 GOPHERSPASS_TEST_POSTGRES_DSN="$(GOPHERSPASS_TEST_POSTGRES_DSN)" $(GO) test ./internal/server -run '^$$' -bench '^BenchmarkStore' -benchmem -count=3 -cpu=1 | tee "$(BENCH_OUT_DIR)/store.txt"
