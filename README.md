# jiraffe

[![Release](https://img.shields.io/github/v/release/LiquidMonkey/jiraffe)](https://github.com/LiquidMonkey/jiraffe/releases/latest)
[![Go](https://img.shields.io/github/go-mod/go-version/LiquidMonkey/jiraffe)](go.mod)
[![License](https://img.shields.io/github/license/LiquidMonkey/jiraffe)](LICENSE)
[![Release build](https://github.com/LiquidMonkey/jiraffe/actions/workflows/release.yml/badge.svg)](https://github.com/LiquidMonkey/jiraffe/actions/workflows/release.yml)

![jiraffe: a Jira board as one compact list in the terminal, with who commented last, what waits on you and what changed](docs/images/hero.png)

A terminal digest of a Jira board. Instead of clicking through every card to
see whether it is still active and whether someone is waiting on you,
jiraffe shows the board as a compact, grouped list with signals per issue:

```
jiraffe · Website Backlog · Sprint 12 · open · by column · 26 issues

  Key        Status         Signal       Assignee           Summary
▾ To do (12)
  WEB-1339   To do                       –                  Context control center
! WEB-930    In progress    @INT 9d ⧖8d  –                  Events on website
▾ In progress (14)
! WEB-1311   In progress    PO 2d        Alex               BE - Documentation
```

jiraffe only reads from Jira, with two opt-in exceptions: with
`allow_edits: [assign, status]` it can assign an issue to you and change an
issue's status. It never creates, edits fields or comments.

## Install

### Linux and macOS: install script

```sh
curl -fsSL https://github.com/LiquidMonkey/jiraffe/releases/latest/download/install.sh | sh
```

The script picks the build for your OS and CPU from the latest
[release](https://github.com/LiquidMonkey/jiraffe/releases), checks it
against the release's `checksums.txt`, and copies `jiraffe` to
`~/.local/bin`. It uses no `sudo` and changes nothing else. To read it
first:

```sh
curl -fsSLO https://github.com/LiquidMonkey/jiraffe/releases/latest/download/install.sh
less install.sh && sh install.sh
```

Set `JIRAFFE_VERSION=v0.1.0` for a specific release, or
`JIRAFFE_INSTALL_DIR` for another folder. Run it again to update.

### Download

Every [release](https://github.com/LiquidMonkey/jiraffe/releases) has
builds for Linux, macOS and Windows (amd64 and arm64). Unpack the archive
and put `jiraffe` (`jiraffe.exe` on Windows) on your `PATH`. They need
nothing else installed.

### From source

Requires Go 1.27 or newer.

```sh
go install github.com/LiquidMonkey/jiraffe/cmd/jiraffe@latest
```

`jiraffe --version` shows the installed version.

## Configure

### API token

Create a token at <https://id.atlassian.com/manage-profile/security/api-tokens>.
jiraffe never reads the token from a file. Keep it in your password manager
and let jiraffe ask for it with `token_command` in the config file: a
command that prints the token.

```yaml
token_command: op read "op://Work/Jira/credential"                                    # 1Password
token_command: pass-cli item view --vault-name Work --item-title "Jira" --field token  # Proton Pass
token_command: bw get password jira                                                   # Bitwarden
token_command: secret-tool lookup service jira                                        # GNOME keyring
```

- It runs through your shell: `sh -c` on Linux and macOS, `cmd.exe /c` on
  Windows. Write it as you would type it there; quotes, pipes and
  variables work.
- jiraffe starts at once and runs the command in the background; the board
  loads when the token arrives. The token stays in memory for the session,
  never on disk.
- The command gets no input from the terminal, so it cannot ask for a
  password there. Unlock your password manager first (`pass-cli login`,
  `op signin`, `bw unlock`), or use its desktop app, whose unlock prompt
  works. A run that fails shows the command's error output (never its
  output) on the board; press `R` to try again once unlocked. A run gets
  30 seconds.
- `JIRA_API_TOKEN` wins when it is set, so passing the token per run still
  works:

```zsh
JIRA_API_TOKEN="$(pass-cli item view --vault-name Work --item-title 'Jira API token' --field token)" jiraffe 128
```

### Config file

`~/.config/jiraffe/config.yaml` (or `$XDG_CONFIG_HOME/jiraffe/config.yaml`,
or the path in `JIRAFFE_CONFIG`). Create it with:

```sh
jiraffe --init-config
```

That writes every setting at its default value, with a comment per setting
(the same file as [`internal/config/default.yaml`](internal/config/default.yaml)),
and never overwrites an existing file. Set `url` and `email`, then change
what you need. `JIRA_URL` and `JIRA_EMAIL` override `url` and `email`. A
setting left out of the file keeps its default.

Started without a usable config, jiraffe opens a setup screen instead: it
names what is missing (url, email, the API token) or what is wrong with the
file, with keys to create the file (`i`), open it in `$VISUAL`/`$EDITOR`
(`e`) and check again (`r`). When a board fails to load because Jira
rejects the token or `token_command` fails, the error says what to check.

```yaml
url: https://example.atlassian.net
email: you@example.com
token_command: ""    # prints the API token (see "API token")
po_groups: [flink-product-owner]
internal_group_prefixes: [flink-]
stale_days: 5
browser: []          # e.g. [wslview]; empty: auto-detect
nerd_font: false
theme: ansi          # or catppuccin-latte, -frappe, -macchiato, -mocha (see "Themes")
layout: auto         # or split, portrait, single (see "Small terminals")
group_by: column     # or parent, epic, assignee: a board's first grouping
allow_edits: []      # any of: assign, status (see "Editing issues")
recent_boards: true  # see "Local state"
track_changes: true
refresh_summary: true  # see "After a refresh"
board_counts: true   # see "Start screen"
```

Unknown keys are rejected, so a token pasted into the file fails loudly. A
token pasted into `token_command` fails too: the shell cannot find it as a
command, and jiraffe does not repeat the shell's message, which would show
it.

## Use

```sh
jiraffe                        # start screen: recent boards, search Jira boards
jiraffe <board-id>             # interactive
jiraffe --plain <board-id>     # plain table on stdout, open issues
jiraffe --plain --all <board-id>
jiraffe --sprint "Q4 2026" <board-id>   # a chosen sprint, by (part of its) name or id
jiraffe --glyphs               # check whether your font has the Nerd Font glyphs
jiraffe --init-config          # write a config file with all defaults
jiraffe --version
```

The board id is the number in the board URL:
`…/jira/software/projects/WEB/boards/112` → `jiraffe 112`.

Scrum boards show the active sprint, like Jira's board page. With no
active sprint they show the next future sprint (the first under the
backlog), marked "not started" in the title. `--sprint` picks one yourself:
a sprint id, its name, or a part of one name, case ignored. Flags may go
before or after the board id. Kanban boards, and scrum boards with no open sprint, show the
whole board.

### Keys

| Key | Action |
|-----|--------|
| `j` / `k`, arrows | move |
| `,` / `.`, `pgup` / `pgdown` | page up / down (`u` / `d`: half a page) |
| `<` / `>`, `home` / `end` | top / bottom |
| `enter` | open details (on a group header: fold/unfold) |
| `tab` | switch between list and details (when both show) |
| `esc` | close details, or clear the filter |
| `]` / `[` | next / previous issue while details are open |
| `J` / `K` | move the other pane: scroll the details from the list, next / previous issue from the details; scroll the preview in a wide popup |
| `+` / `_` | zoom the details in / out: beside the list, wide, full |
| `space` | fold/unfold the current group |
| `-` / `=` | fold / unfold all groups |
| `g` | group-by menu: `c` column, `p` parent (story), `e` epic, `a` assignee |
| `v` | next view: all cards, open issues, digest (see "Views") |
| `n` | show only issues that need me |
| `!` | mark the selected issue handled, which clears its `!` marker, or undo that |
| `r` | mark the selected issue read without opening it, or unread again |
| `A` | mark shown issues read: `s` status changes only, `a` everything |
| `b` | back to the start screen (board list) |
| `e` | edit menu: `a` assign to me, `s` change status (see "Editing issues") |
| `y` | copy menu: `y` key, `u` URL, `b` / `B` branch name (see "Copying") |
| `/` | filter by key, summary, status, assignee, parent or epic |
| `o` | open the issue in the browser |
| `1`–`9` | open attachment 1–9 of the issue in the browser |
| `R` | refresh from Jira; after a failed load, try again |
| `?` | all keys (`esc` closes) |
| `q` | quit (also inside a popup; `esc` closes popups) |

These are the defaults. The keys follow lazygit where it has an equivalent
([ADR 0008](docs/adr/0008-lazygit-style-keymap.md)).

### Changing keys

Rebind any of the keys above in the config file's `keybinding` block. List
only what you change; everything else keeps its default. An action takes one
key or a list:

```yaml
keybinding:
  board:
    page_down: [f, pgdown]   # vim-style paging back
    bottom: [G, end]
    fold_all: z
  group_menu:                # the keys inside the g menu
    assignee: u
```

`jiraffe --init-config` writes every action with its default keys, so you
can see the names. Key names follow Bubble Tea: letters (`A` is shift+a),
symbols (quote them: `"<"`), and `up`, `down`, `enter`, `esc`, `tab`,
`space`, `home`, `end`, `pgup`, `pgdown`, `ctrl+u` and so on. A key can serve
only one action per context, so moving a key to another action means
rebinding its old action too; jiraffe stops with a message that names both.
`esc` is the one shared key: it closes the details, or else clears the
filter.

Refresh moved from `r` to `R`, and `r` now marks the selected issue read.
A config written by an older `jiraffe --init-config` still says
`refresh: [r]`, which clashes with the new `read` action: jiraffe stops
with `"r" is bound to both refresh and read`. Change that line to
`refresh: [R]`, or delete it to keep the default.

Not rebindable: `ctrl+c` (always quits), `1`–`9` (attachments), `esc` to
close a popup, the confirmations before a write to Jira, the edit
menu's `a` and `s`, the copy menu's `y`, `u`, `b` and `B`, and the start screen. `quit` works inside popups too, so
it cannot take a key a popup uses (`y`, `n`, `esc`, `a`, `s`, `u`, `b`, `B`, `h`, `j`, `k`,
`l`, arrows, `enter`, `space`, `tab`, `shift+tab`, or a `group_menu` key).

### Signals

![The signal column: waits on you, who commented last, days stuck in a status, checklist progress; grouped by story and in a narrow layout](docs/images/signals.png)

- **Signal column:** who commented last and how long ago: `me`, `INT`
  (internal colleague), `PO` (product owner or anyone outside), `?` (user
  could not be looked up). Bot and automation comments are ignored.
  `@PO 2d` means the product owner mentioned you 2 days ago and you have not
  answered; it shows instead of the last comment. `nudge 6d` is the reverse:
  your last comment mentions someone, and nobody you mentioned has commented
  since, for `stale_days` or longer. The detail pane says who. It does not set
  the `!` marker.
  `new` means an open issue became yours since you last looked: someone
  assigned it to you, or it came on the board assigned to you. It goes when
  you read the issue, and needs `track_changes`.
  `⧖6d` means an in-progress issue has not changed status for 6 days.
  `☐1/3` means 1 of 3 checklist items is ticked on an unfinished issue. It
  only shows while items are open, and it does not set the `!` marker.
- **Checklist:** read from the `checklist` issue property that a checklist
  app keeps. The detail pane shows the count, the item texts and, when the
  app marks items as mandatory, how many of those are still open ("required
  item(s) open"; a workflow rule can block Done until they are ticked).
  Jira does not say which items are ticked; open the issue for that.
  Boards without the app show no checklist.
- **`!` marker:** someone waits for your answer. Since your own last comment,
  either someone mentioned you (on any open issue, whoever it is assigned to)
  or someone commented on an open issue assigned to you. The detail pane says
  which. A mention in a description does not count, because Jira does not say
  when it was added.
- **Clearing `!`:** comment in Jira, or press `!` when you answered some other
  way or no answer is needed. The marker comes back with the next comment that
  asks you something. Pressing `!` again undoes it. Reading an issue does not
  clear it. The mark is kept on this computer only, and it counts on every
  board that shows the issue. It needs `recent_boards` or `track_changes`.

Jira Cloud hides other users' email addresses, so roles come from Jira group
membership (`po_groups`, then `internal_group_prefixes`).

### Start screen

`jiraffe` without a board id shows the boards you opened recently, newest
first (`recent_boards: true`). `enter` opens one. `/` searches Jira for
boards by name, and by project key when the text looks like one (`GOUD`);
`esc` goes back to the recent list. Typing a number opens that board id.

Behind each of the first five recent boards stands how many open issues need
you and how many changed since you last looked (`3 need you 2 changed`), so
you can see which board to open. jiraffe loads those boards in the background,
at most once every five minutes; `R` counts them again at once. This marks
nothing read. A scrum board counts its active sprint. `board_counts: false`
turns it off.

A scrum board with more than one open sprint (boards that share a filter
often do) first lists its sprints, active ones first: `enter` opens the
chosen sprint, `esc` goes back to the boards.
A board opens with the grouping (`g`) and view (`v`) you
last used on it; a board you never changed starts grouped by `group_by`. The text filter (`/`) and "needs me" (`n`) always start
off, since a filter you forgot about would hide issues.
`d` forgets a board: it leaves the recent list, and its read markers and
remembered view are deleted (handled marks stay). That only changes jiraffe's own history; Jira is not touched. In a
board, `b` comes back here.

### Views

`v` steps through three views, from the most issues to the fewest:

- **all**: every issue in scope, finished ones included. Groups with only
  finished issues start folded.
- **open**: issues not in a done status. The view a board starts in.
- **digest**: only what asks for your attention: issues waiting on you
  (`!`) and issues that changed since you last looked (`●`, `⇄`; see
  below). The most interesting come first: a **reopened** issue (its
  status left done), then waiting on you, then new for you, then other changes, then a
  status that moved back (in progress to to do), then any other status
  move. Finished issues count too, so a new comment on a closed issue
  shows. Reading an issue keeps it in the list until
  the next refresh or view switch, so the cursor does not jump. A board
  you open for the first time has an empty digest: everything on it is
  recorded as read.

On a scrum board the title line shows how long the active sprint still runs
(`Sprint 12 (3 days left)`), or how long ago it should have ended
(`5 days over`). The title line names the view (`· digest ·`). `n` and `/` filter within
any view.

### Changed since you last looked

![An opened card with a "Since you last looked" section: status moved, description changed, one new comment, tagged in the thread](docs/images/what-changed.png)

With `track_changes: true` (the default), jiraffe compares each issue with
how it looked when you last saw it:

- `●` after the `!` column: something you would read changed: summary,
  description, assignee, a new comment by someone else, an attachment, the
  checklist.
- `⇄ Done→To do` in the status column: the status changed, old status
  first. The `⇄` stands out (warning colour) when the issue was reopened
  (it left done), and is faint when it moved forward (to do to in progress
  to done). When the list shows the status as a glyph, the move shows as
  old glyph, arrow, new glyph (`✓→○`), the arrow coloured the same way.
- No marker: Jira updated only fields jiraffe does not show (rank, sprint,
  labels, automation), or nothing changed at all.

The title line counts both (`3 changed 2 moved`). Opening an issue with
`enter` marks it read. Moving to another issue while the details are open
marks that one read after a second, so issues you only pass stay unread. The
details show a **Since you last looked** section, until the next refresh:
the old and new status and assignee, which texts changed, how many new
comments (tagged `● new` in the comment list), added attachments and the
checklist counts. Old texts are not stored, so it says *that* the
description changed, not how.

`r` marks the selected issue read without opening it. On an issue you read
since the last refresh, `r` marks it unread again. `A` opens a small
menu for every shown issue: `s` marks only the status changes read (other
changes keep their `●`), `a` marks everything read. Both act on the shown
issues (the filter and `n` apply). Changes you make yourself with `e` are
not marked. On a terminal of at least 110 × 24 the menu also lists the
issues the chosen option would mark read, grouped like the digest
(reopened, new for you, changed, moved back, moved forward); `j`/`k` choose and `enter`
marks.

Only changes after a first look count. The first time jiraffe shows a
board, nothing is marked: it is recorded as read. So is an issue it has not
shown before, unless that issue is yours and came on the board since your last
look: then it shows as `new`.

### After a refresh

![The refresh summary after R: five cards that changed since the previous load on the left, the chosen card with its status move and new comment on the right](docs/images/refresh.png)

The board stays on screen and usable while `R` loads. When a reload fails, the
title line says so and the loaded board stays. A board loaded 10 or more
minutes ago shows its age (`loaded 2h ago`). `R` also picks up changed columns
and, when the active sprint ended, moves on to the new one; a sprint you chose
yourself stays.

With `refresh_summary: true` (the default), `R` opens a popup when the
fetch brings changes: every issue that changed since the previous load,
with the status move (`⇄ In progress → Done`) and what else changed
(`2 new comment(s) · description`), plus issues new on the board and
issues no longer on it. It is ranked like the digest. `j`/`k` choose,
`enter` jumps to the issue (unfolding its group), `esc` closes. With no
changes the title line says so, and it only gives the count while another
popup is open. The summary compares the two loads only;
it does not mark anything read, and it does not need `track_changes`.

On a terminal of at least 110 × 24 the summary splits in two: the issues
on the left, one line each, and the chosen issue on the right with what
changed, its description and latest comments. `J`/`K` scroll the
preview (in both wide popups). The preview marks nothing read. Smaller
terminals keep the one-column popup.

### Local state

jiraffe remembers boards in one file, `~/.local/state/jiraffe/state.json`
(or `$XDG_STATE_HOME/jiraffe/state.json`): the boards you opened
and how you left each one (`recent_boards`) and, per issue, the update time you last saw
plus a small snapshot to tell what changed (`track_changes`): status (with its category) and
assignee (id and name), attachment ids, checklist counts, and hashes of
summary and description, not their text. It also holds which issues you
marked handled with `!`, for a year. Nothing in it is sent to Jira. Boards not opened and
issues neither updated nor loaded for 90 days are dropped automatically, so the file stays
small. Deleting it is safe: jiraffe starts fresh with nothing marked. With
both settings off jiraffe neither reads nor writes it.

### Glyphs

jiraffe uses plain Unicode by default, which every font has. With
`nerd_font: true` it draws [Nerd Font](https://www.nerdfonts.com/) glyphs:

| Meaning | Default | `nerd_font: true` |
|---------|---------|-------------------|
| Stale: days in status | `⧖` U+29D6 | `nf-md-timer_sand` U+F051F |
| Checklist: items ticked of total | `☐` U+2610 | `nf-md-format_list_checks` U+F0756 |
| Changed since you last looked | `●` U+25CF | `nf-oct-dot_fill` U+F444 |
| Status changed since you last looked | `⇄` U+21C4 | `nf-md-swap_horizontal` U+F04E1 |
| Status: to do (narrow lists) | `○` U+25CB | `nf-fa-circle_o` U+F10C |
| Status: in progress (narrow lists) | `◑` U+25D1 | `nf-fa-adjust` U+F042 |
| Status: done (narrow lists) | `✓` U+2713 | `nf-fa-check` U+F00C |

`jiraffe --glyphs` prints them in your terminal. If the Nerd Font column
shows a box or nothing, your font lacks them: leave `nerd_font` off.

### Small terminals

The list fits its columns to the width it has, so the summary stays:

- **100+ columns:** every column.
- **72-99:** shorter status and signal, the assignee's first name.
- **52-71:** the status as a glyph (`○` to do, `◑` in progress, `✓` done),
  the assignee's initials.
- **Under 52:** two lines per issue, the summary on the second.

Grouped by assignee, the assignee column is left out. Grouped by column, a
status equal to the column's name is left out, so the others stand out. The title line drops
the grouping and view first and keeps the counts; the footer keeps `?` and
`q`. Below 40×8 jiraffe only says how much room it needs.

With details open (`enter`), `layout: auto` puts them beside the list from
110 columns, below the list on narrower terminals with at least 34 rows,
and full-screen otherwise. `layout: split`, `portrait` or `single` picks
one. `+` zooms the details (the list shrinks to a strip, then hides), `_`
zooms back, and `]`/`[` page through issues without leaving the details.

### Themes

`theme: ansi` (the default) uses your terminal's 16 colours, so jiraffe
follows the terminal theme. The [Catppuccin](https://catppuccin.com)
themes use their own palette in true colour: pick the flavour your
terminal uses, `catppuccin-latte`, `catppuccin-frappe`,
`catppuccin-macchiato` or `catppuccin-mocha`. They colour text and popups
only, never the terminal background.

### Opening issues

`o` opens the issue in your browser. Without a `browser` setting jiraffe
uses the first installed command in `$BROWSER` (colon-separated, `%s` marks
the URL), then:

- **WSL:** `wslview` when installed, otherwise
  `rundll32.exe url.dll,FileProtocolHandler`. Both open the Windows default
  browser.
- **macOS:** `open`.
- **Linux:** `xdg-open`.

### Copying

`y` opens a menu with what it can copy from the selected issue: `y` the key,
`u` the URL, and a branch name in two versions: `b` with the key
(`202612_WEB-1311`), `B` with the summary (`202612_validate-postcodes`, at most
50 characters after the date, without a leading `BE -`, `FE -`, `GO -`, `PO -` or
`GO test -`). Both start with the current year and month.

jiraffe asks the terminal to set the clipboard (OSC 52), which also works over
SSH. Not every terminal allows it, and jiraffe cannot tell when it is refused.
In tmux, set `set-clipboard on`.

### Editing issues

The plain keys only change what you see. Changes to an issue in Jira sit
behind `e`, which opens the edit menu for the selected issue. The menu shows
only the actions enabled in the config, and `e` is hidden when none is.
Every change asks you to confirm before anything is sent. The accept button
has focus: `enter` or `space` presses it, `tab` (or `h`/`l`, arrows) moves to
Cancel. `y` always accepts, `n` or `esc` always cancels, other keys do
nothing.
After a change the board reloads; `e` waits until that is done. When Jira refuses, its error shows in the
title line.

- **`e a`: assign to me** (`allow_edits: [assign]`). Asks whether to assign
  the issue to you. Issues that are already yours are skipped. Your API
  token needs permission to assign issues in the project.
- **`e s`: change status** (`allow_edits: [status]`). jiraffe asks Jira
  which transitions the workflow allows from the current status, and lists
  them by target status. Select one with `j`/`k` or its number, then
  accept. Nothing is selected at first, so accepting right away only
  reminds you to choose. Transitions that need extra fields (a resolution,
  for example) fail with Jira's error: use `o` and change those in the
  browser.

### Comments and mentions

The detail pane shows the comments jiraffe loaded, newest first. When Jira has
more, it says how many are missing. A mention shows the name when that person
is an assignee or commenter on the loaded board, `@you` for yourself, and
`@someone` otherwise.

### Attachments

The detail pane lists an issue's attachments with a number, and images in
the description show that number (`[image 1: menu.png]`). Press the number
to open the file in your browser: PNG, JPEG, WebP and BMP images are shown
at full size, other files (PDF, GIF, …) are downloaded. The browser's own
Jira login is used, so the API token never leaves jiraffe. jiraffe does not
draw images in the terminal.

## Develop

The images in `docs/images` show a made-up board, not real Jira data.
`docs/images/announcement.png` is a 1200×675 card for sharing jiraffe in chat.

```sh
go test ./...
go vet ./...
```

Design decisions are recorded in [`docs/adr/`](docs/adr/).

## License

Copyright (C) 2026 LiquidMonkey

jiraffe is free software: you can redistribute it and/or modify it under
the terms of the GNU General Public License as published by the Free
Software Foundation, either version 3 of the License, or (at your option)
any later version. It is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; see [LICENSE](LICENSE) for details.
