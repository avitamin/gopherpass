# Security Fix Subagent Execution Plan

Этот документ задает порядок исполнения [`security-fix-plan.md`](/home/avi/GoProjects/gopherspass/docs/ai/plans/security-fix-plan.md) в режиме "один finding за раз".

Цель плана:
- для каждого finding запускать отдельного субагента
- не выполнять finding параллельно с другими findings
- ждать завершения субагента перед переходом к следующему шагу
- принимать finding только после явной проверки `Tests`, `Acceptance Criteria` и `Security Gates`

## Execution Contract

### Общие правила
- Основной агент работает как оркестратор.
- Каждый finding исполняется отдельным субагентом типа `worker`.
- На один момент времени активен только один finding.
- Следующий шаг не начинается, пока предыдущий субагент не завершил работу и результат не проверен.
- Если субагент упирается в блокер, основной агент не запускает следующий finding, а сначала снимает блокер или эскалирует решение пользователю.

### Базовый цикл на каждый шаг
1. Открыть соответствующий finding в [`security-fix-plan.md`](/home/avi/GoProjects/gopherspass/docs/ai/plans/security-fix-plan.md).
2. Сформировать для субагента точный scope:
   - только текущий finding
   - только перечисленные `Code Changes`
   - обязательные `Tests`
   - запрет выходить за `Out of Scope`
3. Запустить субагента через `spawn_agent`.
4. Передать ownership по файлам и явно указать, что он не один в кодовой базе и не должен откатывать чужие изменения.
5. Дождаться завершения через `wait_agent`.
6. Проверить результат:
   - изменения соответствуют `Required Fix`
   - пройдены требуемые тесты
   - выполнены `Acceptance Criteria`
   - выполнены `Security Gates`
7. Только после этого переходить к следующему finding.

## Standard Subagent Prompt Template

Использовать для каждого шага следующий шаблон:

```text
Реализуй finding <ID> из docs/ai/plans/security-fix-plan.md.

Твой scope:
- закрыть только finding <ID>
- работать только в рамках Required Fix / Code Changes / Tests
- не выходить за Out of Scope

Твоя ответственность:
- внести изменения в код
- добавить или обновить тесты
- прогнать релевантные проверки
- в финале перечислить измененные файлы и результаты проверок

Ограничения:
- ты не один в кодовой базе; не откатывай чужие изменения
- если видишь конфликт со сторонними правками, адаптируйся, а не откатывай их
- если finding нельзя закрыть без изменения контракта или схемы сверх плана, остановись и явно опиши blocker
```

## Sequential Finding Plan

### Step 1: H-01 logout same-origin enforcement
- Source: [`security-fix-plan.md`](/home/avi/GoProjects/gopherspass/docs/ai/plans/security-fix-plan.md)
- Scope:
  - `internal/client/auth_cmd.go`
  - `internal/client/auth_cmd_test.go`
- Spawn:
  - запустить субагента на finding `H-01`
- Wait:
  - дождаться завершения субагента через `wait_agent`
- Verify:
  - `logout --server https://evil.example` не делает HTTP request и не удаляет локальную сессию
  - локальная сессия удаляется только при `204 No Content`
  - есть unit test на cross-host rejection
  - есть unit test на контракт `204 only`
- Exit criteria:
  - finding `H-01` считается закрытым

### Step 2: H-02 per-user encryption salt
- Source: [`security-fix-plan.md`](/home/avi/GoProjects/gopherspass/docs/ai/plans/security-fix-plan.md)
- Scope:
  - `migrations/001_init.sql`
  - server auth/store/domain flow
  - client session/key derivation flow
  - `internal/crypto/password.go`
- Spawn:
  - запустить субагента на finding `H-02`
- Wait:
  - дождаться завершения субагента через `wait_agent`
- Verify:
  - у разных пользователей с одинаковым паролем на одном сервере разные derived keys
  - у одного пользователя с тем же salt тот же key
  - login/register возвращают encryption metadata
  - неизвестная metadata version приводит к fail-closed
  - пройдены schema tests и integration tests на user-unique key derivation
- Exit criteria:
  - finding `H-02` считается закрытым

### Step 3: H-03 defensive server timeouts
- Source: [`security-fix-plan.md`](/home/avi/GoProjects/gopherspass/docs/ai/plans/security-fix-plan.md)
- Scope:
  - `cmd/gopherspass-server/main.go`
- Spawn:
  - запустить субагента на finding `H-03`
- Wait:
  - дождаться завершения субагента через `wait_agent`
