# Архитектурный обзор Gopherspass

## Назначение

Gopherspass — клиент-серверный менеджер секретов в одном Go-модуле.

Система состоит из двух бинарей:
- CLI-клиент
- HTTP-сервер

Репозиторий сознательно реализован как модульный монолит без искусственных дополнительных слоев.

## Реальные границы кода

Архитектура опирается на существующие пакеты:
- `main.go` — CLI entrypoint
- `cmd/gopherspass-server` — server entrypoint
- `internal/client` — CLI-команды, локальная сессия, HTTP-клиент
- `internal/server` — HTTP handlers, auth, persistence
- `internal/crypto` — password hashing, item key derivation, envelope encryption
- `internal/domain` — shared DTO и error codes
- `internal/buildinfo` — версия и дата сборки
- `migrations` — SQL source of truth

Подробные границы пакетов описаны в [`package-boundaries.md`](/home/avi/GoProjects/gopherspass/docs/architecture/package-boundaries.md).

## Основные инварианты

- Сервер остаётся source of truth для auth, item metadata и concurrency control.
- Пользовательские секреты шифруются на клиенте до отправки.
- Сервер не должен хранить plaintext пользовательских секретов.
- HTTP API использует `JSON` и префикс `/api/v1`.
- Обновление и удаление элементов используют optimistic concurrency через `version`.

## Ответственность клиента

CLI-клиент отвечает за:
- ввод команд и чувствительных данных
- вызовы `/api/v1`
- вывод ключа шифрования из мастер-пароля и `encryption_metadata`
- локальное шифрование и расшифровку payload
- хранение локальной сессии

Локальная сессия сейчас включает:
- bearer token
- `server_url`
- `encryption_metadata`

## Ответственность сервера

Сервер отвечает за:
- регистрацию и аутентификацию пользователей
- выпуск и отзыв сессий
- хранение ciphertext и метаданных элементов
- авторизацию доступа по владельцу
- проверку версий при изменении данных

Сервер не интерпретирует расшифрованный payload элементов.

## Границы доверия

Серверу доверяется:
- корректная аутентификация пользователей
- контроль доступа
- хранение ciphertext и служебных метаданных
- отклонение конфликтующих изменений

Серверу не доверяется:
- plaintext содержимого секретов
- plaintext пользовательской метаинформации
- мастер-пароль пользователя

Из этого следует, что item payload шифруется на клиенте и приходит на сервер как envelope.

## Ключевые решения

### Клиентское шифрование

Все пользовательские секреты шифруются на клиенте.

Сервер хранит только:
- владельца записи
- тип записи
- ciphertext
- nonce
- version
- timestamps

### Server as source of truth

В MVP не реализуются:
- локальный offline vault
- фоновая синхронизация
- merge engine

Поэтому:
- запись сразу идёт на сервер
- чтение идёт с сервера
- конфликт конкурентных изменений решается через `409 version_conflict`

### HTTP/JSON transport

Транспорт выбран как `HTTP/JSON` под `/api/v1`, потому что он:
- прост для реализации на stdlib
- прозрачен для `httptest`
- хорошо читается разработчиками и AI-агентами в Markdown-контракте

### PostgreSQL storage

PostgreSQL — единственное серверное хранилище в текущем MVP.

SQL-схема и миграции — канонический источник истины для модели данных.

## Сквозные потоки

### Register

1. CLI отправляет `username` и `password` по TLS.
2. Сервер хеширует пароль.
3. Сервер генерирует per-user `encryption_salt`.
4. Сервер возвращает `encryption_metadata`.

### Login

1. CLI отправляет учётные данные.
2. Сервер проверяет пароль.
3. Сервер создаёт opaque session token.
4. CLI сохраняет токен, `server_url` и `encryption_metadata`.

### Create and update item

1. CLI строит plaintext payload.
2. CLI выводит item key из мастер-пароля и `encryption_metadata.salt`.
3. CLI шифрует payload локально.
4. Сервер сохраняет только envelope и метаданные.
5. Update и delete проверяют текущую `version`.

## Сопутствующие документы

- Безопасность и сессии: [`security-model.md`](/home/avi/GoProjects/gopherspass/docs/architecture/security-model.md)
- Модель данных: [`data-model.md`](/home/avi/GoProjects/gopherspass/docs/architecture/data-model.md)
- HTTP-контракт: [`../contracts/api-v1.md`](/home/avi/GoProjects/gopherspass/docs/contracts/api-v1.md)
- CLI-контракт: [`../contracts/cli-usage.md`](/home/avi/GoProjects/gopherspass/docs/contracts/cli-usage.md)

## Явные non-goals

В текущий MVP не входят:
- TUI
- OTP
- protobuf или gRPC
- локальный offline vault
- расшифрованный локальный кэш
- полноценное слияние конфликтов
- прозрачный password rotation с rewrapping данных
