# Security Review — исторический артефакт

Дата артефакта: `2026-03-26`

Важно:
- это point-in-time review снимка репозитория, а не текущий source of truth
- часть находок ниже уже была исправлена в коде в более позднем состоянии репозитория
- текущую архитектуру и контракты нужно читать через `docs/adr/`, `docs/architecture/`, `docs/contracts/` и код

## Critical Findings

No confirmed critical findings in the reviewed repository snapshot.

## High Findings

### H-01. Bearer token can be exfiltrated to an attacker-controlled host via `logout --server`

- Description: `logout` allows overriding the destination server and reuses the active session token without verifying that the override matches the server that issued the session. Other authenticated CLI flows explicitly block cross-host overrides, but `logout` does not.
- Where found:
  - `runLogout` sends the request to `flags.server` when provided: `internal/client/auth_cmd.go:324-379`
  - Authenticated item flows explicitly reject mismatched overrides: `internal/client/items_cmd.go:536-569`
  - The risk is already documented in the design notes: `docs/architecture/security-model.md:152-159`
- How it is exploited: An operator can be tricked into running `gopherspass logout --server https://evil.example`. The CLI sends `Authorization: Bearer <active-token>` to that host. The attacker can reply with a synthetic `401 {"error":"unauthorized"}`, which this code treats as acceptable, and the CLI then deletes the local session, hiding the theft.
- How to fix:
  - Apply the same `validateAuthenticatedServerOverride` check used by item commands to `logout`.
  - Prefer removing `--server` from `logout` entirely once a local session exists.
  - Treat logout success only as `204 No Content` from the original session server.

### H-02. Client-side encryption key derivation uses a server-wide deterministic salt, enabling amortized offline cracking across users

- Description: The item encryption key is derived only from `master password + canonical server URL`. There is no per-user or per-vault secret salt. Users who choose the same master password on the same server derive the same encryption key.
- Where found:
  - Key derivation uses only `canonicalServerURL(serverURL)`: `internal/client/items_cmd.go:640-643`
  - Argon2id derivation itself is correct, but it accepts the caller-provided salt as-is: `internal/crypto/password.go:52-65`
  - The architecture promises server-side compromise resistance for stored ciphertext: `docs/architecture/overview.md:48-67`
- How it is exploited: After a database compromise, an attacker can test one password guess once per server and reuse the derived key against ciphertext from every user on that server. If one user's weak password is recovered, every other user with the same password becomes immediately decryptable. This removes per-user work-factor separation.
- How to fix:
  - Introduce a random per-user encryption salt generated at registration and returned to the client after authentication.
  - Derive the item key from `password + per-user encryption salt` with domain separation distinct from auth hashing.
  - Store the encryption salt as non-secret metadata, or wrap it inside a server-signed user profile response.

### H-03. Internet-facing HTTP server is missing transport-level DoS protections

- Description: The server constructs `http.Server` with only `Handler`. It does not set `ReadHeaderTimeout`, `ReadTimeout`, `WriteTimeout`, `IdleTimeout`, or `MaxHeaderBytes`.
- Where found:
  - `cmd/gopherspass-server/main.go:101-103`
- How it is exploited: A remote client can hold connections open very slowly (slowloris-style), send oversized headers, or pin server goroutines and file descriptors with long-lived partial requests. This is especially relevant because the service exposes auth endpoints and DB-backed handlers.
- How to fix:
  - Configure explicit server timeouts and header limits in `http.Server`.
  - Add `ReadHeaderTimeout` as the minimum baseline, then calibrate `ReadTimeout`, `WriteTimeout`, `IdleTimeout`, and `MaxHeaderBytes` for JSON API traffic.
  - Keep reverse-proxy limits in front, but do not rely on the edge alone.

### H-04. Auth endpoints have no brute-force throttling, and password policy is effectively “non-empty”

- Description: `register` and `login` are exposed directly, without any limiter or backoff. Credential validation only checks that `username` and `password` are non-empty.
- Where found:
  - Auth endpoints are wired directly from the router: `internal/server/http.go:72-97`
  - `handleRegister` and `handleLogin` call only `validateAuthRequest`: `internal/server/http.go:114-177`
  - `validateAuthRequest` accepts any non-empty password, including a single character or whitespace-only values: `internal/server/http.go:463-468`
  - API contract says the password should satisfy a security policy: `docs/contracts/api-v1.md:90-92`
- How it is exploited: An attacker can enumerate candidate passwords online without any application-enforced slowdown, and newly created accounts can use trivially weak master passwords. Combined, this makes credential stuffing and password spraying materially easier.
- How to fix:
  - Add per-IP and per-account rate limiting with exponential backoff on `/api/v1/auth/login` and `/api/v1/auth/register`.
  - Enforce a real password policy for registration, at least minimum length and entropy guidance.
  - Add audit logging and metrics for failed auth attempts.

