# 0002. Allow one write: assigning an issue to yourself

Date: 2026-12-14

## Status

Accepted

## Context

jiraffe has been strictly read-only against Jira: only GET requests. A read-only
tool cannot damage a board, and the boards hold real client data.

The most common action after scanning the digest is picking up an issue, which
meant switching to the browser to assign it to yourself. Assigning is a small,
reversible change, and jiraffe already knows the user's accountId (`/myself`).

Options considered:

1. Stay read-only; open the issue in the browser (`o`) and assign there.
2. Allow assigning to yourself only, opt-in, with a confirmation.
3. Add a general write layer (assign anyone, transition, comment).

## Decision

Option 2. jiraffe gets exactly one write call, `jira.AssignIssue`:
`PUT /rest/api/2/issue/{key}/assignee` with `{"accountId": "..."}`.

- Off by default. It is enabled with `allow_assign: true` in the config file;
  without it the `a` key is disabled and hidden from the help.
- The `a` key asks `assign <key> to you? y/n`; only `y` sends the request.
- The issue key must match the issue key pattern before it goes into the path.
- No generic write helper: a new write needs its own method and its own ADR.
- The "needs me" filter moved from `a` to `n` to free `a` for assign.

## Consequences

- jiraffe is no longer read-only when the setting is on. The token in use must
  be allowed to assign issues; a read-only token gets Jira's error in the
  title line.
- Writes are tested against `httptest` only, never a real board; the first
  real assign is a manual check by the user.
- Assigning someone else (user search plus a picker) is a later step on top of
  the same client method.
