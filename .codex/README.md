# Codex Project Configuration

Этот каталог содержит project-scoped конфигурацию Codex для репозитория Gopherspass.

## Files

- [`config.example.toml`](/home/avi/GoProjects/gopherspass/.codex/config.example.toml)
  Пример локального project-scoped конфига Codex для этого репозитория.
- [`AGENT_PROMPT_STYLE.md`](/home/avi/GoProjects/gopherspass/.codex/AGENT_PROMPT_STYLE.md)
  Единый стиль и шаблон для project-scoped custom agents.

## Custom Agents

- [`agents/analyzer.toml`](/home/avi/GoProjects/gopherspass/.codex/agents/analyzer.toml)
  Intake и clarification агент. Проверяет постановку задачи, выявляет missing information и решает, готова ли задача к реализации.
- [`agents/reviewer.toml`](/home/avi/GoProjects/gopherspass/.codex/agents/reviewer.toml)
  Review-only агент для correctness, regressions, behavior risks и missing tests.
- [`agents/security.toml`](/home/avi/GoProjects/gopherspass/.codex/agents/security.toml)
  Security review-only агент для auth, crypto, sessions, TLS, headers и secret-handling risks.
- [`agents/test.toml`](/home/avi/GoProjects/gopherspass/.codex/agents/test.toml)
  Агент для test work: unit, integration и regression verification.
- [`agents/documentation.toml`](/home/avi/GoProjects/gopherspass/.codex/agents/documentation.toml)
  Агент для синхронизации канонической документации с реальным поведением системы.

## Built-in vs Custom

В Codex уже есть built-in агенты:
- `default`
- `worker`
- `explorer`

Project-scoped агенты в этом каталоге не заменяют их без необходимости, а закрывают более узкие роли:
- `analyzer` вместо общего discovery делает task intake и readiness gating
- `reviewer` фиксируется на review
- `security` фиксируется на security review
- `test` фиксируется на verification work
- `documentation` фиксируется на canonical docs updates

## Guidance

- Не добавлять новые custom agents без явной узкой ответственности.
- Не переопределять built-in агента без отдельного осознанного решения.
- Для новых agent prompts использовать [`AGENT_PROMPT_STYLE.md`](/home/avi/GoProjects/gopherspass/.codex/AGENT_PROMPT_STYLE.md).
