package ui

import (
	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/table"
)

// keyMap holds jiraffe's own bindings plus the table's navigation bindings,
// so the help footer can show both.
type keyMap struct {
	nav  table.KeyMap
	Help key.Binding
	Quit key.Binding
}

func newKeyMap() keyMap {
	return keyMap{
		nav: table.DefaultKeyMap(),
		Help: key.NewBinding(
			key.WithKeys("?"),
			key.WithHelp("?", "more keys"),
		),
		Quit: key.NewBinding(
			key.WithKeys("q", "ctrl+c"),
			key.WithHelp("q", "quit"),
		),
	}
}

// ShortHelp implements help.KeyMap.
func (k keyMap) ShortHelp() []key.Binding {
	return []key.Binding{k.nav.LineUp, k.nav.LineDown, k.Help, k.Quit}
}

// FullHelp implements help.KeyMap.
func (k keyMap) FullHelp() [][]key.Binding {
	return [][]key.Binding{
		{k.nav.LineUp, k.nav.LineDown, k.nav.PageUp, k.nav.PageDown},
		{k.nav.HalfPageUp, k.nav.HalfPageDown, k.nav.GotoTop, k.nav.GotoBottom},
		{k.Help, k.Quit},
	}
}
