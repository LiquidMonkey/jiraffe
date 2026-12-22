# 0010. Popups close with esc, other keys do nothing

Date: 2026-12-15

## Status

Accepted, amended by [0017](0017-confirmation-buttons.md).

## Context

jiraffe's popups (the keys overlay, the edit and group-by menus, and the
y/n confirmations before a write or before forgetting a board) closed or
cancelled on any key other than their own. That is forgiving, but a key
pressed out of habit or by mistake closes the popup and is lost: pressing
`j` in the keys overlay, or a menu key that is switched off, just shuts it.
It also gives no consistent "back out" key to learn.

lazygit, whose keys jiraffe follows (ADR 0008), closes popups with `esc` and
ignores keys that mean nothing there.

## Decision

- `esc` closes any popup without acting. In a y/n confirmation, `n` cancels
  too, and only `y` confirms (unchanged, ADR 0003).
- Other keys do nothing while a popup is open. The keys overlay also closes
  with its own key (`?`, or whatever `keys` is bound to).
- **Quit wins over popups.** `q` (or whatever `quit` is bound to) and
  `ctrl+c` quit from anywhere, a popup included; `q` no longer doubles as
  "cancel". Quitting from a confirmation sends nothing to Jira.
- So that quit can never steal a popup's key, the `keybinding` setting
  rejects a `quit` key that a popup uses: `y`, `n`, `esc`, the edit menu's
  `a`/`s`, the status picker's `j`/`k`/arrows/`enter`, and the group menu's
  keys.
- The cancel keys are fixed, like the confirmations (ADR 0009).

## Consequences

- A stray key no longer closes a popup or cancels a confirmation; the user
  backs out on purpose. Writes are still safe: nothing is sent without `y`.
- Every popup shows the same hint: `esc close`, or `y … n/esc cancel`.
- Someone used to "any key closes" has to press `esc` instead.
- `q` means one thing everywhere: quit. Pressing it in a popup by mistake
  quits instead of closing the popup.
