# 0022. The ! marker means an unanswered comment

Date: 2026-12-22

## Status

Accepted

## Context

`!` marked an open issue when someone else commented last on an issue that was
mine or unassigned, or when my own in-progress issue went stale. In use it said
too much and too little:

- On four real boards 11 of 14 comment-based markers were on unassigned issues,
  where nobody in particular was asked.
- A mention of me on someone else's issue never set it.
- A closing "thanks" on my issue set it, and only a comment in Jira cleared it.
- Stale is not someone waiting, and the signal column shows it already.

## Decision

`!` means one thing: someone waits for my answer. On an open issue, after my own
last comment, either someone mentioned me, whoever the assignee is, or someone
commented on an issue assigned to me. Bots are ignored.

- An unanswered mention shows in the signal column as `@PO 2d`, in place of the
  last comment.
- The `!` key marks the issue handled. It stores the time of the newest comment
  that asks something, so only a later one brings the marker back.
- The mark is stored per issue, not per board as read markers are: an answer
  counts on every board that shows the issue. It is kept for a year, longer than
  the other local state, because dropping it brings the marker back.
- Reading does not clear `!`. Reading is not answering.
- Mentions in a description are left out: the issue data has no time for them.

## Consequences

- A product owner's question on an unassigned issue without a mention shows only
  as changed (`●`).
- Stale issues of mine leave the needs-me filter, the start screen count and,
  when unchanged, the digest.
- Handled marks are local, so another computer does not know them.
- No extra Jira requests.
