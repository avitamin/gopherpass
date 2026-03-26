# Implementation Sequence

Этот документ задает рекомендуемый порядок выполнения задач из `docs/ai/plans/implementation-plan.md`.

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
