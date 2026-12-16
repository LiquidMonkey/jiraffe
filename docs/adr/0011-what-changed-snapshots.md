# 0011. What changed: local snapshots, status changes apart

Date: 2026-12-16

## Status

Accepted. Amends the change markers of [0004](0004-local-board-history.md).

## Context

ADR 0004 marks an issue changed when Jira's `updated` time moved past the
one last seen. In use this has two problems:

- Every update counts the same. A status change made by someone else is
  often not worth reading, and automation, rank and sprint changes are not
  visible in jiraffe at all, yet all of them get the same `●`.
- Opening a changed issue does not say what changed, so the user hunts
  for it.

To tell what changed, jiraffe has to know the old state. Two sources:

1. Jira's changelog (`expand=changelog` or `/issue/{key}/changelog`): exact
   old and new values, who and when. It costs a request per changed issue,
   and the changelog is noisy (rank, sprint, workflow fields) and has to be
   filtered to what jiraffe shows anyway.
2. A local snapshot per issue, taken when the user sees it, compared with
   the next load. No extra requests; only fields jiraffe shows are kept.
   Old texts are not available.

## Decision

Option 2.

- Per issue, next to the seen time, the state file keeps a snapshot
  (`domain.Snapshot`): status id and name, assignee id and name,
  attachment ids, checklist done and total, and SHA-256 hashes (first 8
  bytes) of summary and description. No summary, description or comment
  text is stored. Snapshots are pruned with the seen times (90 days).
- `domain.Diff` compares the snapshot with the loaded issue. A comment is
  new when it was created after the seen time and is not mine. Only fields
  jiraffe shows are compared: an update that touched none of them is no
  change and gets no marker.
- A status change alone gets `⇄` before the status, not `●`. Any other
  change gets `●`; with both, both show. In tiers that draw the status as
  a glyph, `⇄` takes the `●` column.
- `A` opens a menu (ADR 0010 rules): `s` marks only status changes read
  by updating the snapshot's status, keeping the seen time and every other
  difference; `a` marks everything read as before.
- The detail pane shows a "Since you last looked" section from the diff,
  and tags new comments.
- Entries kept before snapshots: an issue not updated since gets a
  snapshot silently; an updated one counts as an unknown change (`●`,
  "what changed shows from your next look on").

## Consequences

- The state file now holds some issue content beyond keys and
  timestamps: status names and assignee display names. It stays local,
  0600, and is never sent to Jira. This replaces 0004's "no issue content".
- A description edit shows as "description changed" without a diff; a
  diff would need the old text stored, or the changelog.
- Changes to fields jiraffe does not show no longer mark an issue. A new
  shown field must be added to the snapshot to be tracked.
- My own status or assignee changes made in Jira's web UI still mark the
  issue: only writes through `e` are recognised as mine.
