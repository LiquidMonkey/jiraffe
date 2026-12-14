# jiraffe

A terminal digest of a Jira board. Instead of clicking through every card to
see whether it is still active and whether someone is waiting on you,
jiraffe shows the board as a compact, grouped list with signals per issue:

```
jiraffe · Website Backlog · Sprint 12 · digest · by column · 26 issues

  Key        Status         Signal       Assignee           Summary
▾ To do (12)
  WEB-1339   To do                       –                  Context control center
! WEB-930    In progress    INT 9d ⧖8d   –                  Events on website
▾ In progress (14)
! WEB-1311   In progress    PO 2d        Alex               BE - Documentation
```

jiraffe only reads from Jira, with two opt-in exceptions: with
`allow_assign: true` it can assign an issue to you, and with
`allow_transition: true` it can change an issue's status. It never creates,
edits fields or comments.

## Install

Requires Go 1.27 or newer.

```sh
go install github.com/LiquidMonkey/jiraffe/cmd/jiraffe@latest
```

## Configure

### API token

Create a token at <https://id.atlassian.com/manage-profile/security/api-tokens>.
jiraffe reads it from `JIRA_API_TOKEN` only, never from a file. Pass it per
run from your password manager instead of exporting it in your shell
profile. For example, with Proton Pass in `~/.zshrc`:

```zsh
jiraffe() {
  JIRA_API_TOKEN="$(pass-cli item view --vault-name Work --item-title 'Jira API token' --field token)" \
    ~/go/bin/jiraffe "$@"
}
```

### Config file

`~/.config/jiraffe/config.yaml` (or `$XDG_CONFIG_HOME/jiraffe/config.yaml`,
or the path in `JIRAFFE_CONFIG`). All keys are optional; `JIRA_URL` and
`JIRA_EMAIL` override `url` and `email`.

```yaml
url: https://example.atlassian.net
email: you@example.com

# Commenters in one of these Jira groups count as product owner (PO).
po_groups: [flink-product-owner]
# Commenters in a group starting with one of these count as internal (INT).
# Anyone else counts as PO.
internal_group_prefixes: [flink-]
# In-progress issues without a status change for this many days are stale.
stale_days: 5
# Command that opens issues; the URL replaces {url} or is appended.
# Leave out to auto-detect (see "Opening issues").
# browser: [wslview]
# Draw Nerd Font glyphs instead of plain Unicode ones. Run jiraffe --glyphs
# to see whether your terminal font has them.
# nerd_font: true
# Writes to Jira, both off by default, both in the e (edit) menu and asked
# y/n first. Leave them out to stay read-only.
# Assign the selected issue to you:
# allow_assign: true
# Change the selected issue's status (a workflow transition):
# allow_transition: true
```

Unknown keys are rejected, so a token pasted into the file fails loudly.

## Use

```sh
jiraffe <board-id>             # interactive
jiraffe --plain <board-id>     # plain table on stdout, open issues
jiraffe --plain --all <board-id>
jiraffe --sprint "Q4 2026" <board-id>   # a chosen sprint, by (part of its) name or id
jiraffe --glyphs               # check whether your font has the Nerd Font glyphs
```

The board id is the number in the board URL:
`…/jira/software/projects/WEB/boards/112` → `jiraffe 112`.

Scrum boards show the active sprint, like Jira's board page. With no
active sprint they show the next future sprint (the first under the
backlog), marked "not started" in the title. `--sprint` picks one yourself:
a sprint id, its name, or a part of one name, case ignored. Flags go before
the board id. Kanban boards, and scrum boards with no open sprint, show the
whole board.

### Keys

| Key | Action |
|-----|--------|
| `j` / `k`, arrows | move |
| `enter` | open details (on a group header: fold/unfold) |
| `tab` | switch between list and details (wide terminals) |
| `esc` | close details, or clear the filter |
| `space` | fold/unfold the current group |
| `g` | group by column → parent → assignee |
| `v` | switch digest (open issues) / all cards |
| `n` | show only issues that need me |
| `e` | edit menu: `a` assign to me, `s` change status (see "Editing issues") |
| `/` | filter by key, summary, status, assignee or parent |
| `o` | open the issue in the browser |
| `1`–`9` | open attachment 1–9 of the issue in the browser |
| `r` | refresh from Jira |
| `?` | all keys |
| `q` | quit |

### Signals

- **Signal column:** who commented last and how long ago: `me`, `INT`
  (internal colleague), `PO` (product owner or anyone outside), `?` (user
  could not be looked up). Bot and automation comments are ignored.
  `⧖6d` means an in-progress issue has not changed status for 6 days.
  `☐1/3` means 1 of 3 checklist items is ticked on an unfinished issue. It
  only shows while items are open, and it does not set the `!` marker.
- **Checklist:** read from the `checklist` issue property that a checklist
  app keeps. The detail pane shows the count, open mandatory items and the
  item texts. Jira does not say which items are ticked; open the issue for
  that. Boards without the app show no checklist.
- **`!` marker:** the issue waits on you. Either someone else commented last
  on an issue that is yours or unassigned, or your own in-progress issue
  went stale. The detail pane says which.

Jira Cloud hides other users' email addresses, so roles come from Jira group
membership (`po_groups`, then `internal_group_prefixes`).

### Glyphs

jiraffe uses plain Unicode by default, which every font has. With
`nerd_font: true` it draws [Nerd Font](https://www.nerdfonts.com/) glyphs:

| Meaning | Default | `nerd_font: true` |
|---------|---------|-------------------|
| Stale: days in status | `⧖` U+29D6 | `nf-md-timer_sand` U+F051F |
| Checklist: items ticked of total | `☐` U+2610 | `nf-md-format_list_checks` U+F0756 |

`jiraffe --glyphs` prints them in your terminal. If the Nerd Font column
shows a box or nothing, your font lacks them: leave `nerd_font` off.

### Opening issues

`o` opens the issue in your browser. Without a `browser` setting jiraffe
uses the first installed command in `$BROWSER` (colon-separated, `%s` marks
the URL), then:

- **WSL:** `wslview` when installed, otherwise
  `rundll32.exe url.dll,FileProtocolHandler`. Both open the Windows default
  browser.
- **macOS:** `open`.
- **Linux:** `xdg-open`.

### Editing issues

The plain keys only change what you see. Changes to an issue in Jira sit
behind `e`, which opens the edit menu for the selected issue. The menu shows
only the actions enabled in the config, and `e` is hidden when none is.
Every change asks `y`/`n` before anything is sent; any other key cancels.
After a change the board reloads. When Jira refuses, its error shows in the
title line.

- **`e a`: assign to me** (`allow_assign: true`). Asks whether to assign
  the issue to you. Issues that are already yours are skipped. Your API
  token needs permission to assign issues in the project.
- **`e s`: change status** (`allow_transition: true`). jiraffe asks Jira
  which transitions the workflow allows from the current status, and lists
  them by target status. Pick one with `j`/`k` and `enter`, or its number,
  then confirm with `y`. Transitions that need extra fields (a resolution,
  for example) fail with Jira's error: use `o` and change those in the
  browser.

### Attachments

The detail pane lists an issue's attachments with a number, and images in
the description show that number (`[image 1: menu.png]`). Press the number
to open the file in your browser: PNG, JPEG, WebP and BMP images are shown
at full size, other files (PDF, GIF, …) are downloaded. The browser's own
Jira login is used, so the API token never leaves jiraffe. jiraffe does not
draw images in the terminal.

## Develop

```sh
go test ./...
go vet ./...
```

Design decisions are recorded in [`docs/adr/`](docs/adr/).
