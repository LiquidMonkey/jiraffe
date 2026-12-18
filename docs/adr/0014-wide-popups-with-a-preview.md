# 0014. Wide popups with a preview; status moves in glyph tiers

Date: 2026-12-18

## Status

Accepted. Amends [0012](0012-views-and-refresh-summary.md) (status moves in
narrow tiers).

## Context

Popups are one column, at most 72 wide. For the refresh summary and the
mark-read menu that often means an extra step: the summary says "2 new
comment(s)" but not what they say, and the mark-read menu gives counts
but not which issues it would clear. On a large terminal there is room to
show that next to the list, the way Telescope and fzf show a preview.

On small terminals a second pane would crowd the popup, and the list
already drops columns there (ADR 0006).

Separately, the list tiers that show the status as a glyph (compact and
mini) showed a status move only as `⇄` in the marker gutter, without the
old or new status, and lost it when the issue also had a content change
(`●` takes the same slot).

## Decision

- A popup with something to preview splits in two on a screen of at
  least `splitMinWidth` (110, the width where the board puts details
  beside the list) by 24 rows: the menu or list on the left, a preview of
  the item under the cursor on the right. Two bordered panes with their
  titles in the top border, 90% of the screen (at most 160 × 50), the key
  line below. Smaller screens keep the one-column popup unchanged, with
  no extra keys.
- First two popups:
  - **Refresh summary**: one line per issue on the left; the right shows
    the issue as the detail pane would (`renderDetail`), with the change
    section titled "Since the last refresh". The preview is read-only: it
    marks nothing read, as the summary reads and writes no state.
  - **Mark read**: the left gets a cursor (`j`/`k`, `enter`; `s` and `a`
    still pick at once); the right lists the issues the option under the
    cursor would mark read, with what changed, under a heading per kind
    in digest order (reopened, changed, moved back, moved forward). The
    menu pane shrinks to its options so the list gets the room.
- Popups without anything to preview (edit menu, y/n confirmations,
  group by for now) stay one column.
- No setting to turn the preview off; add one if it gets in the way.
- Glyph tiers show a status move in the status glyph column: old glyph,
  an arrow coloured by direction, new glyph (`✓→○`). With no old category
  in the snapshot, the move mark and the new glyph. The column widens
  while a shown issue has a move. The marker gutter shows only `●`.

## Consequences

- The preview scrolls with the keys that scroll the details from the list
  (`scroll_down`/`scroll_up`, `J`/`K` by default), even while the board's
  details are closed; moving the cursor scrolls it back to the top. Lines
  above or below are counted ("↑ N more line(s)", "↓ N more line(s)").
- Wide popups draw on the terminal background with borders, unlike the
  panel-coloured one-column popups: the preview reuses styled detail text,
  whose colour resets would break a panel background.
- Two layouts per previewing popup to keep in step; the handlers ignore
  the cursor keys when the popup is one column.
- Glyph tiers spend two more columns while a move is shown.
