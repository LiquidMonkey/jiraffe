# 0013. Key rules are guidelines; r marks read, R refreshes

Date: 2026-12-17

## Status

Accepted. Amends [0008](0008-lazygit-style-keymap.md).

## Context

ADR 0008 set rules for new keys, among them "Shift is the bigger variant
of the plain key". Marking one issue read without opening it needed a
key. The natural one is `r` (read), with `A` already marking every shown
issue read. `r` was refresh, and lazygit refreshes with `R`. Moving
refresh to `R` follows lazygit but breaks the Shift rule: `R` is not a
bigger `r`.

Refreshing is rare next to reading through changes, so the frequent
action deserves the easy key.

## Decision

- ADR 0008's rules are guidelines, not hard rules. Follow them unless a
  key is clearly easier to remember or to reach another way; say why in
  the commit or an ADR. The hard rule stays: keys that write to Jira sit
  behind the `e` menu and a y/n confirmation (ADR 0003).
- `r` marks the selected issue read (`read` action), without opening it.
  In the digest the issue stays listed until the next load.
- `R` refreshes (`refresh` action), as in lazygit.

## Consequences

- A config file written by an older `--init-config` holds `refresh: [r]`,
  which now clashes with `read: [r]`; jiraffe stops at start-up with a
  message naming both actions. The README says how to fix it.
- Muscle memory for `r` changes; the footer and keys overlay show the new
  keys.
