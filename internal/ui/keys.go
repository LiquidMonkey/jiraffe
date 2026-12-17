package ui

import (
	"slices"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/table"

	"github.com/LiquidMonkey/jiraffe/internal/keymap"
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
	// Group opens the group-by menu (ByColumn, ByParent, ByEpic, ByAssignee).
	Group  key.Binding
	View   key.Binding
	Needed key.Binding
	// Edit opens the edit menu for the selected issue: the changes jiraffe
	// writes to Jira (assign, status) all sit behind it, so the plain keys
	// only change the view.
	Edit key.Binding
	// Back returns to the board list (start screen).
	Back key.Binding
	// Read marks the selected issue read; ReadAll opens the mark-read menu
	// for every shown issue: status changes only, or everything.
	Read    key.Binding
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
	// ScrollUp move the pane without focus: they scroll the details from
	// the list, and move the list from the details.
	Zoom       key.Binding
	Unzoom     key.Binding
	Next       key.Binding
	Prev       key.Binding
	ScrollDown key.Binding
	ScrollUp   key.Binding
	Help       key.Binding
	Quit       key.Binding
	// ByColumn, ByParent, ByEpic and ByAssignee are the group-by menu's items.
	ByColumn   key.Binding
	ByParent   key.Binding
	ByEpic     key.Binding
	ByAssignee key.Binding
}

// binding makes the binding for an action in km; help names it, and its
// first key stands for all of them in the footer and keys overlay.
func binding(km keymap.Map, context, action, help string) key.Binding {
	keys := km.Keys(context, action)
	return key.NewBinding(key.WithKeys(keys...), key.WithHelp(keyLabel(keys), help))
}

func newKeyMap(nav table.KeyMap, km keymap.Map) keyMap {
	bind := func(action, help string) key.Binding { return binding(km, keymap.Board, action, help) }
	// off is bind for a binding that starts disabled: layout turns it on
	// when the details are open.
	off := func(action, help string) key.Binding {
		b := bind(action, help)
		b.SetEnabled(false)
		return b
	}
	menu := func(action, help string) key.Binding { return binding(km, keymap.GroupMenu, action, help) }
	quit := bind(keymap.Quit, "quit")
	// ctrl+c always quits, whatever quit is bound to.
	quit.SetKeys(append(slices.Clone(quit.Keys()), "ctrl+c")...)
	return keyMap{
		nav:         nav,
		Open:        bind(keymap.Details, "details"),
		Fold:        bind(keymap.Fold, "fold"),
		FoldAll:     bind(keymap.FoldAll, "fold all"),
		UnfoldAll:   bind(keymap.UnfoldAll, "unfold all"),
		Group:       bind(keymap.Group, "group by…"),
		View:        bind(keymap.View, "all/open/digest"),
		Needed:      bind(keymap.NeedsMe, "needs me"),
		Edit:        bind(keymap.Edit, "edit"),
		Back:        bind(keymap.Boards, "boards"),
		Read:        bind(keymap.Read, "mark read"),
		ReadAll:     bind(keymap.ReadAll, "mark all read"),
		OpenBrowser: bind(keymap.Browser, "browser"),
		Attachment: key.NewBinding(
			key.WithKeys("1", "2", "3", "4", "5", "6", "7", "8", "9"),
			key.WithHelp("1-9", "attachment"),
		),
		Refresh:     bind(keymap.Refresh, "refresh"),
		Search:      bind(keymap.Filter, "filter"),
		ClearSearch: bind(keymap.ClearFilter, "clear filter"),
		Close:       off(keymap.Close, "close"),
		Switch:      off(keymap.Pane, "pane"),
		Zoom:        off(keymap.Zoom, "zoom"),
		Unzoom:      off(keymap.Unzoom, "unzoom"),
		Next:        off(keymap.Next, "next"),
		Prev:        off(keymap.Prev, "prev"),
		ScrollDown:  off(keymap.ScrollDown, "other pane down"),
		ScrollUp:    off(keymap.ScrollUp, "other pane up"),
		Help:        bind(keymap.Keys, "keys"),
		Quit:        quit,

		ByColumn:   menu(keymap.ByColumn, "column"),
		ByParent:   menu(keymap.ByParent, "parent"),
		ByEpic:     menu(keymap.ByEpic, "epic"),
		ByAssignee: menu(keymap.ByAssignee, "assignee"),
	}
}

// navKeyMap is the list's movement bindings, from km.
func navKeyMap(km keymap.Map) table.KeyMap {
	bind := func(action, help string) key.Binding { return binding(km, keymap.Board, action, help) }
	return table.KeyMap{
		LineUp:       bind(keymap.Up, "up"),
		LineDown:     bind(keymap.Down, "down"),
		PageUp:       bind(keymap.PageUp, "page up"),
		PageDown:     bind(keymap.PageDown, "page down"),
		HalfPageUp:   bind(keymap.HalfPageUp, "half up"),
		HalfPageDown: bind(keymap.HalfPageDown, "half down"),
		GotoTop:      bind(keymap.Top, "top"),
		GotoBottom:   bind(keymap.Bottom, "bottom"),
	}
}

// arrows shows arrow keys as arrows in help.
var arrows = map[string]string{"up": "↑", "down": "↓", "left": "←", "right": "→"}

// keyLabel is how an action's keys show in help: the first key, or for an
// arrow the arrow plus the next key ("↑/k").
func keyLabel(keys []string) string {
	a, ok := arrows[keys[0]]
	if !ok {
		return keys[0]
	}
	if len(keys) > 1 {
		return a + "/" + keys[1]
	}
	return a
}

// footerKeys lists the bindings the footer offers, most useful first; it
// shows as many as fit. ? and q are pinned separately (pinnedKeys).
func (k keyMap) footerKeys(detail bool) []key.Binding {
	if detail {
		return []key.Binding{k.Close, k.Next, k.Switch, k.Zoom, k.OpenBrowser, k.Edit, k.Search, k.Needed, k.Group, k.View, k.Back}
	}
	return []key.Binding{k.Open, k.OpenBrowser, k.Read, k.Search, k.Needed, k.Edit, k.Group, k.View, k.Back, k.Refresh}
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
		{"App", []key.Binding{k.Refresh, k.Read, k.ReadAll, k.Back, k.Help, k.Quit}},
	}
}
