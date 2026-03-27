# Config Findings

Included severities:

- `high`
- `medium`

## CFG-H-01 — Configuration is implemented through multiple independent loaders with no shared contract layer

- Severity: `high`
- Area: `config-architecture`

Summary:
Server runtime config, smoke-runner config, CLI flags, and persisted CLI session state are all handled separately, without a shared configuration vocabulary or common loading primitives.

Why it matters:
The repository already has multiple configuration models, but the codebase does not express that as a deliberate architecture. This increases drift risk and makes configuration behavior harder to reason about, reuse, and evolve safely.

Evidence:
- [cmd/gopherspass-server/main.go:82](/home/avi/GoProjects/gopherspass/cmd/gopherspass-server/main.go#L82) — server env-only loader
- [internal/smoke/smoke.go:126](/home/avi/GoProjects/gopherspass/internal/smoke/smoke.go#L126) — smoke flag plus env loader
- [internal/client/auth_cmd.go:423](/home/avi/GoProjects/gopherspass/internal/client/auth_cmd.go#L423) — CLI root/common flag parsing
- [internal/client/session.go:23](/home/avi/GoProjects/gopherspass/internal/client/session.go#L23) — persisted session state used as implicit runtime config

Recommendation:
Create a real shared config package for common vocabulary and parsing primitives, while keeping process-specific loaders separate on top of that layer.

## CFG-M-01 — Environment variable names and semantics are scattered across the codebase

- Severity: `medium`
- Area: `env-vocabulary`

Summary:
Environment variable constants are declared in several packages, grouped by local need rather than by a repository-wide configuration model.

Why it matters:
This makes it easier to add or change runtime settings in one execution path and forget to update adjacent tooling, documentation, or validation behavior.

Evidence:
- [cmd/gopherspass-server/main.go:18](/home/avi/GoProjects/gopherspass/cmd/gopherspass-server/main.go#L18) — server env constants
- [internal/smoke/smoke.go:24](/home/avi/GoProjects/gopherspass/internal/smoke/smoke.go#L24) — smoke env constants
- [internal/client/auth_cmd.go:30](/home/avi/GoProjects/gopherspass/internal/client/auth_cmd.go#L30) — CLI insecure TLS opt-in env constant

Recommendation:
Centralize env names and their documented meaning in a shared package or manifest, even if each binary still owns its own loading policy.

## CFG-M-02 — Config parsing and validation are coupled to process orchestration code

- Severity: `medium`
- Area: `separation-of-concerns`

Summary:
Runtime configuration loading is colocated with startup and execution logic rather than isolated into dedicated loader units.

Why it matters:
This makes testing narrower than it could be and makes configuration policy harder to reuse or inspect independently from process lifecycle code.

Evidence:
- [cmd/gopherspass-server/main.go:42](/home/avi/GoProjects/gopherspass/cmd/gopherspass-server/main.go#L42) — process startup mixed with env loading and usage/help handling
- [internal/client/auth_cmd.go:119](/home/avi/GoProjects/gopherspass/internal/client/auth_cmd.go#L119) — command dispatch mixed with flag parsing policy
- [internal/smoke/smoke.go:82](/home/avi/GoProjects/gopherspass/internal/smoke/smoke.go#L82) — entry-point behavior mixed with config loading

Recommendation:
Split config loading into dedicated units that return validated config values, then pass those values into runtime constructors and execution functions.

## CFG-M-03 — Persisted CLI session data behaves like configuration but is not modeled separately from config

- Severity: `medium`
- Area: `config-vs-state`

Summary:
The CLI stores server URL and encryption metadata in the local session file, and later uses them as effective runtime inputs for authenticated commands.

Why it matters:
This is a different category from static config. Treating persisted session context as ordinary config obscures precedence rules and makes the runtime model less explicit.

Evidence:
- [internal/client/session.go:23](/home/avi/GoProjects/gopherspass/internal/client/session.go#L23) — session file schema
- [internal/client/items_cmd.go:517](/home/avi/GoProjects/gopherspass/internal/client/items_cmd.go#L517) — authenticated commands read session state and derive runtime behavior from it
- [internal/client/auth_cmd.go:325](/home/avi/GoProjects/gopherspass/internal/client/auth_cmd.go#L325) — login persists server URL and encryption metadata into session state

Recommendation:
Model persisted CLI session as explicit runtime state or session context, separate from static process configuration and flag/env loading.
