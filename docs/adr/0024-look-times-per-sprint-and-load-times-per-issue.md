# 0024. Look times per sprint, load times per issue

Date: 2026-12-22

## Status

Accepted. Changes when an issue counts as new in
[0023](0023-new-for-you-nudge-and-sprint-days-left.md) and when an entry is
dropped in [0011](0011-what-changed-snapshots.md).

## Context

An issue is `new` when jiraffe has no entry for it and it was updated after the
last look at the board. Two cases marked old issues as new:

- The look time was kept per board. After a look at sprint A, the first look at
  sprint B marked every recently updated issue of mine there.
- An entry was dropped 90 days after the issue's last update in Jira, even when
  the board was opened daily. A comment on such a quiet issue then showed as
  "new on this board", and the comment itself was not reported.

## Decision

- The state file keeps the look time per sprint (`looks`, by sprint id; 0 is the
  whole board). The first look at a sprint marks nothing new.
- It also keeps when each issue was last loaded (`loaded`). An entry is dropped
  when the issue was neither updated nor loaded for 90 days.

## Consequences

- When a new sprint starts, the first look at it marks nothing as `new`, also
  not an issue that was added for me since the last look at the old sprint. An
  issue jiraffe already knows still shows its changes, a new assignee included.
- The state file grows by one time per issue, and quiet issues stay in it as
  long as their board is in use.
- The board-wide look time (`looked`) is no longer read. The first look after
  this change marks nothing new.
