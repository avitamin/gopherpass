# Deterministic Implementation Plan for ADR-0001

## 1. Context

- Бизнес-цель: реализовать MVP Gopherspass как клиент-серверный менеджер секретов с единым репозиторием, двумя бинарями и безопасным хранением данных.
- Техническая проблема: перевести ADR модульного монолита в пошаговую реализацию без расползания пакетов, без лишних абстракций и без нарушения уже задокументированных API, security и data-model контрактов.
- Ограничения: один Go-модуль; два бинаря; HTTP/JSON под `/api/v1`; PostgreSQL как единственное серверное хранилище MVP; клиентское шифрование; bearer session token; минимальные зависимости; без offline vault и sync engine.
- Инварианты (нельзя нарушать): сервер не хранит и не логирует plaintext; CLI хранит только session token; сервер остается source of truth; optimistic concurrency обязателен через `version`; API-ошибки имеют единый JSON-формат; типы записей сервера фиксированы как `login_password`, `text`, `binary`, `card`.
- Затронутые области: entrypoints, build metadata, shared domain/DTO, crypto, HTTP server, PostgreSQL schema, CLI-команды, session storage, tests, docs.

---

## 2. Decision Breakdown

### Домены

- Bootstrap и runtime composition
- Shared domain contracts
- Crypto и session security
- Persistence и schema
- HTTP API
- CLI как пользовательский интерфейс
- Testing и документация

### Технические области

- API
- Data
- UI
- Infrastructure
- Integration

### Тип изменений

- feature
- migration

---

## 3. Impact Analysis

### Затронутые компоненты

- `main.go`: преобразование из временного hello-world в CLI entrypoint.
- `cmd/gopherspass-server`: новый серверный бинарь.
- `internal/buildinfo`: общие build metadata для CLI.
- `internal/domain`: единые auth/item/error контракты для клиента и сервера.
- `internal/crypto`: Argon2id, KDF, AEAD-envelope.
- `internal/server`: storage, auth, HTTP handlers, middleware.
- `internal/client`: API client, session file, CLI-команды, форматирование вывода.
- `migrations`: начальная схема PostgreSQL.
- `docs/*`: синхронизация реализации с уже принятыми спецификациями.

### Зависимости

- внутренние: `buildinfo` -> `client`; `domain` -> `client` и `server`; `crypto` -> `client` и `server`; `server` -> PostgreSQL schema.
- внешние: Go stdlib; PostgreSQL driver; `golang.org/x/crypto/argon2`; `golang.org/x/crypto/chacha20poly1305`.

### Риски

- риск: расхождение HTTP-контрактов с `docs/contracts/api-v1.md`
  mitigation: зафиксировать DTO и handler-status codes до написания CLI.
- риск: сервер начнет принимать или логировать plaintext
  mitigation: серверные модели принимают только envelope-поля `type`, `ciphertext`, `nonce`, `version`.
- риск: silent overwrite при update/delete
  mitigation: SQL-операции выполнять с обязательной проверкой `version` и возвращать `409 version_conflict`.
- риск: несовпадение имен CLI-команд и server item types
  mitigation: CLI-команды `login-password` и `file` явно маппить в `login_password` и `binary`.
- риск: слишком раннее усложнение архитектуры
  mitigation: не вводить repository/service interfaces и не добавлять третий бинарь.

### Обратная совместимость

- стратегия: считать `docs/contracts/api-v1.md`, `docs/architecture/security-model.md`, `docs/architecture/data-model.md` и ADR-0001..0005 публичным контрактом MVP; новые изменения реализовывать без изменения URL, error shape, item type enum и семантики `version`.

---

## 4. High-Level Plan

### Epic 1

- Feature: собрать каркас модульного монолита с двумя бинарями, shared contracts и build metadata.

### Epic 2

- Feature: реализовать security foundation: Argon2id, session lifecycle, PostgreSQL schema и auth API.

### Epic 3

- Feature: реализовать CRUD encrypted items с optimistic concurrency и owner-scoped access.

### Epic 4

- Feature: реализовать CLI-клиент, локальное хранение session token, команды управления элементами и тестовое покрытие.

---

## 5. Atomic Tasks

### Task ID: T1