## Medium Findings

### M-01. Session tokens are stored in plaintext in PostgreSQL

- Description: The session table stores bearer tokens directly, and session lookup is done by raw token value.
- Where found:
  - Session schema uses `token TEXT PRIMARY KEY`: `migrations/001_init.sql:9-13`
  - Session creation stores the raw token: `internal/server/store.go:189-218`
  - Session lookup queries by the raw token: `internal/server/store.go:232-248`
- How it is exploited: Any read access to the `sessions` table immediately yields live bearer tokens that can be replayed until expiry. Even though client-side encryption protects plaintext secrets, stolen tokens still allow vault enumeration, ciphertext exfiltration, destructive writes, and deletion.
- How to fix:
  - Generate a random token, return it to the client once, and store only a keyed hash or SHA-256 digest server-side.
  - Query sessions by hashed token and compare digests in constant time where applicable.
  - Consider binding sessions to additional context and shortening TTL for bearer tokens.

### M-02. TLS verification can be fully disabled by CLI flag, with no production guardrail

- Description: The client clones the default transport and sets `InsecureSkipVerify = true` whenever `--insecure` is passed.
- Where found:
  - `internal/client/api.go:300-309`
  - The docs explicitly allow `--insecure` for self-signed local development: `docs/architecture/security-model.md:129-135`
- How it is exploited: If this flag is used outside local development, any active MITM can impersonate the server, steal the master password during login, steal the bearer token, or inject arbitrary ciphertext back to the client.
- How to fix:
  - Restrict `--insecure` to clearly marked dev/test modes.
  - Emit a loud warning on every use and require an explicit confirmation env var in non-interactive contexts.
  - Prefer custom CA bundles or certificate pinning over disabling verification.

### M-03. Supply-chain verification is manual; no in-repo CI/CD security controls are visible

- Description: The repository pins `go 1.26.0` and a small dependency set, but the repository snapshot contains no CI workflow files, no `govulncheck` integration, and no secret-scanning or dependency-update automation.
- Where found:
  - Toolchain and modules: `go.mod:1-8`
  - Repository-level workflow/config review found only `docker-compose.yml` and no CI manifests
- How it is exploited: Known vulnerable Go/stdlib or module versions can remain in production unnoticed, and committed credentials or insecure build flags would not be automatically caught before release.
- How to fix:
  - Add CI jobs for `go test ./...`, `govulncheck ./...`, secret scanning, and dependency PR automation.
  - Patch the Go toolchain on a defined cadence and treat stdlib updates as security updates.
  - Fail CI on vulnerable modules or disabled checksum verification settings.

## Архитектурные риски

- Trust boundaries in the current design:
  - CLI host and local session file are trusted for token custody: `docs/architecture/overview.md:25-34`, `internal/client/session.go:78-134`
  - TLS edge / certificate validation is a hard boundary between CLI and server: `internal/client/api.go:52-68`, `docs/contracts/api-v1.md:8-15`
  - Server is trusted for AuthN/AuthZ and metadata integrity, but not for secret plaintext: `docs/architecture/overview.md:36-67`
  - PostgreSQL is trusted as the session and ciphertext store: `migrations/001_init.sql:1-26`
- The biggest design weak spot is that ciphertext confidentiality is intentionally protected from server compromise, but ciphertext integrity is still delegated to the server. `EncryptEnvelope` and `DecryptEnvelope` use AEAD with `nil` associated data, so item metadata such as `type`, `id`, and `version` are not cryptographically bound to the ciphertext: `internal/crypto/envelope.go:28-45`, `internal/server/items.go:58-77`.
- Replay remains possible by design because the session model is a plain opaque bearer token with no client binding, no nonce, and no proof-of-possession layer: `docs/architecture/security-model.md:105-158`, `internal/server/http.go:408-426`.
- Data is insufficient to assess edge TLS, reverse-proxy headers, WAF, managed rate limiting, secret storage outside the repo, and deployment-time certificate management. Those controls are not visible in this code snapshot.

## Рекомендации

1. Close the token exfiltration path first: make `logout` same-origin only and add a regression test for cross-host override rejection.
2. Redesign item-key derivation around a per-user random encryption salt before rolling out to multi-user production.
3. Harden the HTTP server baseline with explicit timeouts, header limits, and auth-endpoint throttling.
4. Hash stored session tokens server-side and shorten exposure windows for bearer tokens.
5. Add CI security gates: `govulncheck`, secret scanning, dependency update automation, and a documented Go patch-management policy.
6. For production, replace `--insecure` usage with a custom CA trust path or certificate pinning workflow.
