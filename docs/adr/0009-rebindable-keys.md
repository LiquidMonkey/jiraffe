# 0009. Rebindable keys

Date: 2026-12-15

## Status

Accepted

## Context

ADR 0008 set lazygit-style default keys. Some users will still find a key
inconvenient: vim users miss `f` and `G`, some keyboard layouts make `[`,
`]`, `<` or `>` awkward, and terminals or multiplexers can swallow keys.
lazygit solves this with a `keybinding` block in its config, one context
per panel.

Three things needed deciding: where the defaults live, which keys may be
rebound, and what happens when two actions get the same key.

## Decision

- **A `keybinding` block in the config file**, per context: `board` (the
  board view) and `group_menu` (the keys inside the `g` menu). An action
  takes one key or a list. Actions left out keep their default, so a user
  lists only what they change. `default.yaml` lists every action at its
  default, like every other setting.
- **One source of defaults: `internal/keymap`.** It names the actions, holds
  their default keys and validates a user's block. `config` uses it to
  resolve the setting, `ui` to build its bindings. (Themes and layouts keep
  a name list in both `config` and `ui` with a test; for some 35 actions
  that duplication would be error-prone.)
- **Strict validation, like the rest of the config.** An unknown context or
  action, an empty list, a blank key, or a reserved key stops jiraffe with
  a message. So does one key on two actions in one context, naming both. A
  key bound to an action in another context is fine (`u` can pick
  assignee in the menu and half-page up on the board). Only `close` and
  `clear_filter` may share a key (`esc`), because they never apply at the
  same moment.
- **Some keys stay fixed:**
  - `ctrl+c` always quits; it is added to whatever `quit` is bound to.
  - `1`-`9` open attachments by number.
  - The `y`/`n` confirmations before a write to Jira, and the edit menu's
    `a` and `s`. A rebind should never change what confirms a write
    (ADR 0003).
  - The start screen, whose keys double as text input (digits start a
    board id).
- Key names are Bubble Tea's. jiraffe does not check a name against a list
  of real keys: a misspelt key never fires, and the keys overlay (`?`)
  shows what is bound.

## Consequences

- Users can fix an inconvenient key without a new release, and see every
  action's name in `--init-config` output.
- A new board action must be added to `internal/keymap` and `default.yaml`;
  `TestDefaultFileMatchesDefaults` fails when they disagree.
- The footer and keys overlay show an action's first key, so help stays
  right after a rebind.
- A misspelt key name is not caught at start-up; it just does nothing.
- Rebinding the edit menu, the confirmations or the start screen would need
  a new decision.
