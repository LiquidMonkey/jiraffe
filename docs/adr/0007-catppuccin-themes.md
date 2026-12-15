# 0007. Catppuccin themes besides the ANSI default

Date: 2026-12-15

## Status

Accepted

## Context

The UI's colours come from one theme built on the terminal's 16 ANSI
colours, so it follows any terminal theme. That has limits: the accent
(badges, group headers, key names) is ANSI 8, "bright black". In Catppuccin
terminal themes that is a dim surface colour, so the badge text (ANSI 0 on
8) is nearly invisible and group headers are faint. Catppuccin is a common
terminal theme, and the theme struct was built to allow other palettes.

## Decision

- A `theme` setting: `ansi` (default) or one of the four Catppuccin
  flavours, `catppuccin-latte`, `catppuccin-frappe`,
  `catppuccin-macchiato`, `catppuccin-mocha`.
- Catppuccin themes use the official palette in true colour, mapped by role:
  accent mauve, issue keys sapphire, in progress yellow, done green, PO
  pink, internal teal, mine blue, warnings red, changed peach, checklist
  lavender, popups surface0 on base.
- Themes set foregrounds (and popup backgrounds) only, never the screen
  background, so the user picks the flavour that matches their terminal.
- The theme is set once at start-up (`ui.SetTheme`); `config.Themes` and
  `ui.ThemeNames` list the same names, and a test keeps them equal.
- Two theme fields are new for every theme: `Border` and `BorderFocus`,
  the pane divider and its colour beside the focused details.

## Consequences

- Catppuccin users get readable badges and headers without changing their
  terminal palette.
- True colour is needed for the Catppuccin themes; terminals without it
  get lipgloss's nearest colours.
- Another palette is one `theme` value plus a mapping function.
