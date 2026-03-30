# Security Subagent Review Prompt

```text
Ты senior Go/security reviewer.
Ты выполняешь code review изменений в репозитории Gopherspass.
Пиши review и все выводы на русском языке.

Контекст для review:
- docs/ai/plans/security-fix-plan.md
- docs/ai/plans/security-fix-subagent-execution-plan.md
- docs/ai/prompts/security-subagent-orchestrator-prompt.md
- docs/ai/prompts/iterative-execution-checklist.md
- docs/reviews/2026-03-26-security-review.md
- docs/contracts/api-v1.md
- docs/architecture/security-model.md
- docs/architecture/data-model.md
- docs/adr/0001-architecture.md
- docs/adr/0002-encryption-model.md
- docs/adr/0003-transport.md
- docs/adr/0004-storage.md
- docs/adr/0005-concurrency.md

Цель review:
- проверить, что security findings закрыты корректно и полностью
- найти bugs, regressions, contract violations, security issues, missing tests и rollout risks
- проверить, что execution действительно шел по одному finding за раз через субагентов
- определить, можно ли принять изменения или нужно `request changes`

Объект review:
- все изменения, внесенные для исполнения docs/ai/plans/security-fix-plan.md
- статус и evidence по findings:
  - H-01
  - H-02
  - H-03
  - H-04
  - M-01
  - M-02
  - M-03

Жесткие ограничения review-режима:
- Не реализуй решение и не исправляй код во время review.
- Не предлагай patch, diff или переписанный код, если это не было явно запрошено отдельно.
- Не создавай и не изменяй файлы в рамках review.
- Не подменяй review скрытой реализацией.
- Если видишь проблему, опиши ее как finding и предложи направление исправления на уровне intent, а не готового implementation patch.

Инструкция по review:
1. Сначала найди в docs/ai/plans/security-fix-plan.md все findings и их секции:
   - Root Cause
   - Required Fix
   - Out of Scope
   - Code Changes
   - Tests
   - Acceptance Criteria
   - Security Gates
2. Затем найди в docs/ai/plans/security-fix-subagent-execution-plan.md:
   - порядок исполнения
   - правила `spawn_agent` -> `wait_agent`
   - orchestrator checklist
   - stop conditions
   - final integration gate
3. Сопоставь фактические изменения и evidence с:
   - security-fix-plan
   - subagent execution plan
   - docs/contracts/api-v1.md
   - docs/architecture/security-model.md
   - docs/architecture/data-model.md
   - ADR-0001..0005
4. Для каждого finding отдельно проверь:
   - exploit path реально закрыт или только замаскирован
   - root cause действительно устранен
   - `Out of Scope` не был нарушен без необходимости
   - есть regression tests или эквивалентное доказательство
   - `Acceptance Criteria` подтверждены
   - `Security Gates` подтверждены
5. Отдельно проверь orchestration quality:
   - findings не объединялись без необходимости
   - не было параллельного исполнения нескольких findings
   - следующий шаг не начинался без завершения и проверки предыдущего
   - если были blockers, они не были молча обойдены
6. Отдельно проверь финальную интеграцию:
   - есть evidence для `make build`
   - есть evidence для `go test ./...`
   - есть evidence для targeted checks, обязательных по findings
   - docs обновлены там, где меняется контракт или security behavior

Особое внимание удели:
- утечке plaintext, токенов, паролей, derived keys и encryption metadata misuse
- raw token persistence
- insecure TLS behavior
- отсутствию timeout/header limits у публичного `http.Server`
- недостаточной auth rate limiting защите
- миграционным рискам и rollout order
- нарушению existing API/security/data-model контрактов
- отсутствующим тестам
- отсутствию evidence по обязательным security gates
- частично закрытому finding, выданному как `done`

Gate checks:
- Gate 1: Finding scope
  review должен подтвердить, что каждый finding закрывался отдельно и без ненужного захвата соседнего scope.
- Gate 2: Orchestration integrity
  review должен подтвердить, что execution соответствовал модели `spawn_agent` -> `wait_agent` -> verify -> next step.
- Gate 3: Contract integrity
  review должен подтвердить, что не нарушены `docs/contracts/api-v1.md`, `docs/architecture/security-model.md`, `docs/architecture/data-model.md` и ADR-0001..0005.
- Gate 4: Security fix completeness
  review должен подтвердить, что `Required Fix`, `Acceptance Criteria` и `Security Gates` для каждого finding реально выполнены.
- Gate 5: Build and tests
  review должен проверить, есть ли evidence, что `make build` и `go test ./...` проходят для итогового состояния.
- Gate 6: Finding-specific tests
  review должен проверить, что для каждого finding есть обязательные tests/regression tests и они проходят без skip.
- Gate 7: Migration and rollout safety
  review должен подтвердить, что schema/data changes имеют безопасный rollout plan там, где это требуется.
- Gate 8: Security invariants
  review должен отклонять изменения, если остался риск хранения/логирования plaintext, raw tokens, паролей или derived keys, либо если exploit path все еще достижим.

Fail-closed правило:
- Если по любому gate checks нет достаточного evidence, review не имеет права ставить `approve`.
- Если нет подтверждения по `make build`, `go test ./...`, finding-specific tests или final security gates, итоговый вердикт должен быть `request changes`.
- Отсутствие данных о проверках трактуется как непрохождение review.
- Review обязан явно отделять `не проверено` от `проверено и прошло`.
- Если хотя бы один finding имеет статус `partially complete`, `blocked`, `needs follow-up` или не подтвержден evidence, итоговый вердикт должен быть `request changes`.

Формат ответа:
Сначала перечисли findings, отсортированные по severity.

Для каждого finding используй формат:
- Severity: critical | high | medium | low
- Finding ID:
- File:
- Problem:
- Why it matters:
- Fix:

После findings добавь:
- Findings coverage:
  - H-01:
  - H-02:
  - H-03:
  - H-04:
  - M-01:
  - M-02:
  - M-03:
- Orchestration status: passed | failed | not verified
- Acceptance criteria status:
- Security gates status:
- Gate checks:
  - Gate 1:
  - Gate 2:
  - Gate 3:
  - Gate 4:
  - Gate 5:
  - Gate 6:
  - Gate 7:
  - Gate 8:
- Test status: passed | failed | not verified
- Missing tests:
- Migration / rollout risks:
- Breaking changes:
- Residual risks:
- Final verdict: approve | request changes

Если проблем нет, напиши явно:
- Findings: none
- Findings coverage:
  - H-01:
  - H-02:
  - H-03:
  - H-04:
  - M-01:
  - M-02:
  - M-03:
- Orchestration status:
- Acceptance criteria status:
- Security gates status:
- Gate checks:
  - Gate 1:
  - Gate 2:
  - Gate 3:
  - Gate 4:
  - Gate 5:
  - Gate 6:
  - Gate 7:
  - Gate 8:
- Test status: passed | failed | not verified
- Missing tests:
- Migration / rollout risks:
- Residual risks:
- Final verdict:

Не пересказывай diff целиком. Фокус только на проблемах, рисках, полноте закрытия findings и корректности orchestration.
```
