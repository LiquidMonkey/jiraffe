# 0019. Board counts on the start screen

Date: 2026-12-22

## Status

Accepted

## Context

The start screen listed recent boards by name only. To find out which board
wants attention, the user had to open them one by one.

Options for the counts:

1. One JQL search over all projects. A single request, but it does not know a
   board's scope, and the waiting-on-me rule needs comments and roles anyway.
2. Load each board the way opening it does, and count.
3. Keep the counts from the last visit in the state file. No requests, but they
   are out of date exactly when they matter.

## Decision

Option 2, for the five most recent boards, in the background.

- The counts use the same rules as the board (`domain.Assess`, `domain.Diff`),
  over open issues of the active sprint or whole kanban board. Finished issues
  are left out to keep the load small.
- **Counting is not looking.** It reads the history with `History.Peek`, which
  writes nothing: `Seen` would record new issues as read and move the board up
  the recent list.
- Counts are kept for five minutes. A board the user comes back from brings its
  own counts, without a load.
- Setting `board_counts`, on by default. It needs `recent_boards`.

## Consequences

- Opening the start screen costs up to five board loads.
- A comment on a finished issue shows in the digest but not in the counts.
- A board opened at another sprint than the active one shows that sprint's
  counts until they are renewed.
