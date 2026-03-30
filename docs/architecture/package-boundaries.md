# Границы пакетов

Этот документ описывает реальные границы кода, которые должна отражать документация.

## Entrypoints

### `main.go`

- CLI entrypoint
- собирает `internal/buildinfo` и `internal/client`
- не содержит доменную логику

### `cmd/gopherspass-server`

- server entrypoint
- читает env vars
- открывает store
- поднимает HTTP server
- не должен дублировать бизнес-логику `internal/server`

## Стабильные пакеты

### `internal/buildinfo`

- версия и дата сборки
- общий пакет для CLI и server binary

### `internal/client`

- CLI grammar
- HTTP client для `/api/v1`
- хранение локальной сессии
- шифрование и расшифровка item payload на клиенте

### `internal/crypto`

- Argon2id для password hashing и item key derivation
- XChaCha20-Poly1305 для envelope-шифрования
- не знает про HTTP, CLI и SQL

### `internal/domain`

- общие DTO для auth и items
- общие error codes
- не знает про transport implementation details вне JSON shape

### `internal/server`

- HTTP routing и middleware
- auth/session lifecycle
- persistence logic поверх PostgreSQL
- применение миграций при открытии store

### `migrations`

- SQL source of truth для серверной схемы
- embed SQL в серверный бинарь

## Правила зависимостей

- `main.go` зависит от `internal/client` и `internal/buildinfo`
- `cmd/gopherspass-server` зависит от `internal/server` и `internal/buildinfo`
- `internal/client` может зависеть от `internal/domain` и `internal/crypto`
- `internal/server` может зависеть от `internal/domain`, `internal/crypto` и `migrations`
- `internal/domain` не должен зависеть от `internal/client` или `internal/server`
- `internal/crypto` не должен зависеть от `internal/client` или `internal/server`

## Документационные последствия

- Документация должна ссылаться на эти пакеты напрямую.
- Не нужно вводить вымышленные слои вроде `service`, `repository`, `application`, если их нет в коде.
- Если появляется новый стабильный пакет, для него нужен `doc.go` и обновление этого документа.

