# Gopherspass

Gopherspass — клиент-серверный менеджер секретов на Go в одном репозитории и одном Go-модуле.

В репозитории есть три бинаря:
- `gopherspass` — CLI-клиент из [`main.go`](/home/avi/GoProjects/gopherspass/main.go)
- `gopherspass-server` — HTTP-сервер из [`cmd/gopherspass-server/main.go`](/home/avi/GoProjects/gopherspass/cmd/gopherspass-server/main.go)
- `gopherspass-smoke` — runtime smoke-check harness из [`main.go`](/home/avi/GoProjects/gopherspass/cmd/gopherspass-smoke/main.go)

Основные пакеты:
- `internal/client` — CLI-команды, HTTP-клиент, локальная сессия
- `internal/server` — HTTP-handlers, auth, storage
- `internal/crypto` — Argon2id и envelope-шифрование
- `internal/domain` — общие DTO и error codes
- `internal/buildinfo` — версия и дата сборки
- `migrations` — SQL-схема и embed миграций

Карта документации:
- [`docs/README.md`](/home/avi/GoProjects/gopherspass/docs/README.md) — индекс и правила документации
- [`docs/adr/`](/home/avi/GoProjects/gopherspass/docs/adr/) — принятые архитектурные решения
- [`docs/architecture/overview.md`](/home/avi/GoProjects/gopherspass/docs/architecture/overview.md) — обзор системы
- [`docs/contracts/api-v1.md`](/home/avi/GoProjects/gopherspass/docs/contracts/api-v1.md) — HTTP API для разработчиков и AI-агентов
- [`docs/contracts/cli-usage.md`](/home/avi/GoProjects/gopherspass/docs/contracts/cli-usage.md) — семантика CLI
- [`docs/runbooks/local-development.md`](/home/avi/GoProjects/gopherspass/docs/runbooks/local-development.md) — локальная разработка

Канонические источники истины:
- HTTP-контракт: `internal/domain` и серверные handler-тесты
- CLI-контракт: `internal/client` и `gopherspass help`
- Схема данных: `migrations/*.sql`
- Server runtime config: `gopherspass-server help`, `cmd/gopherspass-server/*.go`, `Makefile`
- Архитектурные решения: `docs/adr/`
