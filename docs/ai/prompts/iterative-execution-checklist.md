# Iterative Execution Checklist

## Per-Iteration Guardrails
- Не создавать новые слои, если достаточно функции или небольшого пакета.
- Не вводить repository/service interfaces без второго реального потребителя.
- Не менять задокументированные URL, status codes и error shape без явного обновления контрактов.
- Не передавать plaintext payload на сервер.
- Не хранить мастер-пароль или derived key на диске.
- Не добавлять offline vault, refresh tokens или sync engine.

## Stop Conditions
- Остановиться и пересогласовать работу, если реализация требует изменить `/api/v1`.
- Остановиться и пересогласовать работу, если PostgreSQL-схема требует breaking change в `docs/architecture/data-model.md`.
- Остановиться и пересогласовать работу, если для CLI требуется внешний framework.

## Done Checks
- `make build`
- `go test ./...`
- все добавленные и затронутые тесты проходят
- покрытие тестами не ниже 70% для MVP
- auth flow соответствует `docs/contracts/api-v1.md`
- item flow соответствует `docs/contracts/api-v1.md`
- security behavior соответствует `docs/architecture/security-model.md`
- concurrency behavior соответствует ADR-0005

## Post-Implementation Flow
- После успешной реализации задачи и прохождения всех проверок агент должен предложить пользователю провести code review.
- До завершения review агент не должен предлагать commit как следующий шаг.
- Если review завершился с `approve` или эквивалентным разрешением на принятие изменений, агент должен предложить пользователю создать commit.
- Если пользователь просит создать commit, сообщение коммита должно быть на русском языке.
- Если review завершился с `request changes` или без достаточного evidence, агент должен вернуться к исправлениям и не предлагать commit.
