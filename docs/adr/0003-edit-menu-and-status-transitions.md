# 0003. Edit menu, allow_edits, and a second write: changing status

Date: 2026-12-14

## Status

Accepted, amended by [0017](0017-confirmation-buttons.md).

## Context

ADR 0002 allowed one write, assigning an issue to yourself, on its own key
(`a`). The next most common action after scanning the digest is moving an
issue to another status, which still meant switching to the browser.

Two problems came with adding it:

- Jira has no "set status" call. A status changes by running a workflow
  transition, and which transitions exist depends on the workflow and the
  issue's current status. A list of statuses cannot be known up front: it
  takes a GET per issue (`/rest/api/2/issue/{key}/transitions`) before the
  POST that runs one.
- Every action on its own key mixes keys that only change the view (`v`,
  `g`, `n`, `/`) with keys that change data in Jira. One stray key press
  should not be a step away from a write.

Options considered for the keys:

1. An `e` edit menu: a popup on the selected issue listing the enabled
   writes with their letters (`e a`, `e s`).
2. A leader key (nvim style) with a which-key hint after a delay.
3. Writes only in the detail view.

## Decision

Option 1, plus a second write.

- All writes sit behind `e`. The plain keys only change the view. `a` is
  no longer bound on its own; assign is `e a`.
- The menu lists only the writes enabled in the config. `e` is disabled and
  hidden from the help when none is.
- Changing status is `jira.TransitionIssue`:
  `POST /rest/api/2/issue/{key}/transitions` with `{"transition":{"id":"…"}}`.
  It is enabled separately from assign, so each write stays opt-in on its
  own (see the config setting below).
- `e s` fetches the transitions, drops the ones that lead to the current
  status (global transitions include it) and the ones Jira marks
  unavailable, and shows a picker. Picking one asks y/n; only `y` sends.
- The issue key is validated before it goes into the path, and the
  transition id must be numeric before it goes into the body. Transition
  and status names are sanitized like all Jira text. The POST never follows
  a redirect, and only Jira's 204 counts as success.
- One config setting lists the allowed writes: `allow_edits: [assign, status]`,
  empty by default. It replaces 0002's `allow_assign: true`; a file that
  still has `allow_assign` fails with a message naming the new setting, and
  an unknown value in the list fails too, so a typo never silently enables
  nothing. A list keeps every write jiraffe may do in one place and lets a
  new write add a value instead of a key.
- `jiraffe --init-config` writes a config file with every setting at its
  default value (`internal/config/default.yaml`, embedded), so settings are
  changed rather than looked up. It never overwrites. A test loads the file
  and checks it matches the defaults in the code.
- Still no generic write helper: a new write needs its own method,
  `allow_edits` value and ADR.

Option 2 needs timer logic and only adds a delay before the hint shows.
Option 3 adds a step for the common case of changing status from the list.

## Consequences

- With `status` in `allow_edits` jiraffe can move issues through the
  workflow, including to done. The y/n shows the current and the new
  status.
- Transitions with a screen of required fields (a resolution, for example)
  fail with Jira's error in the title line. jiraffe does not fill in
  fields; those changes stay in the browser.
- Opening the picker costs one GET. A list that arrives after the board was
  reloaded, or while another popup is open, is dropped.
- Users of 0002's `a` key now press `e a`, and replace `allow_assign: true`
  with `allow_edits: [assign]`.
