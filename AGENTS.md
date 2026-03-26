# Repository Guidelines

## Project Structure & Module Organization
`gopherspass` is a single Go module with two binaries: the CLI at [`main.go`](/home/avi/GoProjects/gopherspass/main.go) and the HTTP server at [`cmd/gopherspass-server/main.go`](/home/avi/GoProjects/gopherspass/cmd/gopherspass-server/main.go). Core packages live under `internal/`: `client/` for CLI flows, `server/` for HTTP handlers and storage, `crypto/` for envelope and password logic, `domain/` for shared DTOs and errors, and `buildinfo/` for version metadata. SQL migrations are in `migrations/`. Design notes and ADRs live in `docs/`.

## Agent Context Boundaries
`docs/ai/` contains AI-only plans and prompts. For Codex work in this repository, treat `docs/ai/` as out of scope by default and do not read or rely on it unless the user explicitly asks for those artifacts or the task is specifically about agent workflows.

## Build, Test, and Development Commands
- `make dev-up` starts PostgreSQL 16 via Docker Compose on port `5433` by default.
- `make db-wait` blocks until PostgreSQL is healthy.
- `make build` builds `bin/gopherspass` and `bin/gopherspass-server` with local Go caches under `.cache/`.
- `make test` runs the full `go test ./...` suite.
- `make test-integration` starts PostgreSQL if needed and reruns integration tests in `./internal/server` with `GOPHERSPASS_RUN_INTEGRATION=1`.
- `go run . help` shows CLI commands; `go run ./cmd/gopherspass-server help` prints server runtime env vars.

## Coding Style & Naming Conventions
Target Go `1.25.4`. Run `gofmt` or `make fmt` before submitting changes. Follow standard Go style: tabs for indentation, mixedCaps for exported names, lowerCamelCase for unexported helpers, and table-driven tests where practical. Keep package boundaries aligned with responsibilities already used in `internal/client`, `internal/server`, and `internal/crypto`.

## Testing Guidelines
Place tests next to the code they cover and use the standard `testing` package. Name tests `TestXxxBehavior`, for example `TestHandlerHealthz` or `TestCommandRunnerGetDecryptsAfterFetch`. Prefer `t.Parallel()` for independent cases. Run `make test` before every PR; use `make test-integration` for changes touching storage, HTTP handlers, or migrations.

## Commit & Pull Request Guidelines
Recent commits use short imperative subjects, often in Russian, such as `Реализовать CLI-команды аутентификации`. Keep commit messages focused on one change. PRs should describe user-visible behavior, call out schema or env var changes, and list verification steps. Include request/response examples or CLI output when the change affects command behavior or API flow.

## Configuration Tips
Local development depends on `POSTGRES_DB`, `POSTGRES_USER`, `POSTGRES_PASSWORD`, `POSTGRES_PORT`, `GOPHERSPASS_POSTGRES_DSN`, and `GOPHERSPASS_SERVER_ADDR`. Keep secrets out of the repository; use local shell exports or an untracked env file.
