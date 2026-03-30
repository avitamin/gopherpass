# Duplication Findings

Included severities:

- `high`
- `medium`

## DUP-H-01 — Item type behavior is duplicated across multiple switches and payload definitions

- Severity: `high`
- Area: `item-type-handling`
- Status: `addressed` by centralized item type descriptors in `internal/client/item_type_registry.go` and shared type validation in `internal/domain/item.go`

Summary:
The same business concept, item type handling, is implemented in multiple places in the CLI and server. Adding or changing an item type requires coordinated edits across parsing, decoding, update logic, formatting, and server-side validation.

Why it matters:
This creates change amplification and raises the probability of contract drift, partial feature rollout, and inconsistent behavior between read, write, and update flows.

Evidence:
- [internal/client/items_cmd.go:311](/home/avi/GoProjects/gopherspass/internal/client/items_cmd.go#L311) — CLI add-command dispatch by item type
- [internal/client/items_cmd.go:681](/home/avi/GoProjects/gopherspass/internal/client/items_cmd.go#L681) — CLI decrypted payload decoding by item type
- [internal/client/items_cmd.go:739](/home/avi/GoProjects/gopherspass/internal/client/items_cmd.go#L739) — CLI update payload reconstruction by item type
- [internal/client/format.go:11](/home/avi/GoProjects/gopherspass/internal/client/format.go#L11) — item payload structs and text formatting logic
- [internal/server/items.go:247](/home/avi/GoProjects/gopherspass/internal/server/items.go#L247) — server item type validation
- [internal/domain/item.go:5](/home/avi/GoProjects/gopherspass/internal/domain/item.go#L5) — shared item type constants

Recommendation:
Introduce a single registry or codec layer for item kinds with explicit operations such as `encode`, `decode`, `validate`, `apply-update`, and `format`.

## DUP-H-02 — HTTP routes and method contracts are defined independently in client and server

- Severity: `high`
- Area: `api-contract`
- Status: `addressed` by shared contract definitions in `internal/domain/http_contract.go`

Summary:
The API surface is handwritten in the client and server separately. Route paths, HTTP methods, and expected status codes are repeated instead of being described through one shared contract abstraction.

Why it matters:
This makes API evolution fragile. Renaming a path, changing a method, or adjusting status semantics requires synchronized edits in multiple packages with no single compile-time source of truth.

Evidence:
- [internal/client/api.go:117](/home/avi/GoProjects/gopherspass/internal/client/api.go#L117) — client auth/register endpoint definition
- [internal/client/api.go:139](/home/avi/GoProjects/gopherspass/internal/client/api.go#L139) — client item collection endpoint definition
- [internal/client/api.go:157](/home/avi/GoProjects/gopherspass/internal/client/api.go#L157) — client item resource endpoint definition
- [internal/server/http.go:19](/home/avi/GoProjects/gopherspass/internal/server/http.go#L19) — server path constants
- [internal/server/http.go:81](/home/avi/GoProjects/gopherspass/internal/server/http.go#L81) — server route dispatch

Recommendation:
Extract shared endpoint descriptors or a small contract package that centralizes route paths, methods, and success/error expectations.

## DUP-M-01 — Encryption metadata validation is duplicated between client and server

- Severity: `medium`
- Area: `encryption-metadata`
- Status: `open`

Summary:
Validation of encryption metadata version and salt presence is implemented more than once, with nearly identical rules and messages.

Why it matters:
This is a shared domain invariant, not a boundary-specific rule. Duplicating it invites drift when metadata versions or validation rules evolve.

Evidence:
- [internal/client/items_cmd.go:654](/home/avi/GoProjects/gopherspass/internal/client/items_cmd.go#L654) — CLI validation before key derivation and session usage
- [internal/server/http.go:346](/home/avi/GoProjects/gopherspass/internal/server/http.go#L346) — server validation before returning metadata to clients

Recommendation:
Move encryption metadata validation into a shared domain-level helper with one canonical implementation.

## DUP-M-02 — Strict JSON decoding rules are reimplemented in several places

- Severity: `medium`
- Area: `json-decoding`
- Status: `addressed` by shared strict JSON decoder helpers in `internal/domain/json.go`

Summary:
Multiple packages implement their own strict JSON decoding with unknown-field rejection and single-object enforcement.

Why it matters:
These implementations are conceptually the same infrastructure policy, but they already differ in surrounding behavior and error text. Over time this tends to fragment request, response, and file parsing semantics.

Evidence:
- [internal/server/http.go:557](/home/avi/GoProjects/gopherspass/internal/server/http.go#L557) — request JSON decoding
- [internal/client/api.go:272](/home/avi/GoProjects/gopherspass/internal/client/api.go#L272) — response JSON decoding
- [internal/client/session.go:58](/home/avi/GoProjects/gopherspass/internal/client/session.go#L58) — session file JSON decoding

Recommendation:
Introduce small shared helpers for strict JSON decoding where behavior should match, while keeping boundary-specific error wrapping local.

## DUP-M-03 — CLI command flows repeat the same orchestration pattern across commands

- Severity: `medium`
- Area: `cli-command-orchestration`
- Status: `addressed` by shared command pipeline helpers in `internal/client/command_pipeline.go`

Summary:
Many CLI commands repeat the same sequence: parse flags, validate input, build client, map errors, and write output. The flows are structurally similar but remain handwritten for each command.

Why it matters:
This increases maintenance cost and makes behavior consistency depend on discipline rather than on an explicit command abstraction.

Evidence:
- [internal/client/auth_cmd.go:195](/home/avi/GoProjects/gopherspass/internal/client/auth_cmd.go#L195) — register command pipeline
- [internal/client/auth_cmd.go:263](/home/avi/GoProjects/gopherspass/internal/client/auth_cmd.go#L263) — login command pipeline
- [internal/client/auth_cmd.go:344](/home/avi/GoProjects/gopherspass/internal/client/auth_cmd.go#L344) — logout command pipeline
- [internal/client/items_cmd.go:63](/home/avi/GoProjects/gopherspass/internal/client/items_cmd.go#L63) — list command pipeline
- [internal/client/items_cmd.go:165](/home/avi/GoProjects/gopherspass/internal/client/items_cmd.go#L165) — update command pipeline

Recommendation:
Consider a small command registry or reusable command execution skeleton so that validation, authenticated-client setup, and output handling are standardized.
