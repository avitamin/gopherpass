# Локальная разработка

## Требования

- Go 1.25+
- Docker с поддержкой `docker compose`

## Быстрый старт

1. При необходимости задайте переменные окружения `POSTGRES_DB`, `POSTGRES_USER`, `POSTGRES_PASSWORD`, `POSTGRES_PORT`.
2. Поднимите локальную БД:

```bash
make dev-up
make db-wait
```

3. Запустите серверный бинарь:

```bash
GOPHERSPASS_POSTGRES_DSN='postgres://postgres:postgres@127.0.0.1:5433/postgres?sslmode=disable' \
GOPHERSPASS_SERVER_ADDR='127.0.0.1:18080' \
go run ./cmd/gopherspass-server
```

4. Проверьте базовый bootstrap репозитория:

```bash
curl http://127.0.0.1:18080/healthz
go run ./cmd/gopherspass-server help
go run . help
go run . version
```

Если `127.0.0.1:18080` уже занят, выберите любой свободный локальный адрес и используйте его последовательно в `GOPHERSPASS_SERVER_ADDR` и `curl`.

5. Запускайте проверки:

```bash
go build ./...
go test ./...
go test ./... -cover
```

При необходимости можно отдельно принудительно перезапустить серверные integration checks без кэша:

```bash
make test-integration
```

6. Полный ручной CLI smoke flow требует внешнего HTTPS endpoint поверх локального server binary. Репозиторий не содержит готовый reverse proxy или TLS-обертку для этого сценария. Если такой endpoint уже есть, используйте его в `--server`; для self-signed сертификатов добавьте `--insecure`.

## Что делает Makefile

- `make dev-up` поднимает PostgreSQL 16 в Docker.
- `make dev-down` останавливает локальное окружение.
- `make db-reset` пересоздаёт volume БД с нуля.
- `make test` в текущем Makefile вызывает `go test ./...`, то есть запускает весь доступный набор тестов.
- `make test-unit` в текущем Makefile также вызывает `go test ./...`.
- `make test-integration` поднимает Postgres и запускает серверные интеграционные тесты из `./internal/server`.
- `go run ./cmd/gopherspass-server help` печатает доступные server runtime env vars.
- `go run . help` печатает CLI-команды и глобальные флаги.

## Переменные окружения

- `POSTGRES_DB`
- `POSTGRES_USER`
- `POSTGRES_PASSWORD`
- `POSTGRES_PORT`
- `GOPHERSPASS_POSTGRES_DSN`
- `GOPHERSPASS_SERVER_ADDR`
- `GOPHERSPASS_TEST_POSTGRES_DSN`

По умолчанию интеграционные тесты используют DSN:

```text
postgres://postgres:postgres@127.0.0.1:5433/postgres?sslmode=disable
```
