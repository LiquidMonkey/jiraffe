# 0004. Local board history: recent boards, start screen, changed markers

Date: 2026-12-14

## Status

Accepted

## Context

Two features need memory between runs:

- "Changed since you last looked": a marker on issues Jira updated after the
  user last saw them. Jira has no per-user "seen" state that jiraffe can
  read, so the last-seen time must be kept locally.
- A start screen for `jiraffe` without a board id, listing recently opened
  boards, with a board search in Jira and a way to remove boards from the
  list.

jiraffe kept no files so far. Files that only grow, one per board, would
be clutter nobody cleans up.

Options considered:

1. One file per board, `~/.local/state/jiraffe/<board>.json`.
2. One file for everything, pruned on every save.
3. Per board only a "last opened" time, marking everything updated after it.
   No per-issue state, but opening an issue cannot clear its marker.

## Decision

Option 2, `internal/store`.

- One file, `$XDG_STATE_HOME/jiraffe/state.json`, else
  `~/.local/state/jiraffe/state.json`. Per board: name, whether it is in the
  recent list, last opened time, and per issue key the Jira `updated` time
  last seen. Jira's own timestamps are stored, so the local clock does not
  matter for change detection.
- Every save drops boards not opened and issues not updated for 90 days.
  No cleanup command is needed, and deleting the file is always safe.
- Writes are atomic (temp file in the same directory, then rename), the
  file is 0600 in a 0700 directory. Each save reads the file again and
  changes only the current board, so two jiraffe windows keep each other's
  boards. A broken file counts as empty and is replaced; the error shows
  once in the title line and never stops the board from loading.
- Two settings, both on by default and listed in `default.yaml`:
  `recent_boards` and `track_changes`. With both off jiraffe neither reads
  nor writes the file.
- Only changes after a first look count: an issue new to jiraffe (first
  run, a new card, or one dropped by pruning) is recorded as seen without a
  marker.
- Showing an issue in the detail pane marks it seen; `A` marks every shown
  issue seen. Issues changed through the `e` menu are marked seen after the
  reload, so the user's own write is not flagged.
- `--plain` neither reads nor writes the state, so scripts do not mark
  issues seen.
- `jiraffe` without a board id opens the start screen: the recent boards,
  `/` to search Jira boards (`GET /rest/agile/1.0/board` by name, and by
  project key when the text looks like one), a typed number to open a board
  id, and `d` to forget a board after a y/n. Forgetting deletes the board's
  entry in the state file only; the dialog says Jira is not changed. `b`
  in a board returns to the start screen. A root model switches between
  the two; a board's messages carry a generation number, so a slow load of
  a board the user already left is dropped.
- The state is local only. It is never sent to Jira (ADR 0002 and 0003 list
  the only writes).

## Consequences

- jiraffe now writes a file on the user's machine by default. It holds
  board names, issue keys and timestamps, no issue content.
- Any update counts as a change, including automation and fields jiraffe
  does not show. Which field changed is not shown; that would need the
  changelog.
- Removing a board from the recent list deletes its seen times too
  (`Store.Forget`), so a board opened again later starts without markers.
- With `recent_boards: false` the start screen only offers search and a
  typed board id.