- Goal: разделить entrypoint CLI и сервера, добавить build info.
- Input: `main.go`, ADR-0001, `docs/contracts/cli-usage.md`.
- Output: CLI entrypoint, server entrypoint, shared build metadata.
- Type: modify
- Constraints:
  - изменять существующее по возможности
  - минимальные изменения
  - оставить CLI в корневом `main.go`, сервер вынести в отдельный `cmd/*`
- Acceptance:
  - корневой `main.go` больше не содержит временный hello-world и выступает entrypoint CLI
  - серверный entrypoint существует отдельным бинарем в `cmd/gopherspass-server`
  - build metadata доступны CLI-команде `version`
- Required tests:
  - smoke-check `make build`
- Verification:
  - `make build`
- Reject if:
  - CLI и сервер остаются в одном entrypoint
  - build info нельзя вывести из CLI

### Task ID: T2

- Goal: определить общие domain- и transport-типы для auth, items и errors.
- Input: `docs/contracts/api-v1.md`, `docs/architecture/data-model.md`, `docs/architecture/security-model.md`.
- Output: компилируемый пакет `internal/domain` с DTO и error codes.
- Type: create
- Constraints:
  - изменять существующее по возможности
  - минимальные изменения
  - не смешивать transport DTO и CLI formatting logic
- Acceptance:
  - пакет `internal/domain` содержит DTO для auth и items, покрывающие запросы и ответы из `docs/contracts/api-v1.md`
  - item types и error codes заданы как явные константы
  - transport DTO не содержат CLI-specific formatting logic
- Required tests:
  - compile-check пакета `internal/domain`
- Verification:
  - `go test ./internal/domain`
- Reject if:
  - коды ошибок или item types расходятся с `docs/contracts/api-v1.md`
  - DTO дублируются между клиентом и сервером без причины

### Task ID: T3

- Goal: реализовать серверное хеширование пароля и клиентский вывод ключа на базе Argon2id.
- Input: security requirements, domain auth models.
- Output: функции hash/verify password и derive encryption key.
- Type: create
- Constraints:
  - изменять существующее по возможности
  - минимальные изменения
  - использовать Argon2id без дополнительного crypto abstraction layer
- Acceptance:
  - пакет `internal/crypto` содержит функции хеширования и проверки пароля на базе Argon2id
  - пакет `internal/crypto` содержит детерминированную функцию вывода ключа из мастер-пароля и соли
  - пароль и derived key не сохраняются и не логируются в plaintext
- Required tests:
  - unit test на успешный `HashPassword` и `VerifyPassword`
  - unit test на отказ `VerifyPassword` для неверного пароля
  - unit test на детерминированность `DeriveKey`
- Verification:
  - `go test ./internal/crypto`
- Reject if:
  - используется не Argon2id без нового ADR
  - отсутствует негативный тест на неверный пароль

### Task ID: T4

- Goal: реализовать envelope-шифрование payload через XChaCha20-Poly1305.
- Input: item payload models, derived key, nonce rules.
- Output: encrypt/decrypt helpers и unit tests round-trip.
- Type: create
- Constraints:
  - изменять существующее по возможности
  - минимальные изменения
  - сервер не должен знать структуру plaintext payload
- Acceptance:
  - payload шифруется и расшифровывается через AEAD round-trip без потери данных
  - nonce генерируется криптографически стойко и имеет формат, совместимый с выбранным AEAD
  - helper API работает только с envelope-данными, без knowledge о серверной бизнес-логике
- Required tests:
  - unit test на encrypt/decrypt round-trip
  - unit test на неуспешную расшифровку при неверном ключе или поврежденном ciphertext
  - unit test на корректную длину и генерацию nonce
- Verification:
  - `go test ./internal/crypto`
- Reject if:
  - расшифровка поврежденного ciphertext проходит успешно
  - crypto helper привязывается к конкретному item payload schema

### Task ID: T5

- Goal: добавить начальную PostgreSQL-схему и код ее применения.
- Input: data model, storage ADR.
- Output: bootstrap migration для `users`, `sessions`, `items` и индексов.
- Type: create
- Constraints:
  - изменять существующее по возможности
  - минимальные изменения
  - без ORM и без отдельного migration framework для MVP
- Acceptance:
  - начальная миграция создает таблицы `users`, `sessions`, `items`
  - схема содержит ограничения уникальности и индексы, необходимые для `username`, `token` и owner-scoped item access
  - код bootstrap-применения схемы может накатить миграцию на пустую БД без ручных шагов
- Required tests:
  - integration test или smoke-check применения миграции на пустой PostgreSQL
