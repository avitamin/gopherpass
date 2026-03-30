# Gopherspass — Контекст для AI-агентов

## Обзор проекта

**Gopherspass** — клиент-серверный менеджер секретов на Go. Проект состоит из трёх бинарных файлов в одном Go-модуле:

| Бинарь | Путь | Описание |
|--------|------|----------|
| `gopherspass` | `main.go` | CLI-клиент для управления секретами |
| `gopherspass-server` | `cmd/gopherspass-server/main.go` | HTTP-сервер с REST API |
| `gopherspass-smoke` | `cmd/gopherspass-smoke/main.go` | Smoke-test harness для проверки runtime |

### Технологии
- **Язык:** Go 1.26.0
- **База данных:** PostgreSQL 16 (через Docker Compose)
- **Криптография:** Argon2id для паролей, envelope-шифрование для секретов
- **Зависимости:** `github.com/lib/pq`, `golang.org/x/crypto`, `golang.org/x/sys`

### Архитектура
```
internal/
├── client/     # CLI-команды, HTTP-клиент, локальная сессия
├── server/     # HTTP handlers, auth, storage
├── crypto/     # Argon2id и envelope-шифрование
├── domain/     # Общие DTO и error codes
├── config/     # Конфигурация сервера
├── buildinfo/  # Версия и дата сборки
└── smoke/      # Smoke-test логика
```

---

## Сборка и запуск

### Переменные окружения
Скопируйте `.env.example` для локальной разработки:
```bash
POSTGRES_DB=postgres
POSTGRES_USER=postgres
POSTGRES_PASSWORD=postgres
POSTGRES_PORT=5433
GOPHERSPASS_TEST_POSTGRES_DSN=postgres://postgres:postgres@127.0.0.1:5433/postgres?sslmode=disable
```

### Команды Makefile

| Команда | Описание |
|---------|----------|
| `make dev-up` | Запустить PostgreSQL 16 через Docker Compose (порт 5433) |
| `make dev-down` | Остановить контейнеры |
| `make db-wait` | Дождаться готовности PostgreSQL |
| `make build` | Собрать все бинари в `bin/` |
| `make test` | Запустить `go test ./...` |
| `make test-integration` | Запустить интеграционные тесты сервера |
| `make smoke` | Запустить smoke-тесты против локального PostgreSQL |
| `make fmt` | Отформатировать код (`gofmt`) |

### Быстрый старт
```bash
# 1. Запустить БД
make dev-up
make db-wait

# 2. Собрать проект
make build

# 3. Запустить тесты
make test

# 4. Проверить CLI
go run . help

# 5. Проверить сервер
go run ./cmd/gopherspass-server help
```

---

## Структура контрактов

### HTTP API
- **Контракт:** `docs/contracts/api-v1.md`
- **DTO и ошибки:** `internal/domain/`
- **Тесты handlers:** `internal/server/http_test.go`

### CLI
- **Контракт:** `docs/contracts/cli-usage.md`
- **Команды:** `internal/client/`
- **Справка:** `go run . help`

### Схема данных
- **Миграции:** `migrations/*.sql`
- **Embed:** `migrations/embed.go`

---

## Соглашения по разработке

### Стиль кода
- **Форматирование:** Табы, `gofmt` обязательно
- **Имена:** `MixedCaps` для экспортируемых, `lowerCamelCase` для внутренних
- **Тесты:** Table-driven tests, `t.Parallel()` для независимых случаев
- **Имена тестов:** `TestXxxBehavior` (например, `TestHandlerHealthz`)

### Коммиты
- Короткие заголовки в повелительном наклонении (часто на русском)
- Пример: `Реализовать CLI-команды аутентификации`
- Один коммит = одно изменение

### Pull Request
- Описывать user-visible изменения
- Указывать изменения схемы БД или env vars
- Приводить примеры CLI output или request/response
- Шаги верификации

---

## Документация

### Навигация
| Путь | Описание |
|------|----------|
| `docs/README.md` | Индекс документации |
| `docs/adr/` | Архитектурные решения (ADR) |
| `docs/architecture/overview.md` | Обзор системы |
| `docs/contracts/` | Контракты API и CLI |
| `docs/runbooks/` | Процедуры разработки и эксплуатации |

### Source of Truth
Считайте следующие файлы каноническими источниками истины:
- SQL-схема: `migrations/*.sql`
- HTTP DTO: `internal/domain/`
- CLI логика: `internal/client/`
- Env vars сервера: `cmd/gopherspass-server/main.go`, `gopherspass-server help`

### Границы для AI-агентов
⚠️ **`docs/ai/`** — содержит планы и промпты только для AI. Не читайте эту директорию, если задача явно не касается agent workflows.

---

## Тестирование

### Unit-тесты
```bash
make test
# или
go test ./...
```

### Интеграционные тесты
```bash
make test-integration
# Запускает тесты ./internal/server с GOPHERSPASS_RUN_INTEGRATION=1
```

### Smoke-тесты
```bash
make smoke
# Запускает bin/gopherspass-smoke против локального PostgreSQL
```

---

## Конфигурация для локальной разработки

Ключевые переменные окружения:
- `POSTGRES_DB`, `POSTGRES_USER`, `POSTGRES_PASSWORD`, `POSTGRES_PORT`
- `GOPHERSPASS_TEST_POSTGRES_DSN` — DSN для тестов
- `GOPHERSPASS_SERVER_ADDR` — адрес слушания сервера (по умолчанию `:8080`)

Храните секреты вне репозитория — используйте `.env` (в `.gitignore`) или экспорт в shell.
