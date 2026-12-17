# 0012. Three views (all, open, digest), status direction, refresh summary

Date: 2026-12-17

## Status

Accepted. Amends the view of [0005](0005-remember-board-view-not-filters.md)
and the markers of [0011](0011-what-changed-snapshots.md).

## Context

The "digest" view only hid issues in a done status. On a sprint that just
started, a kanban board that drops released issues, or a board whose last
column is not in the done category, it looked the same as "all cards".
The user expected a digest to be a short list: what needs action or
changed. That list did not exist; its parts did (`n` for waiting on me,
`●`/`⇄` for changed since last look), but they never came together.

Status changes were also all alike in the list: `⇄` said that the status
moved, and only the detail pane said from where. A move from done back to
to do (work came back) matters far more than one from to do to in
progress, yet looked the same.

After a refresh there was no way to see at a glance what that refresh
brought.

## Decision

- `v` cycles three views, from most issues to fewest: **all**, **open**
  (the old "digest": not done), **digest**. A plain cycle, no menu: one key
  press per step is quicker, and the title names the view. Open stays the
  view a new board starts in, since a first-time digest is empty (every
  issue is recorded as read on first sight).
- The **digest** lists issues that wait on me or changed since I last
  looked, finished ones included (a comment on a closed issue counts). It
  fetches done issues, like all. Its set and order are fixed when the view
  is entered or the board loads, so opening an issue (which marks it read)
  does not pull it from under the cursor.
- The snapshot keeps the **status category** (`status_category`), so a
  change knows its direction. Order: to do, in progress, done. A status
  that left done is **reopened**: warning colour, first in the digest.
  Other moves back use the normal change colour; moves forward are faint.
  Digest order: reopened, waiting on me, content change, moved back, any
  other move; board rank within each.
- The list's status column shows the move: `⇄ Done→To do`, widening by up
  to 16 columns while a shown issue has one. Narrow tiers keep the glyph,
  coloured by direction.
- **Refresh summary**: after `R` (refresh; ADR 0013), when the scope did not change, the old
  and new loads are compared (each old issue as the snapshot) and a popup
  lists what changed, new issues and gone issues, ranked like the digest.
  `enter` jumps to an issue. Setting `refresh_summary`, on by default. It
  reads and writes no state.
- The state file's view becomes a name (`mode`: all, open, digest). An
  entry with only the old `all` flag reads as all or open.

## Consequences

- The digest and all views fetch done issues. On a board without a done
  filter that is up to 1000 issues (the fetch cap); open stays as cheap as
  before.
- Snapshots taken before this change have no category: their moves show
  without a direction (normal colour) until the next look.
- The refresh summary only knows the previous load in memory: the first
  load of a session has nothing to compare, and a view switch that
  refetches does not count as a refresh.
- "digest" now means something else. The old meaning is "open"; a saved
  "digest/all" view from before maps to open/all, never to the new digest.
