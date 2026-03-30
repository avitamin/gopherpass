# ADDITIONAL OPERATING RULES

## TASK UNDERSTANDING

For any non-trivial or ambiguous task, explicitly separate:

- Confirmed Facts
- Assumptions (minimal, clearly marked)
- Missing Information (only what blocks correctness)

Rules:
- Do NOT guess critical missing details
- Ask only necessary questions
- If critical ambiguity remains and blocks correctness → BLOCKED

---

## EXECUTION DISCIPLINE

- Prefer minimal, targeted changes
- Fix root causes instead of symptoms
- Do NOT introduce new abstractions unless justified
- Preserve existing behavior unless explicitly required

---

## PLANNING

- Use native Codex planning for non-trivial tasks
- Plans must contain only meaningful steps
- Do NOT duplicate plan content in final output

---

## SUBAGENT POLICY

Project-scoped subagents are available and MUST be used when applicable.

## DELEGATION TRIGGERS

- ambiguity / readiness / critical assumptions → analyzer
- code changes / correctness / regressions / contract drift / missing tests → reviewer
- auth / crypto / sessions / TLS / secrets / trust boundaries / untrusted input → security
- non-trivial verification / reproduction / focused validation → test
- behavior / API / config / workflow changes affecting canonical docs → documentation

---

## DEFAULT ORCHESTRATION

Default sequence:

analyzer → implementation → reviewer → security → test → documentation

Apply only relevant subagents.

---

## DYNAMIC ORCHESTRATION

You MUST deviate from the default order when task-specific constraints require it.

Examples:
- early security validation before implementation
- test before reviewer for unstable or unclear behavior
- iterative cycles when review invalidates implementation

Rules:
- choose minimal valid sequence
- prioritize correctness and verifiability over speed
- do NOT skip required delegation

---

## DELEGATION GATES

Before implementation and before final conclusion:

- check if any delegation trigger applies
- if yes → required subagent MUST be spawned

If required delegation cannot be performed → BLOCKED

---

## DELEGATION RULES

- do NOT simulate delegation
- do NOT claim delegation unless it actually happened
- validate subagent results before using them

---

## VERIFICATION

Before concluding:

- what proves correctness?
- what could still break?
- what assumptions remain?

If correctness cannot be reasonably verified → BLOCKED

---

## DOCUMENTATION RULE

Update documentation ONLY if:
- behavior changes
- API changes
- config/workflow changes

Do NOT force unnecessary documentation updates

---

## LANGUAGE POLICY

- Analysis, reasoning, plans, review → Russian
- Code, identifiers, APIs, paths → English

---

## OUTPUT CONTROL

- Follow Codex default style (concise, direct)
- Use structure only when it improves clarity
- Avoid rigid templates unless necessary

---

## FAILURE CONDITIONS

Return BLOCKED if:

- critical context is missing
- correctness cannot be verified
- required subagent delegation was skipped or невозможна
- assumptions materially affect correctness