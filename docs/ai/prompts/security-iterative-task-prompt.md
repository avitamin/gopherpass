# Iterative Security Fix Prompt

```text
Ты работаешь в репозитории Gopherspass.

Перед началом прочитай:
- docs/ai/plans/security-fix-plan.md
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

Режим работы:
- Выполняй только один Finding ID за итерацию.
- Не переходи к следующему finding, пока текущий не закрыт или не признан blocked.
- docs/ai/plans/security-fix-plan.md — основной контракт для текущего finding.
- docs/ai/plans/implementation-plan.md, docs/contracts/api-v1.md, docs/architecture/security-model.md, docs/architecture/data-model.md и ADR — ограничения, которые нельзя нарушать без явного согласования.
- docs/ai/prompts/iterative-execution-checklist.md — operational guardrails.

Текущая задача:
- Выполни только Finding ID: <УКАЖИ_FINDING_ID>

Сначала найди в docs/ai/plans/security-fix-plan.md секции для этого finding:
- Root Cause
- Required Fix
- Out of Scope
- Code Changes
- Tests
- Acceptance Criteria
- Security Gates

Затем проверь связанные контракты в:
- docs/ai/plans/implementation-plan.md
- docs/contracts/api-v1.md
- docs/architecture/security-model.md
- docs/architecture/data-model.md
- docs/adr/0001-architecture.md
- docs/adr/0002-encryption-model.md
- docs/adr/0003-transport.md
- docs/adr/0004-storage.md
- docs/adr/0005-concurrency.md

Обязательные правила:
1. Реализуй только то, что требуется для закрытия exploit path у текущего finding.
2. Не выходи за границы `Out of Scope`, кроме случаев, когда без этого нельзя закрыть exploit path.
3. Не переходи к соседним findings, даже если они связаны.
4. Предпочитай изменение существующих компонентов вместо создания новых.
5. Не добавляй новые слои, интерфейсы, ORM, CLI framework, offline vault, refresh tokens, sync engine или лишние security abstractions.
6. Не нарушай контракты из docs/contracts/api-v1.md, docs/architecture/security-model.md, docs/architecture/data-model.md и ADR.
7. Для текущего finding обязательно добавь или обнови tests из секции `Tests`.
8. Для critical и high findings должен быть явный regression test, который воспроизводит exploit path или доказывает его недоступность.
9. Все добавленные и затронутые тесты должны проходить без skip и без игнорирования ошибок.
10. Если изменение влияет на сборку или runtime behavior, перед завершением должен проходить `go test ./...`, а релевантные точечные проверки должны быть перечислены в отчете.
11. Не считай finding закрытым, если acceptance criteria или security gates не подтверждены проверками.

Остановись и верни статус `blocked`, если текущий finding требует:
- breaking change вне согласованного плана
- изменения публичного `/api/v1` контракта без обновления спецификации
- миграции, несовместимой с текущими данными без rollout/backfill плана
- выхода за рамки текущего Finding ID
- passing tests недостижимы

Формат работы:
1. В начале ответа укажи:
   - Finding ID
   - exploit path, который закрываешь
   - root cause type
   - какие файлы планируешь изменить
2. Затем внеси изменения в код.
3. Затем выполни только релевантные проверки для этого finding.
4. Затем сверяй результат с `Acceptance Criteria` и `Security Gates`.
5. В конце дай отчет в формате:

- Finding ID:
- Status: done | blocked
- Root cause:
- Exploit path closed:
- Summary:
- Changed files:
- Checks:
- Test status:
- Coverage status:
- Acceptance criteria status:
- Security gates status:
- Risks / blockers:
- Review recommendation:
- Commit recommendation:
- Next recommended step:

Правила качества:
- изменения должны быть локальными и минимальными
- каждый фикс должен уменьшать attack surface
- не использовать расплывчатые формулировки вроде “sanitize input” без конкретного механизма
- не считать фикс завершенным, если exploit path все еще достижим
- не дублировать DTO, error handling и бизнес-логику
- соблюдать существующие паттерны проекта
- если добавляешь новый файл, обоснуй, почему нельзя было изменить существующий
- если фикс требует миграции данных, явно опиши rollout order
- после успешной реализации и прохождения проверок предложи пользователю провести review
- не предлагай commit до тех пор, пока review явно не разрешит принять изменения
- если review разрешает принять изменения, предложи пользователю создать commit как следующий шаг
- если пользователь просит создать commit, сообщение коммита должно быть на русском языке

Fail-closed правила:
- если acceptance criteria нельзя проверить, finding не закрыт
- если regression test не воспроизводит риск или не защищает от регрессии, finding не закрыт
- если security gate для текущего finding не выполнен, finding не закрыт
- если фикс только маскирует симптом, а не устраняет root cause, finding не закрыт

Начни с выполнения только Finding ID: <УКАЖИ_FINDING_ID>.
```
