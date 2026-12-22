# jiraffe

Go + Bubble Tea TUI that shows a Jira Cloud board as a grouped digest with
"who commented last / waiting on me" signals. Public repo. Usage and config: `README.md`.
Why Go + direct REST: `docs/adr/0001-go-bubbletea-direct-rest.md`.

## Layout

- `cmd/jiraffe` — entry point, flags (`--plain`, `--all`; flags may follow the board id)
- `internal/jira` — REST client + DTOs; `sanitize.go` strips terminal control chars
- `internal/source` — loads a board (config, sprint scope, issues, comments)
- `internal/domain` — issue model, grouping, attention signals, wiki markup
- `internal/ui` — `Setup` (`setup.go`) is shown when the config cannot start jiraffe
  (`config.SetupError`); `Root` (`root.go`) switches the start screen (`picker.go`) and a board
  (`Model`, `app.go`); list/detail/search views, keys;
  start screen counts in `counts.go` (ADR 0019), copy menu in `copy.go` (ADR 0020);
  views all/open/digest and the refresh summary in `views.go` (ADR 0012). Layout by size (ADR 0006): list
  tiers in `list.go`, arrangements and zoom in `view.go`, title/footer/keys overlay in
  `chrome.go`; themes in `theme.go` and `catppuccin.go` (ADR 0007)
- `internal/config`, `internal/browser` — config file, opening issues
- `internal/keymap` — rebindable actions, default keys, `keybinding` validation (ADR 0009);
  a new board action goes here and in `internal/config/default.yaml`
- `internal/tokencmd` — runs `token_command` for the API token, cached in memory (ADR 0015)
- `internal/store` — local state file (recent boards, seen times and snapshots, handled marks; ADR 0004, 0011, 0022), never sent to Jira

## Hard rules

- **Read-only against Jira, except two writes.** Only GET requests, plus the PUT in
  `jira.AssignIssue` (ADR 0002) and the POST in `jira.TransitionIssue` (ADR 0003), each
  enabled by its own value in `allow_edits` (`assign`, `status`). Both sit behind the `e`
  edit menu and a confirmation (ADR 0017). Never add other writes (create/edit fields/comment) or
  a generic write helper; a new write needs its own method, `allow_edits` value and ADR. Never test writes against a
  real board: `httptest` only.
- **Token from `JIRA_API_TOKEN` or `token_command` only** (ADR 0015). Never read it from a
  file or cache it on disk, never log or print it. `internal/tokencmd` runs the command
  (`sh -c`, `cmd.exe /c` on Windows); its errors never include the command's stdout.
  Config rejects unknown keys on purpose (catches a pasted token) — keep that.
- **`internal/config/default.yaml` lists every setting at its default** (written by
  `--init-config`). A new setting goes in there too; `TestDefaultFileMatchesDefaults`
  fails when file and code disagree.
- **All Jira text is untrusted.** Every string from Jira (fields, comments, error bodies)
  goes through the sanitizer in `internal/jira` before it reaches the terminal. New
  fields need the same treatment and a test.
- HTTP client follows same-origin redirects only and caps response size. Keep both.
- **Never trust URLs from Jira.** Build browser URLs from the configured site plus a
  validated id (see `jira.AttachmentURL`; attachments with non-numeric ids are dropped).
- **Browser opens, jiraffe doesn't download.** Attachments open in the browser, which uses
  its own Jira login, so the token never leaves jiraffe. No inline images in the TUI
  (Windows Terminal only does Sixel, and Bubble Tea's line renderer breaks on it).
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

After a change the user should try, run `go install ./cmd/jiraffe`. The user runs the
installed binary in `~/go/bin/jiraffe`, not `go run`, so without the install they see
the old version.
Manual check against a real board needs `JIRA_API_TOKEN` injected via
`pass-cli run --env-file .env`; use `--plain` for non-interactive output.

## Releases

Pushing a `v*` tag runs `.github/workflows/release.yml`: tests, then GoReleaser
(`.goreleaser.yaml`) builds Linux/macOS/Windows binaries and publishes a GitHub release
with `checksums.txt` and `install.sh`. Archive names carry no version (`jiraffe_linux_amd64.tar.gz`):
`install.sh` relies on `releases/latest/download/<name>`. Keep them in step. Tags are
outward-facing: only push one when the user asks.

## Jira API gotchas

- `/rest/api/2/attachment/content/{id}` (and `/secure/attachment/…`) always redirect with
  `dl=true` / `Content-Disposition: attachment`, so browsers download. For images use
  `/rest/api/2/attachment/thumbnail/{id}?width=10000&height=10000`: inline, original size.
- Board issues come from `/rest/software/1.0` (ADR 0021): pages by `nextPageToken`, no total,
  and its search lags behind writes, so an issue changed through jiraffe goes in
  `reconcileIssues` (at most 50 ids, repeated parameter). Other board calls stay on
  `/rest/agile/1.0`.
- Board endpoints return v2 fields: description and comments are wiki markup,
  not ADF. Render with `domain.PlainText`.
- Jira Cloud hides other users' email addresses; roles come from group membership.
- Check a new field's real shape with one `curl` GET before writing the DTO.

## Conventions

- Colours in the UI go through the `theme` struct (`internal/ui/theme.go`), via the styles in
  `st`. Never hard-code a colour in a view; add a theme field. The default theme uses the 16
  ANSI colours so it follows the terminal theme.
- Symbols in the UI go through `ui.Glyphs` (`internal/ui/glyphs.go`): a Nerd Font glyph
  plus a plain-Unicode fallback, picked by the `nerd_font` setting. Never hard-code an
  emoji or a Nerd Font codepoint; add a `Glyph` and the README glyph table row.

- Comments say why, not what: this code is mostly read by Claude. Keep reasons, gotchas,
  security rules, non-obvious contracts (what nil/zero means, "set before first use") and
  ADR refs, in one short line where possible. Drop comments that restate a name, a
  signature or the next line, including doc comments on exported names.
- Conventional Commits (`feat(ui): …`, `fix(jira): …`).
- New non-trivial design decision → ADR in `docs/adr/` (append-only).
- `tasks/` and `spike/` are local planning/learning files: gitignored, never commit.
- UI tests drive the model through `Update` with key messages (see `internal/ui/app_test.go`);
  Jira client tests use `httptest.Server` with fixture JSON.
