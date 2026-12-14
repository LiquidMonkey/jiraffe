package ui

import (
	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/table"
)

// keyMap holds jiraffe's own bindings plus the list's navigation bindings,
// so the help footer can show both.
type keyMap struct {
	nav    table.KeyMap
	Open   key.Binding
	Fold   key.Binding
	Group  key.Binding
	View   key.Binding
	Needed key.Binding
	// Edit opens the edit menu for the selected issue: the changes jiraffe
	// writes to Jira (assign, status) all sit behind it, so the plain keys
	// only change the view.
	Edit key.Binding
	// Back returns to the board list (start screen).
	Back key.Binding
	// SeenAll marks every visible changed issue as seen.
	SeenAll key.Binding
	// OpenBrowser opens the issue in the browser; Open shows details.
	OpenBrowser key.Binding
	// Attachment opens attachment 1-9 of the selected issue.
	Attachment  key.Binding
	Refresh     key.Binding
	Search      key.Binding
	ClearSearch key.Binding
	Close       key.Binding
	Switch      key.Binding
	Help        key.Binding
	Quit        key.Binding
}

func newKeyMap(nav table.KeyMap) keyMap {
	return keyMap{
		nav: nav,
		Open: key.NewBinding(
			key.WithKeys("enter"),
			key.WithHelp("enter", "details"),
		),
		Fold: key.NewBinding(
			key.WithKeys("space"),
			key.WithHelp("space", "fold group"),
		),
		Group: key.NewBinding(
			key.WithKeys("g"),
			key.WithHelp("g", "group by"),
		),
		View: key.NewBinding(
			key.WithKeys("v"),
			key.WithHelp("v", "digest/all"),
		),
		Needed: key.NewBinding(
			key.WithKeys("n"),
			key.WithHelp("n", "needs me"),
		),
		Edit: key.NewBinding(
			key.WithKeys("e"),
			key.WithHelp("e", "edit"),
		),
		Back: key.NewBinding(
			key.WithKeys("b"),
			key.WithHelp("b", "boards"),
		),
		SeenAll: key.NewBinding(
			key.WithKeys("A"),
			key.WithHelp("A", "mark all seen"),
		),
		OpenBrowser: key.NewBinding(
			key.WithKeys("o"),
			key.WithHelp("o", "open in browser"),
		),
		Attachment: key.NewBinding(
			key.WithKeys("1", "2", "3", "4", "5", "6", "7", "8", "9"),
			key.WithHelp("1-9", "open attachment"),
		),
		Refresh: key.NewBinding(
			key.WithKeys("r"),
			key.WithHelp("r", "refresh"),
		),
		Search: key.NewBinding(
			key.WithKeys("/"),
			key.WithHelp("/", "filter"),
		),
		ClearSearch: key.NewBinding(
			key.WithKeys("esc"),
			key.WithHelp("esc", "clear filter"),
		),
		Close: key.NewBinding(
			key.WithKeys("esc"),
			key.WithHelp("esc", "close details"),
			key.WithDisabled(),
		),
		Switch: key.NewBinding(
			key.WithKeys("tab"),
			key.WithHelp("tab", "switch pane"),
			key.WithDisabled(),
		),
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
	return []key.Binding{k.Open, k.Close, k.OpenBrowser, k.Search, k.Needed, k.Edit, k.Group, k.View, k.Back, k.Help, k.Quit}
}

// FullHelp implements help.KeyMap.
func (k keyMap) FullHelp() [][]key.Binding {
	return [][]key.Binding{
		{k.nav.LineUp, k.nav.LineDown, k.nav.PageUp, k.nav.PageDown},
		{k.nav.HalfPageUp, k.nav.HalfPageDown, k.nav.GotoTop, k.nav.GotoBottom},
		{k.Open, k.Close, k.Switch, k.Fold},
		{k.OpenBrowser, k.Attachment, k.Search, k.Refresh},
		{k.Needed, k.Edit, k.Group, k.View},
		{k.SeenAll, k.Back},
		{k.Help, k.Quit},
	}
}
