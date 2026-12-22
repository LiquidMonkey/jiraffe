# 0020. Copy menu through the terminal's clipboard

Date: 2026-12-22

## Status

Accepted

## Context

An issue's key, URL and a branch name are needed outside jiraffe all day, and
could only be selected with the mouse. Setting the clipboard can go through a
command per platform (`xclip`, `wl-copy`, `pbcopy`, `clip.exe`) or through the
terminal itself (OSC 52).

## Decision

- `y` opens a menu (ADR 0008): `y` key, `u` URL, `b` and `B` branch
  name, each shown with the text it copies. The keys inside are fixed, like the edit menu's.
- OSC 52, through Bubble Tea. It needs no installed command and works over SSH
  and in WSL.
- Two fixed branch formats: `b` gives `yyyymm_KEY-123`, `B` gives
  `yyyymm_summary-in-dashes`, without a leading role ("BE - ", "PO test - "). No setting: a template can come when someone
  needs another format.
- **The branch name gets pasted into a shell, and the summary is untrusted.**
  Text from Jira only adds ASCII letters, digits, `-` and `_`.

## Consequences

- A terminal can refuse OSC 52 without telling jiraffe, so "copied" means sent.
- The jiraffe that writes the clipboard is `Root`: board messages are tagged,
  and Bubble Tea would not recognise its own message in a tag.
- `y` is taken on the board. A config that already binds `y` stops with a
  message naming both actions.
