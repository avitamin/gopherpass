# Локальная разработка

## Требования

- Go 1.25+
- Docker с поддержкой `docker compose`

## Быстрый старт

1. При необходимости скопируйте `.env.example` в `.env` и измените параметры Postgres под себя.
2. Поднимите локальную БД:

```bash
make dev-up
make db-wait
```

3. Запускайте проверки:

```bash
make test
make test-integration
```

## Что делает Makefile

- `make dev-up` поднимает PostgreSQL 16 в Docker.
- `make dev-down` останавливает локальное окружение.
- `make db-reset` пересоздаёт volume БД с нуля.
- `make test` запускает только unit-тесты.
- `make test-integration` поднимает Postgres и запускает интеграционные тесты storage-слоя.

## Переменные окружения

- `POSTGRES_DB`
- `POSTGRES_USER`
- `POSTGRES_PASSWORD`
- `POSTGRES_PORT`
- `GOPHERSPASS_TEST_POSTGRES_DSN`

По умолчанию интеграционные тесты используют DSN:

```text
postgres://postgres:postgres@127.0.0.1:5433/postgres?sslmode=disable
```
