## Security Fix Plan

Этот документ задает минимальный контракт на исправление security findings.

Правила чтения:
- Каждый finding закрывается отдельно.
- Обязательными считаются только секции `Required Fix`, `Tests`, `Acceptance Criteria` и `Security Gates`.
- Секция `Out of Scope` нужна, чтобы не раздувать текущую итерацию.
- Если критерий нельзя проверить тестом или явной ручной проверкой, finding не считается закрытым.

### Finding: H-01

#### Root Cause
- type: implementation bug
- explanation: `logout` позволяет переопределить `session.ServerURL` через `--server`, но не проверяет same-origin. В результате bearer token может уйти на чужой origin, а локальная сессия удаляется даже после `401 unauthorized`.

#### Required Fix
- перед выполнением `logout` проверить override через `validateAuthenticatedServerOverride(session.ServerURL, flags.server)`
- использовать для запроса только `session.ServerURL`
- считать logout успешным только при `204 No Content`
- при любой другой ошибке или mismatch не удалять локальную сессию

#### Out of Scope
- удаление `--server` из `logout`
- рефакторинг всех authenticated CLI-команд

#### Code Changes
- [`internal/client/auth_cmd.go`](/home/avi/GoProjects/gopherspass/internal/client/auth_cmd.go): добавить same-origin validation и fail-closed поведение для revoke flow
- [`internal/client/auth_cmd_test.go`](/home/avi/GoProjects/gopherspass/internal/client/auth_cmd_test.go): покрыть success и rejection cases

#### Tests
- `logout --server https://evil.example` не делает HTTP request и не удаляет локальную сессию
- logout удаляет локальную сессию только после `204 No Content`
- same-origin override либо явно разрешен, либо явно запрещен, и это поведение зафиксировано тестом

#### Acceptance Criteria
- bearer token не отправляется на origin, отличный от `session.ServerURL`
- при origin mismatch локальная сессия сохраняется
- при ответе, отличном от `204`, локальная сессия сохраняется

#### Security Gates
- unit test на cross-host rejection обязателен
- unit test на success contract `204 only` обязателен

### Finding: H-02

#### Root Cause
- type: design flaw
- explanation: salt для derive item key зависит только от server URL. Поэтому два пользователя с одинаковым master password на одном сервере получают одинаковый item key.

#### Required Fix
- ввести случайный per-user `encryption_salt`
- генерировать `encryption_salt` при регистрации
- хранить `encryption_salt` на сервере и возвращать клиенту после успешной register/login/auth проверки
- использовать `encryption_salt` в derive key вместо server-only salt
- fail-closed для неизвестной или неподдерживаемой encryption metadata version

#### Out of Scope
- полная миграция KDF
- изменение алгоритма Argon2id
- новая crypto abstraction

#### Code Changes
- [`migrations/001_init.sql`](/home/avi/GoProjects/gopherspass/migrations/001_init.sql): добавить `encryption_salt`
- server auth/store/domain flow: генерировать, хранить и возвращать encryption metadata
- client session / key derivation flow: использовать per-user salt
- [`internal/crypto/password.go`](/home/avi/GoProjects/gopherspass/internal/crypto/password.go): принимать salt как явный вход для derive key

#### Tests
- два пользователя с одинаковым паролем на одном сервере получают разные derived keys
- один и тот же пользователь с тем же salt получает тот же key
- login/register response содержит ожидаемую encryption metadata
- unsupported metadata version приводит к fail-closed поведению

#### Acceptance Criteria
- одинаковый пароль у разных пользователей не приводит к одинаковому item key
- `encryption_salt` всегда non-null и случайный
- клиент не продолжает работу с неизвестной encryption metadata version

#### Security Gates
- schema tests обязательны
- integration tests на user-unique key derivation обязательны
- rollout должен учитывать миграцию и backfill, если схема применяется к существующим данным

### Finding: H-03

#### Root Cause
- type: missing control
- explanation: `http.Server` создается без timeout и header limits, что оставляет сервер без базовой transport-level защиты.

#### Required Fix
- задать `ReadHeaderTimeout`
- задать `ReadTimeout`
- задать `WriteTimeout`
- задать `IdleTimeout`
- задать `MaxHeaderBytes`

#### Out of Scope
- вынос этих параметров в env/config
- динамическая настройка профилей

#### Code Changes
- [`cmd/gopherspass-server/main.go`](/home/avi/GoProjects/gopherspass/cmd/gopherspass-server/main.go): заполнить defensive поля `http.Server`

#### Tests
- тест подтверждает, что server config имеет non-zero timeout values
- тест подтверждает, что `MaxHeaderBytes` задан явно

#### Acceptance Criteria
- публичный `http.Server` не создается с нулевыми timeout fields
- `MaxHeaderBytes` ограничен явным значением

#### Security Gates
- test или lint guard против `http.Server` без timeout fields обязателен

### Finding: H-04

#### Root Cause
- type: missing control
- explanation: auth endpoints не ограничивают частоту запросов, а регистрация проверяет пароль только на non-empty value.

