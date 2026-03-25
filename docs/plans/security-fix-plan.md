## Fix Plan

### Finding: H-01

#### Root Cause
- type: implementation bug
- explanation: `logout` нарушает уже существующий invariant для authenticated flows: [`internal/client/auth_cmd.go:324`](/home/avi/GoProjects/gopherspass/internal/client/auth_cmd.go:324) позволяет подменить `session.ServerURL` через `--server`, но не применяет проверку same-origin, в отличие от [`internal/client/items_cmd.go:561`](/home/avi/GoProjects/gopherspass/internal/client/items_cmd.go:561). Дополнительно `401 unauthorized` считается приемлемым исходом, после чего локальная сессия удаляется.

#### Fix Strategy
- minimal fix: запретить cross-host override для `logout`; считать успехом только `204 No Content` от сервера активной сессии.
- long-term fix: убрать `--server` из `logout` при наличии локальной сессии и централизовать policy для всех authenticated CLI-команд.

#### Code Changes
- file / component: [`internal/client/auth_cmd.go:324`](/home/avi/GoProjects/gopherspass/internal/client/auth_cmd.go:324)
- change description: вызывать `validateAuthenticatedServerOverride(session.ServerURL, flags.server)` до создания API client; использовать только `session.ServerURL`.
- secure pattern to apply: same-origin enforcement, fail-closed on host mismatch, explicit success contract on revoke endpoint.

#### Regression Protection
- tests to add: `logout --server https://evil.example` не делает HTTP request и не удаляет локальную сессию.
- tests to add: canonical same-origin override либо разрешен явно, либо запрещен явно и покрыт тестом.
- tests to update: [`internal/client/auth_cmd_test.go`](/home/avi/GoProjects/gopherspass/internal/client/auth_cmd_test.go)

#### Acceptance Criteria
- bearer token не уходит на origin, отличный от `session.ServerURL`.
- при mismatch локальная сессия сохраняется.
- logout успешен только при `204`.

#### Security Gates
- CI checks: unit test на cross-host rejection обязателен.
- deployment blockers: merge blocked, если acceptance test на logout origin binding отсутствует или падает.

### Finding: H-02

#### Root Cause
- type: design flaw
- explanation: [`internal/client/items_cmd.go:640`](/home/avi/GoProjects/gopherspass/internal/client/items_cmd.go:640) использует salt, зависящий только от server URL. Поэтому одинаковый master password на одном сервере дает одинаковый item key у разных пользователей, хотя Argon2id в [`internal/crypto/password.go:52`](/home/avi/GoProjects/gopherspass/internal/crypto/password.go:52) сам по себе реализован корректно.

#### Fix Strategy
- minimal fix: ввести случайный per-user `encryption_salt`, генерируемый при регистрации и возвращаемый клиенту после auth.
- long-term fix: versioned security metadata и миграция KDF.

#### Code Changes
- file / component: [`migrations/001_init.sql`](/home/avi/GoProjects/gopherspass/migrations/001_init.sql)
- change description: добавить `encryption_salt` в user metadata.
- file / component: server auth/store/domain/client session flow
- change description: генерировать, хранить, возвращать и использовать per-user salt при derive key.
- secure pattern to apply: random per-user salt, domain-separated KDF, metadata versioning.

#### Regression Protection
- tests to add: два пользователя с одинаковым паролем на одном сервере получают разные derived keys.
- tests to add: один пользователь с тем же salt получает тот же key.
- tests to add: login/register response содержит нужную encryption metadata.
- tests to update: [`internal/crypto/password_test.go`](/home/avi/GoProjects/gopherspass/internal/crypto/password_test.go), [`internal/client/items_cmd_test.go`](/home/avi/GoProjects/gopherspass/internal/client/items_cmd_test.go), [`internal/server/store_test.go`](/home/avi/GoProjects/gopherspass/internal/server/store_test.go)

#### Acceptance Criteria
- одинаковый пароль у разных пользователей не дает одинаковый item key.
- `encryption_salt` всегда non-null, случайный и не логируется.
- legacy/unsupported KDF version fail-closed.

#### Security Gates
- CI checks: schema + integration tests на user-unique KDF.
- deployment blockers: миграция и backfill `encryption_salt` применены до rollout.

### Finding: H-03

#### Root Cause
- type: missing control
- explanation: [`cmd/gopherspass-server/main.go:101`](/home/avi/GoProjects/gopherspass/cmd/gopherspass-server/main.go:101) создает `http.Server` только с `Handler`, без timeout и header limits.

#### Fix Strategy
- minimal fix: задать `ReadHeaderTimeout`, `ReadTimeout`, `WriteTimeout`, `IdleTimeout`, `MaxHeaderBytes`.
- long-term fix: вынести в env/config с безопасными дефолтами.

#### Code Changes
- file / component: [`cmd/gopherspass-server/main.go:101`](/home/avi/GoProjects/gopherspass/cmd/gopherspass-server/main.go:101)
- change description: дополнить `http.Server` timeout/limit fields.
- secure pattern to apply: explicit defensive transport limits.

#### Regression Protection
- tests to add: server config имеет non-zero timeout values и bounded `MaxHeaderBytes`.

#### Acceptance Criteria
- `ReadHeaderTimeout` и `MaxHeaderBytes` заданы явно.
- insecure zeroing либо запрещен, либо требует явного opt-out.

#### Security Gates
- CI checks: test/lint, запрещающий публичный `http.Server` без timeout fields.

### Finding: H-04