- Verify:
  - `http.Server` создается с non-zero timeout values
  - `MaxHeaderBytes` задан явно
  - есть test или guard против `http.Server` без timeout fields
- Exit criteria:
  - finding `H-03` считается закрытым

### Step 4: H-04 auth throttling and registration password policy
- Source: [`security-fix-plan.md`](/home/avi/GoProjects/gopherspass/docs/ai/plans/security-fix-plan.md)
- Scope:
  - `internal/server/http.go`
  - `internal/server/http_test.go`
- Spawn:
  - запустить субагента на finding `H-04`
- Wait:
  - дождаться завершения субагента через `wait_agent`
- Verify:
  - short password rejected on registration
  - whitespace-only password rejected on registration
  - repeated failed auth attempts получают throttling response
  - login/register не раскрывают существование username
  - handler tests на password policy и throttling присутствуют
- Exit criteria:
  - finding `H-04` считается закрытым

### Step 5: M-01 session token digest persistence
- Source: [`security-fix-plan.md`](/home/avi/GoProjects/gopherspass/docs/ai/plans/security-fix-plan.md)
- Scope:
  - schema + session store lifecycle
- Spawn:
  - запустить субагента на finding `M-01`
- Wait:
  - дождаться завершения субагента через `wait_agent`
- Verify:
  - raw token не сохраняется в БД
  - lookup и delete session работают через digest
  - login по-прежнему возвращает raw token клиенту только один раз
  - есть schema/store tests против raw token persistence
- Exit criteria:
  - finding `M-01` считается закрытым

### Step 6: M-02 gated insecure TLS mode
- Source: [`security-fix-plan.md`](/home/avi/GoProjects/gopherspass/docs/ai/plans/security-fix-plan.md)
- Scope:
  - client transport + CLI flag policy
- Spawn:
  - запустить субагента на finding `M-02`
- Wait:
  - дождаться завершения субагента через `wait_agent`
- Verify:
  - `--insecure` без opt-in отклоняется
  - `--insecure` с opt-in разрешается и печатает warning
  - нет unconditional `InsecureSkipVerify = true`
- Exit criteria:
  - finding `M-02` считается закрытым

### Step 7: M-03 mandatory CI security controls
- Source: [`security-fix-plan.md`](/home/avi/GoProjects/gopherspass/docs/ai/plans/security-fix-plan.md)
- Scope:
  - CI config
  - docs for required workflows
- Spawn:
  - запустить субагента на finding `M-03`
- Wait:
  - дождаться завершения субагента через `wait_agent`
- Verify:
  - CI содержит `go test ./...`
  - CI содержит `go vet ./...`
  - CI содержит `govulncheck ./...`
  - CI содержит secret scan
  - required checks блокируют merge по правилам finding
- Exit criteria:
  - finding `M-03` считается закрытым

## Orchestrator Checklist

Перед запуском каждого шага основной агент обязан:
- перечитать соответствующий finding
- убедиться, что scope не пересекается с незавершенным шагом
- подготовить точный prompt для субагента

После завершения каждого шага основной агент обязан:
- прочитать отчет субагента
- проверить список измененных файлов
- проверить результаты тестов
- сверить итог с `Acceptance Criteria` и `Security Gates`
- зафиксировать статус шага как `done`, `blocked` или `needs follow-up`

## Status Template

Для отслеживания прогресса использовать такой шаблон:

```text
- H-01: pending | in_progress | done | blocked
- H-02: pending | in_progress | done | blocked
- H-03: pending | in_progress | done | blocked
- H-04: pending | in_progress | done | blocked
- M-01: pending | in_progress | done | blocked
- M-02: pending | in_progress | done | blocked
- M-03: pending | in_progress | done | blocked
```

## Stop Conditions

- Не переходить к следующему finding, если текущий не прошел обязательные тесты.
- Не переходить к следующему finding, если по текущему finding остался незакрытый security gate.
- Остановиться и пересогласовать работу, если finding требует change outside documented scope.
- Остановиться и пересогласовать работу, если для закрытия finding нужен schema/API change, который не отражен в связанных docs и ADR.

## Final Integration Gate

После прохождения всех шагов основной агент выполняет финальную интеграционную проверку:
- `make build`
- `go test ./...`
- дополнительные targeted checks, которые были обязательны для отдельных findings

План считается выполненным только если:
- все findings из этого документа имеют статус `done`
- финальные проверки проходят
- изменения в docs синхронизированы там, где finding меняет контракт или security behavior
