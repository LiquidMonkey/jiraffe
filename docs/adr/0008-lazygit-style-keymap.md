# 0008. Lazygit-style keymap with menu chords

Date: 2026-12-15

## Status

Accepted. Its key rules are guidelines since [0013](0013-key-rules-are-guidelines.md).

## Context

The keys grew one feature at a time and some no longer fit together:

- Paging was lopsided: `f` paged down, but only `pgup` paged up, because `b`
  goes back to the boards.
- Top was `home` and bottom was `G`/`end`, because `g` changes the grouping.
- `g` cycled column → parent → assignee, so reaching assignee took two
  presses and you had to remember where in the cycle you were.
- The details could only scroll after moving focus to them with `tab`.
- "Fold all" needed a key, and a plain toggle does not tell you which way
  it will go.

Many jiraffe users also use lazygit, whose keys are easy to learn: related
actions share a letter, the bigger or riskier variant sits on Shift (`p`
pull, `P` push), and multi-step actions open a small menu that lists the
next keys instead of relying on hidden chords. jiraffe's `e` edit menu
(ADR 0003) already works that way, and `+`/`_` (zoom) already copy lazygit's
screen-mode keys.

## Decision

Follow lazygit where it has an equivalent, and use these rules for new keys:

- **Shift is the bigger variant of the plain key**, or a bulk action with no
  plain twin (`A` marks every shown issue read; opening an issue is the
  single-issue version).
- **Chords are menus.** A prefix key opens a popup that lists its keys; any
  other key closes it. No hidden multi-key sequences (`gg`, `zM`): they
  cannot be discovered, and they clash with single keys.
- **Keys that write to Jira stay behind the `e` menu and a y/n
  confirmation** (ADR 0003).

The resulting map:

| Keys | Action | Lazygit equivalent |
|------|--------|--------------------|
| `,` / `.` (+ `pgup`/`pgdown`) | page up / down | `,` / `.` |
| `<` / `>` (+ `home`/`end`) | top / bottom | `<` / `>` |
| `J` / `K` | scroll the details from the list | `J` / `K` scroll main view |
| `-` / `=` | fold / unfold all groups | collapse / expand all files |
| `g` → `c` / `p` / `a` | group by column / parent / assignee | menu, like `W` or `d` |
| `+` / `_`, `[` / `]` | zoom, previous / next issue | screen mode, tabs |

The "seen" wording becomes "read" in the UI (`A` "all read", "marked 3
read"), the term people know from mail and feeds. The local state file
(ADR 0004) keeps its field names, so existing files keep working.

## Consequences

- Keys are easier to guess for lazygit users, and paging, top/bottom and
  grouping each have a matching pair.
- `f` no longer pages and `G` no longer jumps to the bottom; vim habits
  have to adjust. `g` takes two presses for every grouping, one fewer for
  assignee.
- New features should first look for a lazygit equivalent, then apply the
  rules above, before taking a free letter.
- Letting users rebind keys is a separate decision.
