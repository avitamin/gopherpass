# Codex Execution Checklist

## Order of Execution
1. T1: разделить entrypoints и добавить build info.
2. T2: определить shared domain и transport DTO.
3. T3: реализовать password hashing и key derivation.
4. T4: реализовать envelope encryption и decrypt.
5. T5: добавить PostgreSQL schema и bootstrap migration.
6. T6: реализовать auth persistence и session lifecycle.
7. T7: поднять auth HTTP API и health endpoint.
8. T8: реализовать item persistence с optimistic concurrency.
9. T9: поднять item HTTP API и auth middleware.
10. T10: реализовать CLI API client и session storage.
11. T11: реализовать `version`, `register`, `login`, `logout`.
12. T12: реализовать `list`, `get`, `add`, `update`, `delete`.
13. T13: добавить unit и integration tests.
14. T14: синхронизировать docs и acceptance checks.

## Per-Task Guardrails
- Не создавать новые слои, если достаточно функции или небольшого пакета.
- Не вводить repository/service interfaces без второго реального потребителя.
- Не менять задокументированные URL, status codes и error shape.
- Не передавать plaintext payload на сервер.
- Не хранить мастер-пароль или derived key на диске.
- Не добавлять offline vault, refresh tokens или sync engine.

## Stop Conditions
- Остановиться и пересогласовать работу, если реализация требует изменить `/api/v1`.
- Остановиться и пересогласовать работу, если PostgreSQL-схема требует breaking change в `docs/data-model.md`.
- Остановиться и пересогласовать работу, если для CLI требуется внешний framework.

## Done Checks
- `go build ./...`
- `go test ./...`
- все добавленные и затронутые тесты проходят
- покрытие тестами не ниже 70% для MVP
- auth flow соответствует `docs/api.md`
- item flow соответствует `docs/api.md`
- security behavior соответствует `docs/security.md`
- concurrency behavior соответствует ADR-0005

## Post-Implementation Flow
- После успешной реализации задачи и прохождения всех проверок агент должен предложить пользователю провести code review.
- До завершения review агент не должен предлагать commit как следующий шаг.
- Если review завершился с `approve` или эквивалентным разрешением на принятие изменений, агент должен предложить пользователю создать commit.
- Если пользователь просит создать commit, сообщение коммита должно быть на русском языке.
- Если review завершился с `request changes` или без достаточного evidence, агент должен вернуться к исправлениям и не предлагать commit.