- Verification:
  - применить `001_init.sql` на пустую БД
  - `go test ./internal/server -run Integration`
- Reject if:
  - схема требует ORM или внешний migration framework
  - отсутствуют таблицы или индексы, требуемые data model

### Task ID: T6

- Goal: реализовать server-side auth persistence и session lifecycle.
- Input: schema, domain auth types, crypto password helpers.
- Output: регистрация пользователя, логин, lookup session, logout, TTL.
- Type: create
- Constraints:
  - изменять существующее по возможности
  - минимальные изменения
  - токен должен быть opaque random value с фиксированным TTL
- Acceptance:
  - сервер умеет создавать пользователя с уникальным `username` и password hash
  - успешный логин создает opaque session token с фиксированным TTL
  - lookup session отбрасывает невалидные, отозванные и просроченные токены
- Required tests:
  - integration test на успешные register и login
  - integration test на duplicate username
  - integration test на logout и expired session
- Verification:
  - `go test ./internal/server -run Integration`
- Reject if:
  - токен предсказуем или выводится из пользовательских данных
  - logout не инвалидирует токен

### Task ID: T7

- Goal: реализовать HTTP endpoints `GET /healthz` и `/api/v1/auth/*`.
- Input: auth store, error contract, transport DTO.
- Output: рабочие handlers register/login/logout и единый JSON error response.
- Type: create
- Constraints:
  - изменять существующее по возможности
  - минимальные изменения
  - строго соблюдать status codes из `docs/contracts/api-v1.md`
- Acceptance:
  - `GET /healthz` возвращает `200` и JSON-статус без зависимости от auth
  - `POST /api/v1/auth/register`, `login`, `logout` возвращают status codes и response body по `docs/contracts/api-v1.md`
  - все не-2xx ответы используют единый формат `{error,message}`
- Required tests:
  - handler tests для `healthz`, `register`, `login`, `logout`
  - negative tests на invalid request и unauthorized
- Verification:
  - `go test ./internal/server`
- Reject if:
  - status codes расходятся с `docs/contracts/api-v1.md`
  - error responses имеют несовместимую форму

### Task ID: T8

- Goal: реализовать persistence для encrypted items с owner scoping и version checks.
- Input: item DTO, schema, concurrency ADR.
- Output: storage methods create/list/get/update/delete.
- Type: create
- Constraints:
  - изменять существующее по возможности
  - минимальные изменения
  - update/delete обязаны проверять `user_id` и `version`
- Acceptance:
  - create создает item с `version = 1` и owner binding по `user_id`
  - list/get возвращают только записи текущего владельца
  - update/delete отклоняют stale version через доменную ошибку конфликта
- Required tests:
  - integration test на create/list/get
  - integration test на stale update и stale delete
  - integration test на owner isolation
- Verification:
  - `go test ./internal/server -run Integration`
- Reject if:
  - update или delete не проверяют `version`
  - пользователь может читать или менять чужой item

### Task ID: T9

- Goal: реализовать auth middleware и HTTP endpoints `/api/v1/items*`.
- Input: item store, session lookup, error contract.
- Output: handlers create/list/get/update/delete для envelope-данных.
- Type: create
- Constraints:
  - изменять существующее по возможности
  - минимальные изменения
  - list не должен возвращать plaintext-derived поля
- Acceptance:
  - все `/api/v1/items*` endpoints требуют валидный bearer token
  - create/list/get/update/delete возвращают тела и status codes по `docs/contracts/api-v1.md`
  - list не раскрывает ciphertext, nonce или plaintext-derived поля, кроме задокументированной safe summary
- Required tests:
  - handler tests на authorized create/list/get/update/delete
  - handler tests на missing token и invalid token
  - handler tests на `409 version_conflict`
- Verification:
  - `go test ./internal/server`
- Reject if:
  - item handlers доступны без auth
  - list возвращает поля вне safe summary

### Task ID: T10

- Goal: реализовать CLI API client и локальное хранение session token.
- Input: HTTP contract, auth semantics, CLI spec.
- Output: HTTP client wrapper, session file read/write/delete, config path resolution.
- Type: create
- Constraints:
  - изменять существующее по возможности
  - минимальные изменения
  - хранить только token и server URL с правами файла `0600`, где поддерживается
- Acceptance:
  - клиент умеет вызывать auth и item endpoints через единый HTTP wrapper
  - session file хранит только token и server URL в пользовательском config directory
  - файл сессии создается с ограниченными правами и удаляется при logout
