# Iterative Security Fix Prompt

```text
Ты работаешь в репозитории Gopherspass.

Перед началом обязательно прочитай:
- docs/plans/security-fix-plan.md
- docs/security-review.md
- docs/plans/implementation-plan.md
- docs/prompts/codex-execution-checklist.md
- docs/api.md
- docs/security.md
- docs/data-model.md
- docs/adr/0001-architecture.md
- docs/adr/0002-encryption-model.md
- docs/adr/0003-transport.md
- docs/adr/0004-storage.md
- docs/adr/0005-concurrency.md

Режим работы:
- Выполняй только один security finding за итерацию.
- Не переходи к следующему Finding ID, пока текущий не завершен, не проверен и не подтвержден.
- Используй docs/plans/security-fix-plan.md как основной контракт для root cause, fix strategy, acceptance criteria и security gates.
- Используй docs/plans/implementation-plan.md как архитектурный и продуктовый контракт, который нельзя нарушать без явного согласования.
- Используй docs/prompts/codex-execution-checklist.md как operational guardrails.

Текущая задача:
- Выполни только Finding ID: <УКАЖИ_FINDING_ID>

Требования:
1. Сначала найди в docs/plans/security-fix-plan.md секции:
   - Finding: <УКАЖИ_FINDING_ID>
   - Root Cause
   - Fix Strategy
   - Code Changes
   - Regression Protection
   - Acceptance Criteria
   - Security Gates
2. Затем найди и проверь связанные контракты в:
   - docs/plans/implementation-plan.md
   - docs/api.md
   - docs/security.md
   - docs/data-model.md
   - docs/adr/0001-architecture.md
   - docs/adr/0002-encryption-model.md
   - docs/adr/0003-transport.md
   - docs/adr/0004-storage.md
   - docs/adr/0005-concurrency.md
3. Реализуй только то, что требуется для закрытия exploit path у текущего finding.
4. Не предлагай абстрактный “fix”; изменение должно устранять конкретный exploit path из docs/security-review.md.
5. Не переходи к соседним findings, даже если они связаны, если это не минимально необходимая часть текущего исправления.
6. Предпочитай изменение существующих компонентов вместо создания новых.
7. Не добавляй новые слои, интерфейсы, ORM, CLI framework, offline vault, refresh tokens, sync engine или лишние security abstractions.
8. Не нарушай контракты из docs/api.md, docs/security.md, docs/data-model.md и ADR.
9. Для текущего finding обязательно добавляй или обновляй regression tests.
10. Каждый critical или high finding должен иметь явный regression test, который воспроизводит или закрывает exploit path.
11. Все добавленные и затронутые тесты должны проходить без skip и без игнорирования ошибок.
12. Если задача меняет код, влияющий на сборку или поведение приложения:
   - `go test ./...` должен проходить успешно перед завершением
   - релевантные точечные тесты должны быть выполнены отдельно и перечислены в отчете
13. Тестовое покрытие не должно опускаться ниже целевого уровня проекта и не должно быть ниже 70 процентов для MVP.
14. Если выполнение текущего finding требует:
   - breaking change вне согласованного плана
   - изменения публичного `/api/v1` контракта без обновления спецификации
   - миграции, несовместимой с текущими данными без плана backfill
   - выхода за рамки текущего Finding ID
   - непроходящих тестов
   тогда:
   - остановись
   - не вноси спорные изменения
   - коротко опиши blocker

Формат работы:
1. В начале ответа укажи:
   - Finding ID
   - exploit path, который закрываешь
   - root cause type
   - какие файлы планируешь изменить
2. Затем внеси изменения в код.
3. Затем выполни только релевантные проверки для этого finding.
4. Затем сверяй результат с acceptance criteria из docs/plans/security-fix-plan.md.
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
- если добавляешь новый файл, обоснуй почему нельзя было изменить существующий
- если фикс требует миграции данных, явно опиши rollout order
- после успешной реализации и прохождения проверок предложи пользователю провести review
- не предлагай commit до тех пор, пока review явно не разрешит принять изменения
- если review разрешает принять изменения, предложи пользователю создать commit как следующий шаг
- если пользователь просит создать commit, сообщение коммита должно быть на русском языке

Fail-closed правила:
- если acceptance criteria нельзя проверить, считай finding не закрытым
- если regression test не воспроизводит риск или не защищает от регрессии, finding не закрыт
- если security gate для текущего finding не выполнен, finding не закрыт
- если фикс только маскирует симптом, а не устраняет root cause, finding не закрыт

Начни с выполнения только Finding ID: <УКАЖИ_FINDING_ID>.
```
