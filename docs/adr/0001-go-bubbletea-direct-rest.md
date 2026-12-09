# 0001. Go + Bubble Tea TUI calling Jira Cloud REST directly

Date: 2026-12-09

## Status

Accepted

## Context

Jira's web board shows every card at once. Working a project means clicking through cards to see whether each is still active and whether the PO or an internal colleague gave feedback. We want a quick-to-scan digest of a board in the terminal.

Options considered:

1. Existing tool `ankitpokhrel/jira-cli`: no build, but fixed layout and no "who replied last" signal.
2. Python + Textual: gentlest learning curve for a first TUI.
3. Go + Bubble Tea (charmbracelet): single static binary, strong TUI ecosystem, steeper learning curve (Elm-style model/update/view).
4. Static Markdown/HTML report: cheapest, no interactivity.

For data access: the Atlassian MCP connector only works inside Claude, so a standalone binary cannot use it.

## Decision

Build a Go + Bubble Tea TUI (`jtui`) that calls Jira Cloud REST (`/rest/agile/1.0/board/{id}/...`) directly with email + API token. The API token is never stored in a config file. It comes from the environment (`JIRA_API_TOKEN`), filled from Proton Pass via `pass-cli run`.

## Consequences

- One `go install` gives a self-contained binary; no runtime to manage.
- First-TUI learning cost is front-loaded into a spike (`spike/bubbletea-tutorial`).
- The agile API returns v2-style fields (description as wiki text), so no Atlassian Document Format renderer is needed.
- We own pagination, rate limiting and auth error handling.
