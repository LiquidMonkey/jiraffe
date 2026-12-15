# 0006. Layout that adapts to small terminals

Date: 2026-12-15

## Status

Accepted

## Context

The list had fixed columns: key 10, status 14, signal 12 and assignee 18,
60 columns before the summary. At 80 columns the summary got 20; at 60 or
less it was gone. The list sized itself from the terminal, not its pane, so
the 50% list of a split view below 122 columns lost its summary too. The
title line and the key help were cut from the right, so the counts, `?`
and `q` went first. Below 110 columns the details could only replace the
list.

jiraffe runs in tmux panes, docked terminals and side panels as often as
full screen. lazygit (portrait mode, screen modes, a keys menu) and nvim
(statusline sections with a priority, `]q`, which-key) solve the same
problem in ways users already know.

## Decision

- **Tiers by pane width.** The list picks a tier from its own width:
  wide (100+, today's columns), medium (72-99: shorter status and signal,
  the assignee's first name, key sized to the longest key), compact
  (52-71: a status glyph instead of the status, the assignee's initials)
  and stacked (under 52: two lines per issue, the summary on the second).
  The summary keeps room in every tier. Grouped by assignee, the assignee
  column is dropped.
- **Arrangements.** With details open: side by side from 110 columns
  (as before), below the list on narrower terminals with at least 34 rows
  (portrait), else full-screen. The `layout` setting (`auto`, `split`,
  `portrait`, `single`) overrides this; `auto` is the default.
- **Zoom.** `+` and `_` step the details through normal, wide (the list
  shrinks to a strip of key, status glyph and signal, or a few rows in
  portrait) and full. The zoom lasts for the session; ADR 0005 keeps only
  the view and grouping per board.
- **`]` and `[`** move to the next or previous issue while details are
  open, skipping group headers, so the full-screen details can be paged
  through. The title then shows the position (`issue 2/7`).
- **Chrome by priority.** The title drops the grouping, then the view, then
  shortens the counts, then drops the sprint; the counts stay. The footer
  is one line: as many keys as fit, with `? keys` and `q quit` pinned
  right. `?` opens a keys overlay (groups in newspaper columns) instead of
  making the footer taller. Under 20 rows the blank line under the title
  goes.
- **Dialogs** take the screen width less a column a side (at most 72),
  wrap the summary instead of cutting it, and fade the screen behind them.
- **Minimum size** 40×8: below it jiraffe says what it needs; keys still
  work.
- The list's `g` (top) and `b` (page up) bindings are dropped: `g` groups
  and `b` goes back to the boards.

## Consequences

- Every width from 40 columns shows key, signal and summary.
- Three new glyphs (status to do, in progress, done) go through
  `ui.Glyphs`, with Nerd Font versions.
- Layout logic now has a matrix of tier × arrangement × zoom; UI tests
  send `WindowSizeMsg` at several sizes and check the view fits.
- `layout` is a new setting in `default.yaml`.
