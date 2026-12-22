# 0017. Confirmations have buttons; enter and space accept

Date: 2026-12-22

## Status

Accepted. Amends [0003](0003-edit-menu-and-status-transitions.md) and
[0010](0010-popups-cancel-with-esc.md): `y` is no longer the only key that
confirms.

## Context

An edit starts on the left of the keyboard (`e`, then `a` or `s`), but only
`y` confirmed it, so a user with one hand on the keyboard had to move it for
every edit. lazygit, whose keys jiraffe follows (ADR 0008), confirms with
`enter` and cancels with `esc`; `enter` alone is just as far away.

Making the keys rebindable was the alternative. It leaves the default
awkward, and ADR 0009 keeps these keys fixed so that a rebind never changes
what confirms a write.

## Decision

- A confirmation shows two buttons, accept and Cancel. `enter` or `space`
  presses the focused one; `tab`, `shift+tab`, `h`/`l` and the left/right
  arrows move the focus.
- **Accept has the focus first**, so `enter` confirms as in lazygit and
  `space` does it with the left hand.
- `y` always accepts, `n` and `esc` always cancel, whatever has the focus.
- **The status picker holds its own buttons**; there is no second popup.
  `j`/`k`, up/down and `1`-`9` only select, and the popup shows the current
  and the selected status. Accepting is a separate key.
- **Nothing is selected when the picker opens**, and accepting without a
  selection only shows a warning, so a stray `e s space` sends nothing. A number
  does not write at once: one mistyped digit would move the issue to the
  wrong status, which can send mail, start automations and be impossible to
  undo in some workflows.
- **The picker opens before its list has arrived** and shows that it is
  loading; until then only `n` and `esc` do something. Waiting without a
  popup sent keys typed ahead to the board. The list is not cached: it
  depends on the workflow, the current status, permissions and the issue.
- The keys stay fixed (ADR 0009), and `quit` cannot take any of them.
- Forgetting a board on the start screen uses the same confirmation.

## Consequences

- Assigning is `e a space`, changing status `e s 1 space`.
- More keys confirm a write than before, and a status change no longer has a
  screen of its own to stop at. Every write still takes a deliberate choice
  and a separate accept key.
- `enter` in the status picker used to pick; it now moves the issue to the
  selected status.
- A config that binds `quit` to `space`, `tab`, `h`, `l` or a left/right
  arrow is now rejected at start-up.
