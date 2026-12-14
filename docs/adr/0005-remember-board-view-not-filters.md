# 0005. Remember a board's view, never its filters

Date: 2026-12-14

## Status

Accepted

## Context

Reopening a board always started grouped by column, in the digest. Users
regroup the same board the same way each time. The local state file of
ADR 0004 can keep this per board.

A board's on-screen state has two kinds of settings:

- Layout: the grouping (`g`) and digest/all cards (`v`). They arrange the
  issues or pick the set loaded; the title line names both.
- Filters: the text filter (`/`) and "needs me" (`n`). They hide issues.

A filter restored from an earlier session is easy to miss. The board then
looks like it is missing issues, which is worse than retyping a filter.

## Decision

- Per board, the state file keeps `view: {group_by, all}`: the grouping by
  name (`"assignee"`, not its number, so reordering groupings cannot
  scramble saved values) and whether all cards were shown.
- It is saved when `g` or `v` is pressed and applied before the first
  fetch, so the right issues load. An unknown grouping name is ignored.
- It falls under `recent_boards`, which becomes "remember boards": with it
  off, nothing is saved or restored. No new setting.
- Filters (`/`, `n`) are never saved; every board opens unfiltered.
- Forgetting a board on the start screen deletes its view with the rest.

## Consequences

- A board opens as it was left, with the layout visible in the title line.
- Users who want a filter retype it each session. A filter popup with saved
  filters, shown explicitly, can come later.
