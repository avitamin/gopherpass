# Локальная разработка

## Статус документа

Это runbook для локальной разработки.

Канонический source of truth:

- цели сборки и тестов: `Makefile`
- server runtime config: `go run ./cmd/gopherspass-server help`
- CLI команды и глобальные флаги: `go run . help`

## Требования

- Go 1.26+
- Docker с поддержкой `docker compose`

## Быстрый старт

1. При необходимости задайте переменные окружения `POSTGRES_DB`, `POSTGRES_USER`, `POSTGRES_PASSWORD`, `POSTGRES_PORT`.
2. Поднимите локальную БД:

```bash
make dev-up
make db-wait
```

3. Запустите серверный бинарь.

Вариант через env:

```bash
GOPHERSPASS_POSTGRES_DSN='postgres://postgres:postgres@127.0.0.1:5433/postgres?sslmode=disable' \
GOPHERSPASS_SERVER_ADDR='127.0.0.1:18080' \
go run ./cmd/gopherspass-server
```

Вариант через config file:

```bash
cat > /tmp/gopherspass-server.toml <<'EOF'
listen_addr = "127.0.0.1:18080"
postgres_dsn = "postgres://postgres:postgres@127.0.0.1:5433/postgres?sslmode=disable"
EOF

go run ./cmd/gopherspass-server --config /tmp/gopherspass-server.toml
```

4. Проверьте базовый bootstrap репозитория:

```bash
curl http://127.0.0.1:18080/healthz
go run ./cmd/gopherspass-server help
go run . help
go run . version
```

Если `127.0.0.1:18080` уже занят, выберите любой свободный локальный адрес и используйте его последовательно в
`GOPHERSPASS_SERVER_ADDR` и `curl`.

5. Запускайте проверки:

```bash
make build
./bin/gopherspass version
./bin/gopherspass-server version
./bin/gopherspass-smoke help
make smoke
go test ./...
go test ./... -cover
```

`make build` складывает локальные артефакты в `bin/` и использует локальные Go caches внутри репозитория, поэтому цель
не зависит от глобальных `~/.cache/go-build` и `~/go/pkg/mod`.

При необходимости можно отдельно принудительно перезапустить серверные integration checks без кэша:

```bash
make test-integration
```

Для baseline performance measurement доступны отдельные benchmark targets:

```bash
make bench
make bench-crypto
make bench-store
```

- `make bench` последовательно запускает crypto и store benchmark'и.
- `make bench-crypto` запускает только benchmark'и пакета `./internal/crypto`.
- `make bench-store` поднимает локальный PostgreSQL при необходимости и запускает benchmark'и пакета
  `./internal/server`.
- Результаты каждого запуска сохраняются в `.cache/bench/<UTC-timestamp>/crypto.txt` и
  `.cache/bench/<UTC-timestamp>/store.txt`.
- Для точечного ручного запуска можно использовать `go test ./internal/crypto -run '^$' -bench . -benchmem` или
  `GOPHERSPASS_RUN_BENCH_INTEGRATION=1 go test ./internal/server -run '^$' -bench '^BenchmarkStore' -benchmem`.

6. Полный ручной CLI smoke flow требует внешнего HTTPS endpoint поверх локального server binary. Репозиторий не содержит
   готовый reverse proxy или TLS-обертку для этого сценария. Если такой endpoint уже есть, используйте его в `--server`;
   для self-signed сертификатов добавьте `--insecure` и `GOPHERSPASS_ALLOW_INSECURE_TLS=1`.

## Что делает Makefile

Ниже перечислены наиболее важные цели, но при расхождении приоритет у самого `Makefile`.

- `make dev-up` поднимает PostgreSQL 16 в Docker.
- `make dev-down` останавливает локальное окружение.
- `make db-reset` пересоздаёт volume БД с нуля.
- `make build` собирает `./bin/gopherspass`, `./bin/gopherspass-server` и `./bin/gopherspass-smoke`.
- `make smoke` поднимает локальный PostgreSQL при необходимости и запускает runtime smoke binary.
- `make smoke-ci` запускает runtime smoke binary против уже доступного PostgreSQL.
- `make test` в текущем Makefile вызывает `go test ./...`, то есть запускает весь доступный набор тестов.
- `make test-unit` в текущем Makefile также вызывает `go test ./...`.
- `make test-integration` поднимает Postgres и запускает серверные интеграционные тесты из `./internal/server`.
- `make bench` запускает все benchmark'и и пишет результаты в `.cache/bench/<UTC-timestamp>/`.
- `make bench-crypto` запускает benchmark'и `./internal/crypto`.
- `make bench-store` поднимает Postgres и запускает benchmark'и `./internal/server` с
  `GOPHERSPASS_RUN_BENCH_INTEGRATION=1`.
- `./bin/gopherspass-smoke help` печатает флаги и env vars для smoke binary.
- `go run ./cmd/gopherspass-server help` печатает доступные server runtime flags, env vars и порядок приоритета
  конфигурации.
- `go run . help` печатает CLI-команды и глобальные флаги.

## Переменные окружения

- `POSTGRES_DB`
- `POSTGRES_USER`
- `POSTGRES_PASSWORD`
- `POSTGRES_PORT`
- `GOPHERSPASS_POSTGRES_DSN`
- `GOPHERSPASS_SERVER_ADDR`
- `GOPHERSPASS_TEST_POSTGRES_DSN`
- `GOPHERSPASS_RUN_BENCH_INTEGRATION`
- `GOPHERSPASS_SMOKE_POSTGRES_DSN`
- `GOPHERSPASS_SMOKE_SERVER_ADDR`
- `GOPHERSPASS_SMOKE_TIMEOUT`

## Приоритет server config

`gopherspass-server` применяет значения в порядке:

```text
defaults < config file < env < flags
```

Поддерживаемый TOML config file содержит поля:

```toml
listen_addr = "127.0.0.1:18080"
postgres_dsn = "postgres://postgres:postgres@127.0.0.1:5433/postgres?sslmode=disable"
```

Config file подключается через `--config <path>`. Затем те же значения могут быть переопределены через
`GOPHERSPASS_SERVER_ADDR`, `GOPHERSPASS_POSTGRES_DSN`, `--listen-addr` и `--postgres-dsn`.

По умолчанию интеграционные тесты используют DSN:

```text
postgres://postgres:postgres@127.0.0.1:5433/postgres?sslmode=disable
```

Smoke binary по умолчанию использует тот же DSN через fallback на `GOPHERSPASS_TEST_POSTGRES_DSN`, а для auth smoke
генерирует уникальный username на каждый запуск, поэтому `make smoke` можно безопасно запускать повторно против одной и
той же локальной БД.
