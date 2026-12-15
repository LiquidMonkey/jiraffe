package ui

import (
	"image/color"

	"charm.land/lipgloss/v2"
)

// Theme names, as the theme setting spells them. ThemeNames lists them all.
const (
	ThemeANSI                = "ansi"
	ThemeCatppuccinLatte     = "catppuccin-latte"
	ThemeCatppuccinFrappe    = "catppuccin-frappe"
	ThemeCatppuccinMacchiato = "catppuccin-macchiato"
	ThemeCatppuccinMocha     = "catppuccin-mocha"
)

// ThemeNames lists every theme, default first.
var ThemeNames = []string{ThemeANSI, ThemeCatppuccinLatte, ThemeCatppuccinFrappe, ThemeCatppuccinMacchiato, ThemeCatppuccinMocha}

var themes = map[string]theme{
	ThemeANSI:                ansiTheme,
	ThemeCatppuccinLatte:     catppuccin(latte),
	ThemeCatppuccinFrappe:    catppuccin(frappe),
	ThemeCatppuccinMacchiato: catppuccin(macchiato),
	ThemeCatppuccinMocha:     catppuccin(mocha),
}

// flavor holds the Catppuccin colours jiraffe uses, from the official
// palette (https://catppuccin.com/palette).
type flavor struct {
	pink, mauve, red, peach, yellow, green, teal, sapphire, blue, lavender string
	text, subtext0, overlay2, surface2, surface0, base, crust              string
}

var (
	latte = flavor{
		pink: "#ea76cb", mauve: "#8839ef", red: "#d20f39", peach: "#fe640b", yellow: "#df8e1d",
		green: "#40a02b", teal: "#179299", sapphire: "#209fb5", blue: "#1e66f5", lavender: "#7287fd",
		text: "#4c4f69", subtext0: "#6c6f85", overlay2: "#7c7f93", surface2: "#acb0be",
		surface0: "#ccd0da", base: "#eff1f5", crust: "#dce0e8",
	}
	frappe = flavor{
		pink: "#f4b8e4", mauve: "#ca9ee6", red: "#e78284", peach: "#ef9f76", yellow: "#e5c890",
		green: "#a6d189", teal: "#81c8be", sapphire: "#85c1dc", blue: "#8caaee", lavender: "#babbf1",
		text: "#c6d0f5", subtext0: "#a5adce", overlay2: "#949cbb", surface2: "#626880",
		surface0: "#414559", base: "#303446", crust: "#232634",
	}
	macchiato = flavor{
		pink: "#f5bde6", mauve: "#c6a0f6", red: "#ed8796", peach: "#f5a97f", yellow: "#eed49f",
		green: "#a6da95", teal: "#8bd5ca", sapphire: "#7dc4e4", blue: "#8aadf4", lavender: "#b7bdf8",
		text: "#cad3f5", subtext0: "#a5adcb", overlay2: "#939ab7", surface2: "#5b6078",
		surface0: "#363a4f", base: "#24273a", crust: "#181926",
	}
	mocha = flavor{
		pink: "#f5c2e7", mauve: "#cba6f7", red: "#f38ba8", peach: "#fab387", yellow: "#f9e2af",
		green: "#a6e3a1", teal: "#94e2d5", sapphire: "#74c7ec", blue: "#89b4fa", lavender: "#b4befe",
		text: "#cdd6f4", subtext0: "#a6adc8", overlay2: "#9399b2", surface2: "#585b70",
		surface0: "#313244", base: "#1e1e2e", crust: "#11111b",
	}
)

// catppuccin maps a flavour onto jiraffe's theme. It sets foregrounds only
// (and popup backgrounds), so it suits a terminal using the same flavour.
func catppuccin(f flavor) theme {
	c := func(hex string) color.Color { return lipgloss.Color(hex) }
	return theme{
		Panel:  c(f.surface0),
		Card:   c(f.base),
		Text:   c(f.text),
		Accent: c(f.mauve),
		OnAcc:  c(f.crust),
		Muted:  c(f.subtext0),

		IssueKey:   c(f.sapphire),
		ToDo:       c(f.text),
		InProgress: c(f.yellow),
		Done:       c(f.green),
		Me:         c(f.green),
		Internal:   c(f.teal),
		PO:         c(f.pink),
		Unknown:    c(f.overlay2),
		Mine:       c(f.blue),
		Warn:       c(f.red),
		Checklist:  c(f.lavender),
		Changed:    c(f.peach),

		Border:      c(f.surface2),
		BorderFocus: c(f.mauve),
	}
}
