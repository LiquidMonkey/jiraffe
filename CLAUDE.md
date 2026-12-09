# jiraffe

Go + Bubble Tea TUI that shows a Jira Cloud board as a grouped digest with
"who commented last / waiting on me" signals. Public repo. Usage and config: `README.md`.
Why Go + direct REST: `docs/adr/0001-go-bubbletea-direct-rest.md`.

## Layout

- `cmd/jiraffe` — entry point, flags (`--plain`, `--all`)
- `internal/jira` — REST client + DTOs; `sanitize.go` strips terminal control chars
- `internal/source` — loads a board (config, sprint scope, issues, comments)
- `internal/domain` — issue model, grouping, attention signals, wiki markup
- `internal/ui` — Bubble Tea model (`app.go`), list/detail/search views, keys
- `internal/config`, `internal/browser` — config file, opening issues

## Hard rules

- **Read-only against Jira.** Only GET requests. Never add create/edit/comment/transition
  calls. Never test against a real board with writes.
- **Token from `JIRA_API_TOKEN` only.** Never read it from a file, never log or print it.
  Config rejects unknown keys on purpose (catches a pasted token) — keep that.
- **All Jira text is untrusted.** Every string from Jira (fields, comments, error bodies)
  goes through the sanitizer in `internal/jira` before it reaches the terminal. New
  fields need the same treatment and a test.
- HTTP client follows same-origin redirects only and caps response size. Keep both.
- No personal or client data in commits: fixtures in `internal/jira/testdata` use fake
  names, keys and URLs. Commits use the GitHub no-reply address (set in repo git config).

## Checks

Run before saying a change is done:

```sh
go vet ./...
staticcheck ./...
go test -race ./...
govulncheck ./...
```

`staticcheck` and `govulncheck` live in `~/go/bin` (may not be on `PATH`).
Manual check against a real board needs `JIRA_API_TOKEN` injected via
`pass-cli run --env-file .env`; use `--plain` for non-interactive output.

## Conventions

- Conventional Commits (`feat(ui): …`, `fix(jira): …`).
- New non-trivial design decision → ADR in `docs/adr/` (append-only).
- `tasks/` and `spike/` are local planning/learning files: gitignored, never commit.
- UI tests drive the model through `Update` with key messages (see `internal/ui/app_test.go`);
  Jira client tests use `httptest.Server` with fixture JSON.