- Required tests:
  - unit tests на session file read/write/delete
  - unit tests на bearer token injection в HTTP client
- Verification:
  - `go test ./internal/client`
- Reject if:
  - session file хранит мастер-пароль или derived key
  - файл сессии не удаляется при logout

### Task ID: T11

- Goal: реализовать CLI-команды `version`, `register`, `login`, `logout`.
- Input: build info, API client, session storage.
- Output: рабочий auth command flow и предсказуемый текстовый/JSON вывод.
- Type: modify
- Constraints:
  - изменять существующее по возможности
  - минимальные изменения
  - использовать стандартный `flag`, не добавлять CLI framework
- Acceptance:
  - `version` печатает build metadata в предсказуемом формате
  - `register`, `login`, `logout` вызывают соответствующие API flows и возвращают ожидаемые пользовательские сообщения
  - `login` сохраняет session token, `logout` удаляет локальную сессию даже после успешного server-side revoke
- Required tests:
  - unit или smoke tests для `version`
  - CLI tests на `login` и `logout` с проверкой session storage
- Verification:
  - `go test ./internal/client`
  - `make build`
- Reject if:
  - используется внешний CLI framework
  - `login` не сохраняет сессию или `logout` не удаляет ее локально

### Task ID: T12

- Goal: реализовать CLI-команды `list`, `get`, `add`, `update`, `delete`.
- Input: API client, crypto envelope, item payload schemas, CLI spec.
- Output: полная item-оркестрация с локальным encrypt/decrypt и обработкой `version_conflict`.
- Type: create
- Constraints:
  - изменять существующее по возможности
  - минимальные изменения
  - `add file` маппить в server type `binary`, `add login-password` маппить в `login_password`
- Acceptance:
  - `add` и `update` шифруют payload локально до отправки на сервер
  - `get` расшифровывает envelope локально и выводит plaintext только пользователю
  - `list`, `get`, `add`, `update`, `delete` поддерживают все обязательные типы с корректным mapping CLI name -> server type
- Required tests:
  - CLI tests на local encrypt-before-send и decrypt-after-get
  - tests на mapping `file -> binary` и `login-password -> login_password`
  - tests на обработку `version_conflict`
- Verification:
  - `go test ./internal/client`
- Reject if:
  - plaintext отправляется на сервер
  - хотя бы один обязательный item type не поддержан

### Task ID: T13

- Goal: покрыть unit- и integration-тестами security, auth и item flows.
- Input: crypto package, HTTP handlers, PostgreSQL schema.
- Output: unit tests, handler tests, PostgreSQL integration tests на critical paths.
- Type: create
- Constraints:
  - изменять существующее по возможности
  - минимальные изменения
  - покрыть конфликт версий, unauthorized и decrypt round-trip
- Acceptance:
  - тесты покрывают crypto round-trip, auth flow, item CRUD и critical negative paths
  - есть отдельные проверки для unauthorized и `version_conflict`
  - общий тестовый набор проходит и не опускает покрытие ниже порога MVP
- Required tests:
  - unit tests для `internal/crypto`
  - handler tests для `internal/server`
  - PostgreSQL integration tests для auth и items
- Verification:
  - `go test ./...`
  - `go test ./... -cover`
- Reject if:
  - отсутствуют тесты на unauthorized или `version_conflict`
  - покрытие ниже 70 процентов для MVP

### Task ID: T14

- Goal: синхронизировать документацию и финальные acceptance checks.
- Input: реализованный код, existing docs.
- Output: обновленные docs, команды проверки, покрытие не ниже целевого.
- Type: modify
- Constraints:
  - изменять существующее по возможности
  - минимальные изменения
  - не переписывать ADR, только выровнять реализацию и эксплуатационные инструкции
- Acceptance:
  - docs отражают фактические команды запуска, тестирования и основные runtime assumptions
  - документация не противоречит реализованным API, CLI и security behavior
  - финальные acceptance checks и команды воспроизводимы на чистом checkout
- Required tests:
  - `go test ./...`
  - smoke-check команд из документации
- Verification:
  - `go test ./...`
  - вручную пройти documented bootstrap steps
- Reject if:
  - docs противоречат коду
  - acceptance steps нельзя воспроизвести по документации

---

## 6. Codex Instructions

### Instruction T1