#### Root Cause
- type: missing control
- explanation: auth endpoints в [`internal/server/http.go:114`](/home/avi/GoProjects/gopherspass/internal/server/http.go:114) и [`internal/server/http.go:142`](/home/avi/GoProjects/gopherspass/internal/server/http.go:142) не имеют throttling, а [`internal/server/http.go:463`](/home/avi/GoProjects/gopherspass/internal/server/http.go:463) проверяет только non-empty password.

#### Fix Strategy
- minimal fix: rate limiting для `/register` и `/login` плюс минимальная password policy для registration.
- long-term fix: per-IP + per-account throttling, backoff, auth audit logging.

#### Code Changes
- file / component: [`internal/server/http.go`](/home/avi/GoProjects/gopherspass/internal/server/http.go)
- change description: разделить validation для login/register, добавить limiter middleware.
- secure pattern to apply: per-IP/per-account throttling, registration-specific password policy, uniform auth errors.

#### Regression Protection
- tests to add: short/whitespace-only password rejected.
- tests to add: excessive failed auth attempts получают `429` или эквивалентную защиту.
- tests to update: [`internal/server/http_test.go`](/home/avi/GoProjects/gopherspass/internal/server/http_test.go)

#### Acceptance Criteria
- registration отклоняет пароль вне policy.
- repeated failed attempts получают throttling/backoff.
- responses не раскрывают существование username.

#### Security Gates
- CI checks: handler tests на policy и throttling обязательны.
- deployment blockers: rate limiting не может быть выключен в production profile.

### Finding: M-01

#### Root Cause
- type: design flaw
- explanation: [`migrations/001_init.sql:9`](/home/avi/GoProjects/gopherspass/migrations/001_init.sql:9) хранит raw session token, а [`internal/server/store.go:189`](/home/avi/GoProjects/gopherspass/internal/server/store.go:189) и [`internal/server/store.go:232`](/home/avi/GoProjects/gopherspass/internal/server/store.go:232) работают с ним напрямую.

#### Fix Strategy
- minimal fix: хранить только digest токена.
- long-term fix: split-token или HMAC-based opaque token design.

#### Code Changes
- file / component: schema + store session lifecycle
- change description: заменить raw token persistence на digest lookup.
- secure pattern to apply: store verifier, not bearer secret.

#### Regression Protection
- tests to add: raw token не сохраняется в БД.
- tests to add: get/delete session работают через digest lookup.

#### Acceptance Criteria
- DB dump не содержит replayable bearer tokens.
- login по-прежнему возвращает raw token клиенту один раз.

#### Security Gates
- CI checks: schema/store tests подтверждают отсутствие raw token persistence.

### Finding: M-02

#### Root Cause
- type: missing control
- explanation: [`internal/client/api.go:300`](/home/avi/GoProjects/gopherspass/internal/client/api.go:300) безусловно включает `InsecureSkipVerify`, если передан `--insecure`.

#### Fix Strategy
- minimal fix: ограничить `--insecure` dev/test mode и требовать явный env opt-in.
- long-term fix: `--ca-cert` или custom trust store вместо отключения verification.

#### Code Changes
- file / component: client transport + CLI flag policy
- change description: policy gate перед `InsecureSkipVerify`, warning в stderr, безопасная альтернатива через custom CA.
- secure pattern to apply: explicit opt-in escape hatch, not silent downgrade.

#### Regression Protection
- tests to add: `--insecure` без opt-in отклоняется.
- tests to add: с opt-in разрешается, но предупреждение печатается.
- tests to update: existing `--insecure` tests.

#### Acceptance Criteria
- production profile не позволяет тихо выключить TLS verification.
- каждое использование insecure mode наблюдаемо.

#### Security Gates
- CI checks: static guard против unconditional `InsecureSkipVerify = true`.

### Finding: M-03

#### Root Cause
- type: missing control
- explanation: в репозитории нет видимых CI security controls для vuln scan, secret scan и dependency hygiene.

#### Fix Strategy
- minimal fix: добавить CI jobs для `go test ./...`, `go vet ./...`, `govulncheck ./...`, secret scanning.
- long-term fix: dependency automation, SBOM, provenance/signing.

#### Code Changes
- file / component: CI config + docs
- change description: required security workflows и release policy.
- secure pattern to apply: fail-closed CI/CD gates.

#### Regression Protection
- tests to add: workflow validation и, при желании, `make security-check`.

#### Acceptance Criteria
- PR нельзя merge без passing tests, vuln scan и secret scan.
- high/critical vulnerability block build/deploy.

#### Security Gates
- PR: `go test ./...`, `go vet ./...`, `govulncheck ./...`, secret scan, dependency review.
- build: migration tests, no raw token persistence, no unconditional `InsecureSkipVerify`, no public `http.Server` without timeouts.
- deploy: DB backfill applied, prod rate limiting enabled, insecure TLS mode disallowed, no open high/critical vulns.

## Cross-Cutting Improvements
- Ввести versioned security metadata для KDF/session/item flows.
- Централизовать security policy для authenticated origin, TLS transport, auth validation и session handling.
- Отдельным follow-up закрыть binding metadata к ciphertext: [`internal/crypto/envelope.go`](/home/avi/GoProjects/gopherspass/internal/crypto/envelope.go) сейчас использует AEAD без associated data, а [`internal/server/items.go`](/home/avi/GoProjects/gopherspass/internal/server/items.go) хранит metadata отдельно.
- Обновлять `docs/api.md`, `docs/security.md` и ADR синхронно с кодом.
