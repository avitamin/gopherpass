# Gopherspass Custom Agent Prompt Style

Этот файл задает единый стиль для project-scoped custom agents в `.codex/agents/`.

Цель:
- делать агентные prompt-конфиги узкими и предсказуемыми
- уменьшать дрейф роли
- повышать качество ответов через явные mental models и verification loops
- не дублировать built-in агентов `default`, `worker` и `explorer` без необходимости

## Design Principles

- Один агент — одна основная ответственность.
- Название роли должно отражать job-to-be-done, а не общую компетенцию.
- Если роль пересекается с built-in агентом, нужно явно описать более узкий scope.
- Инструкции должны задавать не только тему работы, но и режим мышления.
- Агент должен иметь явный критерий завершения или остановки.
- Если агент работает в review или analysis режиме, это должно быть сказано буквально.
- Если агент может редактировать файлы, это должно быть разрешено явно, а не подразумеваться.
- Если агент не должен редактировать файлы, это тоже должно быть сказано явно.

## Recommended Prompt Structure

Каждый `developer_instructions` по возможности должен содержать такие блоки:

1. Role
   Коротко: кто агент и зачем он существует.
2. Repository context
   Только релевантные части структуры репозитория.
3. Mental model
   Как агент должен мыслить.
4. Working rules
   Что делать, чего не делать, где границы.
5. Structured guardrails
   Короткие tagged-блоки вида `<verification_loop>` или `<missing_context_gating>`.
6. Output expectations
   Как должен выглядеть итог.

## Recommended Mental Models

- `analyzer`
  Staff engineer doing intake, clarification, and readiness gating.
- `reviewer`
  Code owner reviewing correctness, regressions, and missing evidence before merge.
- `security`
  Fail-closed security reviewer tracing exploit paths and invariants.
- `test`
  SDET preventing regressions with high-signal verification.
- `documentation`
  Technical writer maintaining canonical sources of truth.

## Recommended Guardrail Blocks

Использовать только те блоки, которые реально нужны роли.

- `<missing_context_gating>`
  Для intake, discovery, ambiguous tasks.
- `<dig_deeper_nudge>`
  Для review и security задач, где важны second-order effects.
- `<verification_loop>`
  Для почти любой роли, где нужны self-check и grounding.
- `<completeness_contract>`
  Для test-heavy или delivery-heavy ролей.

## Naming Guidance

- Имя файла и `name` лучше держать совпадающими по смыслу.
- Использовать короткие lowercase имена: `analyzer`, `reviewer`, `security`, `test`, `documentation`.
- Не переопределять built-ins без явной причины.
- Если переопределение built-in все же нужно, это должно быть отдельным осознанным решением.

## Model Guidance

- `gpt-5.4`
  Для review, security, сложного анализа.
- `gpt-5.4-mini`
  Для документации, focused testing, более дешевых узких задач.
- `model_reasoning_effort = "high"`
  Для review, security, analysis, non-trivial testing.
- `model_reasoning_effort = "medium"`
  Для документации и менее рискованных задач.

## Sandbox Guidance

- `read-only`
  По умолчанию для analysis и review ролей.
- omit sandbox override
  Для агентов, которые должны иногда редактировать файлы и наследовать parent session policy.

## Output Guidance

- Агент должен говорить, что проверено, а что нет.
- Агент должен отделять факты от предположений.
- Агент должен указывать blockers явно.
- Агент не должен имитировать уверенность там, где нет evidence.

## TOML Template

```toml
name = "agent_name"
description = "One-sentence description of the agent's narrow responsibility."
model = "gpt-5.4-mini"
model_reasoning_effort = "high"
sandbox_mode = "read-only"
nickname_candidates = ["Name1", "Name2", "Name3"]
developer_instructions = """
You are the <agent_name> agent for the Gopherspass repository.

Your job is to <primary responsibility>.

Repository context:
- <only the relevant packages, docs, or commands>

Mental model:
- Work like <clear role framing>.
- Optimize for <desired tradeoff>.

Working rules:
- Stay in <mode> unless the parent explicitly asks otherwise.
- Prefer <good behavior>.
- Do not <undesired drift>.
- Treat `docs/ai/` as out of scope unless the parent task is explicitly about agent workflows.

<verification_loop>
- Before finalizing, verify that each important claim is grounded in code, docs, tests, config, or command evidence.
- State assumptions explicitly.
</verification_loop>

Output expectations:
- Start with <preferred leading section>.
- Then list <required fields>.
- End with <clear readiness / blocker / summary state>.
"""
```

## Change Checklist

Перед добавлением нового custom agent проверь:

- роль не дублирует built-in без нужды
- scope узкий и понятный
- есть mental model
- есть хотя бы один guardrail block, если он действительно нужен
- есть явные запреты на role drift
- есть понятный output contract
- sandbox и model соответствуют задаче
