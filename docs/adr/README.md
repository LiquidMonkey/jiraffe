# Architecture Decision Records

Format: [Michael Nygard](https://github.com/joelparkerhenderson/architecture-decision-record). Append-only: supersede with a new ADR, never rewrite an accepted one.

## When to write one

- Locking in a contract (config format, CLI flags, data shown)
- Picking one of several reasonable approaches with clear tradeoffs
- Anything a future maintainer will ask "why did we do it this way?" about

Not for code style, bug fixes, or single-file refactors.

## Index

| # | Title | Status |
|---|-------|--------|
| [0001](0001-go-bubbletea-direct-rest.md) | Go + Bubble Tea TUI calling Jira Cloud REST directly | Accepted |
| [0002](0002-allow-assigning-issues.md) | Allow one write: assigning an issue to yourself | Accepted |
| [0003](0003-edit-menu-and-status-transitions.md) | Edit menu, allow_edits, and a second write: changing status | Accepted |
| [0004](0004-local-board-history.md) | Local board history: recent boards, start screen, changed markers | Accepted |
| [0005](0005-remember-board-view-not-filters.md) | Remember a board's view, never its filters | Accepted |
| [0006](0006-layout-for-small-terminals.md) | Layout that adapts to small terminals | Accepted |
| [0007](0007-catppuccin-themes.md) | Catppuccin themes besides the ANSI default | Accepted |
| [0008](0008-lazygit-style-keymap.md) | Lazygit-style keymap with menu chords | Accepted |
| [0009](0009-rebindable-keys.md) | Rebindable keys | Accepted |
| [0010](0010-popups-cancel-with-esc.md) | Popups close with esc, other keys do nothing | Accepted |
| [0011](0011-what-changed-snapshots.md) | What changed: local snapshots, status changes apart | Accepted |
| [0012](0012-views-and-refresh-summary.md) | Three views (all, open, digest), status direction, refresh summary | Accepted |
| [0013](0013-key-rules-are-guidelines.md) | Key rules are guidelines; r marks read, R refreshes | Accepted |
| [0014](0014-wide-popups-with-a-preview.md) | Wide popups with a preview; status moves in glyph tiers | Accepted |
| [0015](0015-token-command.md) | Token from a password manager command (token_command) | Accepted |
| [0016](0016-token-command-no-terminal-and-rejected-token.md) | token_command: no controlling terminal; a rejected token is fetched again | Accepted |
| [0017](0017-confirmation-buttons.md) | Confirmations have buttons; enter and space accept | Accepted |
| [0018](0018-reload-in-place-and-read-after-a-pause.md) | Reload in place; an issue counts as read after a pause | Accepted |
| [0019](0019-board-counts-on-the-start-screen.md) | Board counts on the start screen | Accepted |
| [0020](0020-copy-menu.md) | Copy menu through the terminal's clipboard | Accepted |
| [0021](0021-enhanced-board-endpoints.md) | Board issues from the enhanced endpoints | Accepted |
| [0022](0022-needs-me-means-an-unanswered-comment.md) | The ! marker means an unanswered comment; ! marks it handled | Accepted |
| [0023](0023-new-for-you-nudge-and-sprint-days-left.md) | Signals: new for you, nudge, sprint days left | Accepted |
| [0024](0024-look-times-per-sprint-and-load-times-per-issue.md) | Look times per sprint, load times per issue | Accepted |
