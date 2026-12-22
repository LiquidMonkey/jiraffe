# 0023. Signals: new for you, nudge, sprint days left

Date: 2026-12-22

## Status

Accepted. Changes one rule of [0011](0011-what-changed-snapshots.md): not every
issue new to jiraffe is recorded as read any more.

## Context

After [0022](0022-needs-me-means-an-unanswered-comment.md) `!` covers who waits
for me. Three things were still easy to miss, and Jira already sends the data
for all three:

- An issue assigned to me looked like any other change. A new issue got no
  marker at all, because jiraffe records issues it has not seen as read.
- A question I asked and nobody answered looked like any other comment of mine.
- When the sprint ends.

## Decision

- **`new`** in the signal column: an open issue that became mine since I last
  looked. It ranks below `!` in the digest and goes when the issue is read.
  - A new issue counts only when it was updated after the previous look at the
    board. Otherwise another sprint or view, or an entry pruned after 90 days,
    would make old issues new. An hour of slack covers Jira's search lag and
    clock differences.
  - The snapshot keeps it (`new`), so it survives reloads until it is read. The
    store does not know who I am, so it flags every new issue and `domain.Diff`
    shows only mine.
- **`nudge 6d`**: my last comment mentions people and none of them commented for
  `stale_days`. One answer is enough. It never sets `!` and stays out of the
  digest and the counts: nobody waits for me. `!` hides it, since my own answer
  goes first.
- **Days left** behind the sprint name, in calendar days in the user's time zone.
  A sprint stays active in Jira until someone closes it, so it can also say
  `5 days over`.

## Consequences

- An issue I create for myself, or assign to myself in the browser, shows as
  `new` once: jiraffe does not load who did it.
- The first look after this change marks nothing new, because the previous look
  was not recorded.
- An answer given outside Jira leaves the nudge until I comment again or the
  issue is done.
- `--plain` shows the nudge, but not `new`: it does not track changes.
- No extra Jira requests.
