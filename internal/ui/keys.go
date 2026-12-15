package ui

import (
	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/table"
)

// keyMap holds jiraffe's own bindings plus the list's navigation bindings,
// so the footer and the keys overlay can show both.
type keyMap struct {
	nav  table.KeyMap
	Open key.Binding
	Fold key.Binding
	// FoldAll and UnfoldAll fold or unfold every shown group.
	FoldAll   key.Binding
	UnfoldAll key.Binding
	// Group opens the group-by menu (c column, p parent, a assignee).
	Group  key.Binding
	View   key.Binding
	Needed key.Binding
	// Edit opens the edit menu for the selected issue: the changes jiraffe
	// writes to Jira (assign, status) all sit behind it, so the plain keys
	// only change the view.
	Edit key.Binding
	// Back returns to the board list (start screen).
	Back key.Binding
	// ReadAll marks every visible changed issue as read.
	ReadAll key.Binding
	// OpenBrowser opens the issue in the browser; Open shows details.
	OpenBrowser key.Binding
	// Attachment opens attachment 1-9 of the selected issue.
	Attachment  key.Binding
	Refresh     key.Binding
	Search      key.Binding
	ClearSearch key.Binding
	Close       key.Binding
	Switch      key.Binding
	// Zoom and Unzoom step the details through split, wide and full;
	// Next and Prev move to the next or previous issue while details are
	// open (docs/adr/0006-layout-for-small-terminals.md). ScrollDown and
	// ScrollUp scroll the open details without leaving the list.
	Zoom       key.Binding
	Unzoom     key.Binding
	Next       key.Binding
	Prev       key.Binding
	ScrollDown key.Binding
	ScrollUp   key.Binding
	Help       key.Binding
	Quit       key.Binding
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
			key.WithHelp("space", "fold"),
		),
		FoldAll: key.NewBinding(
			key.WithKeys("-"),
			key.WithHelp("-", "fold all"),
		),
		UnfoldAll: key.NewBinding(
			key.WithKeys("="),
			key.WithHelp("=", "unfold all"),
		),
		Group: key.NewBinding(
			key.WithKeys("g"),
			key.WithHelp("g", "group by…"),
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
		ReadAll: key.NewBinding(
			key.WithKeys("A"),
			key.WithHelp("A", "all read"),
		),
		OpenBrowser: key.NewBinding(
			key.WithKeys("o"),
			key.WithHelp("o", "browser"),
		),
		Attachment: key.NewBinding(
			key.WithKeys("1", "2", "3", "4", "5", "6", "7", "8", "9"),
			key.WithHelp("1-9", "attachment"),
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
			key.WithHelp("esc", "close"),
			key.WithDisabled(),
		),
		Switch: key.NewBinding(
			key.WithKeys("tab"),
			key.WithHelp("tab", "pane"),
			key.WithDisabled(),
		),
		Zoom: key.NewBinding(
			key.WithKeys("+"),
			key.WithHelp("+", "zoom"),
			key.WithDisabled(),
		),
		Unzoom: key.NewBinding(
			key.WithKeys("_"),
			key.WithHelp("_", "unzoom"),
			key.WithDisabled(),
		),
		Next: key.NewBinding(
			key.WithKeys("]"),
			key.WithHelp("]", "next"),
			key.WithDisabled(),
		),
		Prev: key.NewBinding(
			key.WithKeys("["),
			key.WithHelp("[", "prev"),
			key.WithDisabled(),
		),
		ScrollDown: key.NewBinding(
			key.WithKeys("J"),
			key.WithHelp("J", "scroll details down"),
			key.WithDisabled(),
		),
		ScrollUp: key.NewBinding(
			key.WithKeys("K"),
			key.WithHelp("K", "scroll details up"),
			key.WithDisabled(),
		),
		Help: key.NewBinding(
			key.WithKeys("?"),
			key.WithHelp("?", "keys"),
		),
		Quit: key.NewBinding(
			key.WithKeys("q", "ctrl+c"),
			key.WithHelp("q", "quit"),
		),
	}
}

// footerKeys lists the bindings the footer offers, most useful first; it
// shows as many as fit. ? and q are pinned separately (pinnedKeys).
func (k keyMap) footerKeys(detail bool) []key.Binding {
	if detail {
		return []key.Binding{k.Close, k.Next, k.Switch, k.Zoom, k.OpenBrowser, k.Edit, k.Search, k.Needed, k.Group, k.View, k.Back}
	}
	return []key.Binding{k.Open, k.OpenBrowser, k.Search, k.Needed, k.Edit, k.Group, k.View, k.Back, k.Refresh}
}

// pinnedKeys are always shown, at the right end of the footer.
func (k keyMap) pinnedKeys() []key.Binding {
	return []key.Binding{k.Help, k.Quit}
}

// keyGroup is one column of the keys overlay.
type keyGroup struct {
	title    string
	bindings []key.Binding
}

// groups lists every binding for the keys overlay, by purpose.
func (k keyMap) groups() []keyGroup {
	return []keyGroup{
		{"Move", []key.Binding{k.nav.LineUp, k.nav.LineDown, k.nav.PageUp, k.nav.PageDown, k.nav.HalfPageUp, k.nav.HalfPageDown, k.nav.GotoTop, k.nav.GotoBottom}},
		{"View", []key.Binding{k.Group, k.View, k.Needed, k.Search, k.ClearSearch, k.Fold, k.FoldAll, k.UnfoldAll}},
		{"Issue", []key.Binding{k.Open, k.Close, k.Switch, k.Zoom, k.Unzoom, k.Next, k.Prev, k.ScrollDown, k.ScrollUp, k.OpenBrowser, k.Attachment, k.Edit}},
		{"App", []key.Binding{k.Refresh, k.ReadAll, k.Back, k.Help, k.Quit}},
	}
}
