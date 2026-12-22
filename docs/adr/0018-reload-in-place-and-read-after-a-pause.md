# 0018. Reload in place; an issue counts as read after a pause

Date: 2026-12-22

## Status

Accepted. Amends [0011](0011-what-changed-snapshots.md),
[0012](0012-views-and-refresh-summary.md) and
[0013](0013-key-rules-are-guidelines.md).

## Context

- A refresh, and the reload after every edit, replaced the board with
  "loading issues…". When that load failed, an error screen took the place of
  a board that was still in memory.
- The sprint and columns were fetched once per opened board, so a board left
  open kept showing a sprint that had ended. Nothing said how old the data was.
- With the details open, every issue the cursor passed was marked read, and
  there was no way back.

## Decision

- **The loaded board stays on screen during a reload**, with a spinner in the
  title. Moving, filtering, reading and copying work. View switch, refresh and
  edit wait: the first two would start a second load, and an edit would act on
  a status that may be out of date.
- **A failed reload keeps the board** and says why in the title. The error
  screen is only for a board that never loaded. A failed switch to a view that
  needs finished issues goes back to open.
- **The refresh summary never replaces an open popup**; the title gives the
  count instead.
- **`R` renews the sprint and columns** (`Source.Refetch`); reloads after an
  edit or view switch do not. An automatic sprint moves on to the active one,
  without a summary, since every issue would count as new or gone. A sprint
  the user chose stays, also after it ended.
- **The title shows the age from 10 minutes on.** It is worked out when the
  screen is drawn. The terminal reports when it gets focus back, which redraws
  it, so no timer runs while jiraffe is idle.
- **Opening with `enter` marks read at once; coming past an issue with the
  details open takes one second.** A popup over the details stops the wait.
- **`r` toggles.** An issue marked read since the last load can go back to
  unread: `History.MarkUnread` puts back the seen time and snapshot from before.
  It then stays unread until the details show another issue.
- The details keep "Since you last looked" for anything read since the last
  load, not only while the issue stays on screen.

## Consequences

- The board on screen can be older than it looks when a reload failed; the
  title says so once and the age stays.
- `r` only undoes back to the last load. Older reads have no snapshot to put
  back.
- Terminals that do not report focus update the age on the next key press.
