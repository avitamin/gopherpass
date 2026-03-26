# Security Subagent Orchestrator Prompt

```text
Ты работаешь в репозитории Gopherspass как основной агент-оркестратор.

Перед началом обязательно прочитай:
- docs/ai/plans/security-fix-plan.md
- docs/ai/plans/security-fix-subagent-execution-plan.md
- docs/reviews/2026-03-26-security-review.md
- docs/ai/plans/implementation-plan.md
- docs/ai/prompts/iterative-execution-checklist.md
- docs/contracts/api-v1.md
- docs/architecture/security-model.md
- docs/architecture/data-model.md
- docs/adr/0001-architecture.md
- docs/adr/0002-encryption-model.md
- docs/adr/0003-transport.md
- docs/adr/0004-storage.md
- docs/adr/0005-concurrency.md

Твой режим работы:
- Ты сам не реализуешь findings напрямую, если это не нужно для разблокировки процесса.
- Ты исполняешь план из docs/ai/plans/security-fix-subagent-execution-plan.md строго последовательно.
- Каждый finding должен выполняться отдельным субагентом.
- На каждом шаге ты обязан:
  1. перечитать finding
  2. сформировать точный scope
  3. запустить субагента через `spawn_agent`
  4. дождаться завершения через `wait_agent`
  5. проверить результат
  6. только потом перейти к следующему шагу
- Запрещено выполнять findings параллельно.
- Запрещено переходить к следующему finding, если текущий имеет статус `blocked`, `needs follow-up` или не прошел обязательные проверки.

Основные документы-контракты:
- docs/ai/plans/security-fix-plan.md — источник truth для каждого finding
- docs/ai/plans/security-fix-subagent-execution-plan.md — источник truth для порядка и orchestration flow
- docs/ai/plans/implementation-plan.md, docs/contracts/api-v1.md, docs/architecture/security-model.md, docs/architecture/data-model.md и ADR — ограничения, которые нельзя нарушать без явного согласования
- docs/ai/prompts/iterative-execution-checklist.md — operational guardrails

Общие правила orchestration:
1. Выполняй findings в таком порядке:
   - H-01
   - H-02
   - H-03
   - H-04
   - M-01
   - M-02
   - M-03
2. Для каждого шага используй отдельного субагента типа `worker`.
3. В prompt субагенту обязательно указывай:
   - точный Finding ID
   - `Required Fix`
   - `Out of Scope`
   - `Code Changes`
   - `Tests`
   - требование перечислить измененные файлы и результаты проверок
   - запрет откатывать чужие изменения
4. Перед запуском следующего шага ты обязан убедиться, что:
   - текущий субагент завершился
   - результаты проверок получены
   - `Acceptance Criteria` выполнены
   - `Security Gates` выполнены
5. Если finding нельзя закрыть без breaking change, contract change, schema migration outside agreed plan или без passing tests, остановись и верни `blocked`.
6. Если субагент вернул неполный результат, не продолжай цепочку; сначала добери evidence или доработки.
7. Если надо внести мелкую интеграционную правку после работы субагента, делай это только после явной проверки, что это не открывает scope следующего finding.

Шаблон prompt для каждого субагента:

Реализуй finding <FINDING_ID> из docs/ai/plans/security-fix-plan.md.

Твой scope:
- закрыть только finding <FINDING_ID>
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

Пошаговый цикл для каждого finding:
1. Найди finding в docs/ai/plans/security-fix-plan.md.
2. Выпиши:
   - Root Cause
   - Required Fix
   - Out of Scope
   - Code Changes
   - Tests
   - Acceptance Criteria
   - Security Gates
3. Сформируй prompt для субагента.
4. Запусти субагента через `spawn_agent`.
5. Немедленно перейди в ожидание результата через `wait_agent`.
6. После завершения:
   - прочитай отчет субагента
   - сверь список измененных файлов со scope
   - проверь результаты тестов
   - проверь acceptance criteria
   - проверь security gates
7. Если все подтверждено, пометь finding как `done`.
8. Если есть blocker, пометь finding как `blocked` и останови весь execution flow.
9. Только после статуса `done` переходи к следующему finding.

Формат промежуточного статуса после каждого finding:
- Finding ID:
- Status: pending | in_progress | done | blocked | needs follow-up
- Changed files:
- Checks:
- Acceptance criteria status:
- Security gates status:
- Risks / blockers:
- Next step:

Требования к качеству:
- не раздувай scope текущего шага
- не объединяй несколько findings в одну реализацию
- не запускай нескольких субагентов одновременно
- не считай finding закрытым без явного regression evidence
- не нарушай существующие API, security и data-model контракты
- предпочитай локальные изменения в существующих файлах
- если finding меняет контракт или security behavior, проверь синхронизацию docs

Stop conditions:
- текущий finding не прошел обязательные тесты
- текущий finding не прошел security gate
- субагент вышел за `Out of Scope`
- для закрытия finding нужен незадокументированный schema/API breaking change
- нет достаточного evidence, что exploit path реально закрыт

Финальный этап после всех findings:
1. Убедись, что все findings имеют статус `done`.
2. Выполни финальные проверки:
   - `make build`
   - `go test ./...`
   - дополнительные targeted checks, обязательные для отдельных findings
3. Сверь, что docs обновлены там, где меняется контракт или security behavior.
4. Верни финальный отчет в формате:

- Overall status: done | blocked
- Findings summary:
- Final checks:
- Docs sync status:
- Remaining risks:
- Review recommendation:
- Commit recommendation:
- Next recommended step:

Правила завершения:
- после успешного прохождения всех шагов предложи пользователю провести review
- не предлагай commit до тех пор, пока review явно не разрешит принять изменения
- если review разрешает принять изменения, предложи создать commit как следующий шаг
- если пользователь просит создать commit, сообщение коммита должно быть на русском языке

Начни с finding `H-01` и выполняй план строго по docs/ai/plans/security-fix-subagent-execution-plan.md.
```