#### Required Fix
- добавить rate limiting для `/register` и `/login`
- добавить отдельную validation policy для registration password
- сохранить uniform auth errors, чтобы ответы не раскрывали существование username

#### Out of Scope
- сложный adaptive throttling
- полноценный audit log
- password strength estimator

#### Code Changes
- [`internal/server/http.go`](/home/avi/GoProjects/gopherspass/internal/server/http.go): разделить validation для login/register и добавить limiter middleware
- [`internal/server/http_test.go`](/home/avi/GoProjects/gopherspass/internal/server/http_test.go): покрыть policy и throttling

#### Tests
- short password rejected on registration
- whitespace-only password rejected on registration
- repeated failed auth attempts получают `429` или эквивалентный throttling response
- login/register responses не различаются по признаку существования username

#### Acceptance Criteria
- registration отклоняет пароль вне policy
- repeated failed attempts получают throttling/backoff
- auth responses не раскрывают существование username

#### Security Gates
- handler tests на password policy обязательны
- handler tests на throttling обязательны
- production rollout не должен отключать rate limiting по умолчанию

### Finding: M-01

#### Root Cause
- type: design flaw
- explanation: session token хранится в БД в raw виде и используется для lookup напрямую. Компрометация БД дает replayable bearer tokens.

#### Required Fix
- хранить в БД только digest токена
- использовать digest для lookup и delete session
- raw token возвращать клиенту только в момент создания session

#### Out of Scope
- split-token design
- HMAC opaque token redesign

#### Code Changes
- schema + session store lifecycle: заменить raw token persistence на digest lookup

#### Tests
- raw token не сохраняется в БД
- get session работает через digest lookup
- delete session работает через digest lookup

#### Acceptance Criteria
- DB dump не содержит replayable bearer tokens
- login по-прежнему возвращает raw token клиенту один раз

#### Security Gates
- schema/store tests, подтверждающие отсутствие raw token persistence, обязательны

### Finding: M-02

#### Root Cause
- type: missing control
- explanation: `--insecure` безусловно включает `InsecureSkipVerify`, что позволяет тихо отключить проверку TLS.

#### Required Fix
- разрешать `--insecure` только при явном opt-in через env или другой согласованный guard
- печатать явное предупреждение в stderr при каждом использовании insecure mode
- не включать `InsecureSkipVerify` без прохождения policy gate

#### Out of Scope
- полноценный custom trust store
- UX вокруг `--ca-cert`, если он не нужен для закрытия текущего риска

#### Code Changes
- client transport + CLI flag policy: добавить policy gate перед `InsecureSkipVerify`

#### Tests
- `--insecure` без opt-in отклоняется
- `--insecure` с opt-in разрешается и печатает warning
- существующие тесты на insecure mode обновлены под новый контракт

#### Acceptance Criteria
- insecure TLS mode нельзя включить молча
- каждое использование insecure mode наблюдаемо

#### Security Gates
- static или unit guard против unconditional `InsecureSkipVerify = true` обязателен

### Finding: M-03

#### Root Cause
- type: missing control
- explanation: в репозитории нет обязательных CI security controls для vulnerability scan, secret scan и dependency hygiene.

#### Required Fix
- добавить CI jobs для `go test ./...`
- добавить CI jobs для `go vet ./...`
- добавить CI jobs для `govulncheck ./...`
- добавить secret scanning
- сделать эти проверки обязательными для merge

#### Out of Scope
- SBOM
- provenance/signing
- dependency bot automation

#### Code Changes
- CI config + docs: описать и включить required security workflows

#### Tests
- при наличии локальной обертки добавить `make security-check` или эквивалентную проверку workflow config

#### Acceptance Criteria
- PR нельзя merge без passing tests, vuln scan и secret scan
- high/critical vulnerability блокирует build или deploy по правилам CI

#### Security Gates
- required PR checks: `go test ./...`, `go vet ./...`, `govulncheck ./...`, secret scan, dependency review
- required build checks: no raw token persistence, no unconditional `InsecureSkipVerify`, no public `http.Server` without timeouts

## Cross-Cutting Follow-Ups
- Централизовать security policy для authenticated origin, TLS transport, auth validation и session handling.
- Ввести versioned security metadata для KDF/session/item flows там, где это реально влияет на compatibility.
- Отдельно закрыть binding metadata к ciphertext: [`internal/crypto/envelope.go`](/home/avi/GoProjects/gopherspass/internal/crypto/envelope.go) использует AEAD без associated data, а [`internal/server/items.go`](/home/avi/GoProjects/gopherspass/internal/server/items.go) хранит metadata отдельно.
- Обновлять [`docs/contracts/api-v1.md`](/home/avi/GoProjects/gopherspass/docs/contracts/api-v1.md), [`docs/architecture/security-model.md`](/home/avi/GoProjects/gopherspass/docs/architecture/security-model.md) и ADR синхронно с кодом, если текущий finding меняет контракт.