1. Найти `main.go`.
2. Изменить: заменить временный `Hello, gopherspass!` на CLI-dispatch и вызов `version`.
3. Добавить: `cmd/gopherspass-server/main.go` и `internal/buildinfo/buildinfo.go`.
4. Проверить:
   - нет breaking changes
   - соблюдены существующие паттерны
   - нет дублирования

Формат результата:

- patch / diff / конкретные изменения

### Instruction T2

1. Найти `docs/contracts/api-v1.md` и `docs/architecture/data-model.md`.
2. Изменить: ввести единый пакет типов в `internal/domain/auth.go`, `internal/domain/item.go`, `internal/domain/errors.go`.
3. Добавить: константы item types, error codes, request/response DTO для auth и items.
4. Проверить:
   - нет breaking changes
   - соблюдены существующие паттерны
   - нет дублирования

Формат результата:

- patch / diff / конкретные изменения

### Instruction T3

1. Найти будущий crypto package в `internal/crypto/password.go`.
2. Изменить: реализовать `HashPassword`, `VerifyPassword`, `DeriveKey`.
3. Добавить: `internal/crypto/password_test.go` с тестами на hash/verify и детерминированный KDF.
4. Проверить:
   - нет breaking changes
   - соблюдены существующие паттерны
   - нет дублирования

Формат результата:

- patch / diff / конкретные изменения

### Instruction T4

1. Найти `internal/crypto/envelope.go`.
2. Изменить: реализовать AEAD encrypt/decrypt, random nonce generation и base64-safe helpers.
3. Добавить: `internal/crypto/envelope_test.go`.
4. Проверить:
   - нет breaking changes
   - соблюдены существующие паттерны
   - нет дублирования

Формат результата:

- patch / diff / конкретные изменения

### Instruction T5

1. Найти или создать миграции в `migrations/001_init.sql`.
2. Изменить: описать таблицы `users`, `sessions`, `items`, уникальность `username`, индексы по `token` и `(user_id, id)`.
3. Добавить: минимальный migration runner в `internal/server/store.go` или отдельный helper рядом.
4. Проверить:
   - нет breaking changes
   - соблюдены существующие паттерны
   - нет дублирования

Формат результата:

- patch / diff / конкретные изменения

### Instruction T6

1. Найти `internal/server/store.go` и `internal/server/auth.go`.
2. Изменить: добавить SQL-операции `CreateUser`, `AuthenticateUser`, `CreateSession`, `GetSession`, `DeleteSession`.
3. Добавить: генерацию opaque token и фиксированный session TTL.
4. Проверить:
   - нет breaking changes
   - соблюдены существующие паттерны
   - нет дублирования

Формат результата:

- patch / diff / конкретные изменения

### Instruction T7

1. Найти `internal/server/http.go` и `internal/server/auth.go`.
2. Изменить: реализовать router для `/healthz`, `/api/v1/auth/register`, `/api/v1/auth/login`, `/api/v1/auth/logout`.
3. Добавить: единый encoder для success/error JSON и request validation.
4. Проверить:
   - нет breaking changes
   - соблюдены существующие паттерны
   - нет дублирования

Формат результата:

- patch / diff / конкретные изменения

### Instruction T8

1. Найти `internal/server/items.go`.
2. Изменить: реализовать SQL CRUD для items с owner scope и `version` checks.
3. Добавить: возврат `version_conflict` при stale update/delete и физическое удаление для MVP.
4. Проверить:
   - нет breaking changes
   - соблюдены существующие паттерны
   - нет дублирования

Формат результата:

- patch / diff / конкретные изменения

### Instruction T9

1. Найти `internal/server/http.go` и `internal/server/items.go`.
2. Изменить: добавить bearer auth middleware и handlers для `POST/GET/PUT/DELETE /api/v1/items`.
3. Добавить: разбор query `version` для delete и path param `{id}` для get/update/delete.
4. Проверить:
   - нет breaking changes
   - соблюдены существующие паттерны
   - нет дублирования

Формат результата:

- patch / diff / конкретные изменения

### Instruction T10

1. Найти `internal/client/api.go` и `internal/client/session.go`.
2. Изменить: реализовать HTTP client с base URL, timeout, optional insecure TLS и bearer token injection.
3. Добавить: session file format, config-dir path resolution, delete-on-logout.
4. Проверить:
   - нет breaking changes
   - соблюдены существующие паттерны
   - нет дублирования

