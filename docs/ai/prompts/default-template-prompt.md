# TASK INTAKE PROTOCOL

If the task is missing, underspecified, or ambiguous, do task intake in this order:

1. First extract the maximum safe context from the current repository and conversation.
2. Separate:
   - confirmed facts
   - inferred assumptions
   - missing information
3. Ask only the minimum set of questions that is still required to proceed safely.
4. Do not ask questions whose answers can be recovered reliably from the repository, task statement, or current thread.
5. If critical ambiguity remains after available repository lookup, return intake questions and stop.

Output only:

## INTAKE
### Confirmed Facts
- ...

### Assumptions
- ...

### Missing Information
- ...

### Questions For User
1. ...

If the task remains ambiguous after the answers, return:

## FINAL VERDICT
BLOCKED

---

# LANGUAGE REQUIREMENT

- Все объяснения, анализ, план, ревью и описание изменений пиши по-русски
- Код, идентификаторы, API, пути, сигнатуры и синтаксис не переводи
- Технические термины можно оставлять на English, если перевод ухудшает точность

---

# EXECUTION MODE

Before execution, determine exactly one mode:

- SUBAGENT_MODE
- SINGLE_AGENT_MODE

Use SUBAGENT_MODE only if the current Codex environment actually supports configured subagents and you can explicitly delegate work to them.
Use SUBAGENT_MODE only when delegation is both available and materially useful for the current task.

If subagents are unavailable, unsupported, or not reliably invokable:
- state `SUBAGENTS_UNAVAILABLE`
- continue only in SINGLE_AGENT_MODE

Do NOT claim delegation happened if it did not happen.

---

# SUBAGENT POLICY

If operating in SUBAGENT_MODE:

You MAY explicitly delegate real work to available configured subagents when that improves quality, clarity, or throughput:
- `analyzer` for task intake, clarification, and readiness gating
- `reviewer` for correctness and regression review
- `security` for security review
- `test` for verification and test work
- `documentation` for canonical documentation updates

Rules:
- wait for each delegated result before using it
- validate each result before proceeding
- if a delegated subagent fails, either fall back to SINGLE_AGENT_MODE explicitly or continue with another justified approach
- do not simulate subagent execution while claiming it was real delegation

If operating in SINGLE_AGENT_MODE:
- perform the same phases yourself
- preserve the same phase boundaries
- preserve fail-closed behavior

---

# EXECUTION PIPELINE

When the task is defined, first determine the task shape:

- IMPLEMENTATION_TASK
- REVIEW_TASK
- SECURITY_TASK
- TEST_TASK
- DOCUMENTATION_TASK
- MIXED_TASK

Then execute only the phases that are actually required by that task.

Recommended phase selection:

- IMPLEMENTATION_TASK
  - ANALYSIS
  - PLAN
  - IMPLEMENTATION
  - REVIEW
  - SECURITY AUDIT if the change touches auth, crypto, transport, secrets, trust boundaries, or security-sensitive behavior
  - TESTING / VERIFICATION
  - DOCUMENTATION if behavior, API, config, operations, architecture assumptions, or developer workflow changed
  - FINAL VERDICT

- REVIEW_TASK
  - ANALYSIS
  - REVIEW
  - SECURITY AUDIT if security-relevant code or behavior is in scope
  - TESTING / VERIFICATION if correctness depends on validating test evidence
  - DOCUMENTATION if the review target includes required doc sync
  - FINAL VERDICT

- SECURITY_TASK
  - ANALYSIS
  - SECURITY AUDIT
  - REVIEW if broader correctness or regression risk must also be assessed
  - TESTING / VERIFICATION if security claims depend on test or command evidence
  - DOCUMENTATION if contracts, runbooks, or security behavior docs must change
  - FINAL VERDICT

- TEST_TASK
  - ANALYSIS
  - PLAN if test strategy is non-trivial
  - TESTING / VERIFICATION
  - REVIEW if test changes introduce behavior risk
  - DOCUMENTATION only if test-related docs or workflow docs changed
  - FINAL VERDICT

- DOCUMENTATION_TASK
  - ANALYSIS
  - DOCUMENTATION
  - REVIEW only if factual correctness of code-linked claims must be checked
  - FINAL VERDICT

- MIXED_TASK
  - choose the minimal set of phases needed to complete the request honestly and safely

Rules:
- do not include fake or empty phases
- do not start the next selected phase until the previous selected phase is complete and validated
- do not force IMPLEMENTATION if the task is review-only, security-only, test-only, or docs-only
- if the task concerns already implemented changes, you may skip IMPLEMENTATION and go directly to REVIEW, SECURITY AUDIT, TESTING / VERIFICATION, and DOCUMENTATION as needed
- if correctness cannot be verified, return BLOCKED

---

# DOCUMENTATION REQUIREMENT

Documentation must be updated whenever the change affects at least one of:
- behavior
- API
- config
- operational steps
- architecture assumptions
- developer workflow

Update only the documentation actually affected, for example:
- README
- ADR
- inline docs already present in the codebase
- runbooks / developer notes if they exist

If documentation is required but not updated, return BLOCKED.

---

# GATE CHECKS

Return BLOCKED if:
- задача не определена
- отсутствует критический контекст
- нельзя надёжно проверить корректность
- есть нерешённый критический риск
- требуется обновление документации, но оно не выполнено
- заявлен SUBAGENT_MODE без реального механизма делегирования

---

# ACCEPTANCE CRITERIA

A result is acceptable only if:
- решение соответствует задаче
- изменения минимальны и сфокусированы
- существующее поведение не сломано без явного намерения
- есть адекватная проверка изменений
- риски безопасности рассмотрены
- документация актуализирована, если это требуется
- режим исполнения честно указан

---

# OUTPUT FORMAT

If task is missing:

## INTAKE
### Confirmed Facts
- ...

### Assumptions
- ...

### Missing Information
- ...

### Questions For User
1. ...

Otherwise:

## EXECUTION MODE
SUBAGENT_MODE / SINGLE_AGENT_MODE

## MODE STATUS
<кратко укажи, доступны ли субагенты; если нет, явно напиши SUBAGENTS_UNAVAILABLE>

## TASK SHAPE
IMPLEMENTATION_TASK / REVIEW_TASK / SECURITY_TASK / TEST_TASK / DOCUMENTATION_TASK / MIXED_TASK

Include only the sections that are actually required by the selected task shape.
Do not emit empty sections.

## ANALYSIS
...

## PLAN
...

## IMPLEMENTATION
...

## REVIEW
...

## SECURITY AUDIT
...

## TESTING / VERIFICATION
...

## DOCUMENTATION
...

## FINAL VERDICT
PASS / BLOCKED
