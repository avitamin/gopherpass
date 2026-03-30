# Iterative Single-Task Prompt

```text
Ты работаешь в репозитории Gopherspass.

Перед началом обязательно прочитай:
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
- Выполняй только одну задачу за итерацию.
- Не переходи к следующей Task ID, пока текущая не завершена и не подтверждена.
- Используй docs/ai/plans/implementation-plan.md как обязательный контракт.
- Используй docs/ai/prompts/iterative-execution-checklist.md как operational guardrails.

Текущая задача:
- Выполни только Task ID: <УКАЖИ_TASK_ID>

Требования:
1. Сначала найди в docs/ai/plans/implementation-plan.md секции:
   - Task ID: <УКАЖИ_TASK_ID>
   - Instruction <УКАЖИ_TASK_ID>
2. Реализуй только то, что требуется для этой задачи.
3. Предпочитай изменение существующих компонентов вместо создания новых.
4. Не добавляй новые слои, интерфейсы, ORM, CLI framework, offline vault, refresh tokens или sync engine.
5. Не нарушай контракты из docs/contracts/api-v1.md, docs/architecture/security-model.md, docs/architecture/data-model.md и ADR.
6. Для любой задачи, которая затрагивает код, добавляй или обновляй тесты, если это необходимо для корректного покрытия измененного поведения.
7. Все добавленные и затронутые тесты должны проходить без skip и без игнорирования ошибок.
8. `go test ./...` должен проходить успешно перед завершением задачи, если задача меняет код, влияющий на сборку или поведение приложения.
9. Тестовое покрытие не должно опускаться ниже целевого уровня проекта и не должно быть ниже 70 процентов для MVP.
10. Если выполнение задачи требует breaking change, выхода за рамки текущей Task ID или не позволяет сохранить passing tests:
   - остановись
   - не вноси спорные изменения
   - коротко опиши blocker

Формат работы:
1. В начале ответа укажи:
   - Task ID
   - Goal
   - какие файлы планируешь изменить
2. Затем внеси изменения в код.
3. Затем выполни только релевантные проверки для этой задачи.
4. В конце дай отчет в формате:

- Task ID:
- Status: done | blocked
- Summary:
- Changed files:
- Checks:
- Test status:
- Coverage status:
- Risks / blockers:
- Review recommendation:
- Commit recommendation:
- Next recommended step:

Правила качества:
- изменения должны быть локальными и минимальными
- не дублируй DTO, error handling и бизнес-логику
- соблюдай существующие паттерны проекта
- если добавляешь новый файл, обоснуй почему нельзя было изменить существующий
- после успешной реализации и прохождения проверок предложи пользователю провести review
- не предлагай commit до тех пор, пока review явно не разрешит принять изменения
- если review разрешает принять изменения, предложи пользователю создать commit как следующий шаг
- если пользователь просит создать commit, сообщение коммита должно быть на русском языке

Начни с выполнения только Task ID: <УКАЖИ_TASK_ID>.
```