Формат результата:

- patch / diff / конкретные изменения

### Instruction T11

1. Найти `main.go` и `internal/client/auth_cmd.go`.
2. Изменить: реализовать `version`, `register`, `login`, `logout` через стандартный `flag`.
3. Добавить: безопасный ввод пароля и текстовый/JSON output mode.
4. Проверить:
   - нет breaking changes
   - соблюдены существующие паттерны
   - нет дублирования

Формат результата:

- patch / diff / конкретные изменения

### Instruction T12

1. Найти `internal/client/items_cmd.go` и `internal/client/format.go`.
2. Изменить: реализовать `list`, `get`, `add`, `update`, `delete` для `login-password`, `text`, `card`, `file`.
3. Добавить: payload builders, local encrypt/decrypt flow и mapping `file -> binary`, `login-password -> login_password`.
4. Проверить:
   - нет breaking changes
   - соблюдены существующие паттерны
   - нет дублирования

Формат результата:

- patch / diff / конкретные изменения

### Instruction T13

1. Найти тестовые файлы рядом с пакетами `crypto`, `server`, `client`.
2. Изменить: добавить unit tests для crypto и handler tests через `httptest`.
3. Добавить: PostgreSQL integration tests для register/login/logout, create/get/update/delete item, version conflict.
4. Проверить:
   - нет breaking changes
   - соблюдены существующие паттерны
   - нет дублирования

Формат результата:

- patch / diff / конкретные изменения

### Instruction T14

1. Найти `docs/contracts/cli-usage.md`, `docs/contracts/api-v1.md`, `docs/architecture/security-model.md`.
2. Изменить: обновить документацию по фактическим именам файлов, командам запуска и тестовым командам.
3. Добавить: короткий раздел с bootstrap-порядком запуска сервера и CLI.
4. Проверить:
   - нет breaking changes
   - соблюдены существующие паттерны
   - нет дублирования

Формат результата:

- patch / diff / конкретные изменения

---

## 7. Validation

### Тесты

- unit: `go test ./internal/crypto ./internal/domain ./internal/client`
- integration: `go test ./internal/server -run Integration` на PostgreSQL test database; `go test ./... -cover`

### Acceptance Criteria

- [ ] `make build` собирает `./bin/gopherspass` и `./bin/gopherspass-server`
- [ ] сервер поднимает `GET /healthz` и `POST /api/v1/auth/*`
- [ ] регистрация, логин и logout работают по documented status codes
- [ ] сервер хранит только envelope-поля и метаданные, без plaintext payload
- [ ] CRUD items работает для всех обязательных типов
- [ ] `PUT /items/{id}` и `DELETE /items/{id}?version=` отклоняют устаревшую версию через `409`
- [ ] CLI локально шифрует перед `add/update` и локально расшифровывает после `get`
- [ ] локальный session token удаляется при logout
- [ ] формат ошибок API соответствует `{error,message}`
- [ ] все добавленные и затронутые тесты проходят без skip и без игнорирования ошибок
- [ ] `go test ./...` проходит успешно
- [ ] тестовое покрытие не ниже целевого уровня проекта и не ниже 70 процентов для MVP

### Definition of Done

- код компилируется
- все тесты проходят
- тестовое покрытие соответствует acceptance criteria
- требования выполнены

---

## 8. Migration (если применимо)

### Шаги

1. Создать пустую PostgreSQL database для окружения MVP.
2. Применить bootstrap migration `001_init.sql`.
3. Запустить server binary с DSN и проверить `GET /healthz`.
4. Выполнить smoke flow: `register -> login -> add -> list -> get -> update -> delete -> logout`.

### Rollback

- стратегия отката: откатывать коммиты в обратном порядке T14 -> T1; если окружение disposable и данных нет, удалить таблицы `sessions`, `items`, `users`; если данные уже есть, не удалять схему, а откатить только бинарь до совместимой версии без изменения публичного API.

---

## 9. Constraints for Codex

- Предпочитай изменение существующих компонентов вместо создания новых.
- Избегай переусложнения.
- Делай решения локальными и минимальными.
- Не добавляй новые слои без необходимости.
- Используй `flag`, `net/http`, `database/sql` и stdlib по умолчанию.
- Не добавляй ORM, CLI framework, repository/service interfaces и event-driven механику в MVP.
- Не меняй `/api/v1`, error contract, session model и semantics `version` без явного нового ADR.
