// Package keymap: rebindable actions, default keys, keybinding rules (ADR 0009).
//
// Keys are spelled the way Bubble Tea names a key press: "a", "A", "ctrl+u",
// "pgdown", "space", "enter", "esc", "tab", "up", "home", "<".
package keymap

import (
	"fmt"
	"slices"
	"strings"
)

const (
	Board     = "board"
	GroupMenu = "group_menu"
)

const (
	Up           = "up"
	Down         = "down"
	PageUp       = "page_up"
	PageDown     = "page_down"
	HalfPageUp   = "half_page_up"
	HalfPageDown = "half_page_down"
	Top          = "top"
	Bottom       = "bottom"
	Details      = "details"
	Close        = "close"
	Pane         = "pane"
	Zoom         = "zoom"
	Unzoom       = "unzoom"
	Next         = "next"
	Prev         = "prev"
	ScrollDown   = "scroll_down"
	ScrollUp     = "scroll_up"
	Browser      = "browser"
	Edit         = "edit"
	Copy         = "copy"
	Fold         = "fold"
	FoldAll      = "fold_all"
	UnfoldAll    = "unfold_all"
	Group        = "group_menu"
	View         = "view"
	NeedsMe      = "needs_me"
	Handled      = "handled"
	Filter       = "filter"
	ClearFilter  = "clear_filter"
	Refresh      = "refresh"
	Read         = "read"
	ReadAll      = "read_all"
	Boards       = "boards"
	Keys         = "keys"
	Quit         = "quit"
)

const (
	ByColumn   = "column"
	ByParent   = "parent"
	ByEpic     = "epic"
	ByAssignee = "assignee"
)

type binding struct {
	action string
	keys   []string
}

// In display order.
var defaults = []struct {
	context  string
	bindings []binding
}{
	{Board, []binding{
		{Up, []string{"up", "k"}},
		{Down, []string{"down", "j"}},
		{PageUp, []string{",", "pgup"}},
		{PageDown, []string{".", "pgdown"}},
		{HalfPageUp, []string{"u", "ctrl+u"}},
		{HalfPageDown, []string{"d", "ctrl+d"}},
		{Top, []string{"<", "home"}},
		{Bottom, []string{">", "end"}},
		{Details, []string{"enter"}},
		{Close, []string{"esc"}},
		{Pane, []string{"tab"}},
		{Zoom, []string{"+"}},
		{Unzoom, []string{"_"}},
		{Next, []string{"]"}},
		{Prev, []string{"["}},
		{ScrollDown, []string{"J"}},
		{ScrollUp, []string{"K"}},
		{Browser, []string{"o"}},
		{Edit, []string{"e"}},
		{Copy, []string{"y"}},
		{Fold, []string{"space"}},
		{FoldAll, []string{"-"}},
		{UnfoldAll, []string{"="}},
		{Group, []string{"g"}},
		{View, []string{"v"}},
		{NeedsMe, []string{"n"}},
		{Handled, []string{"!"}},
		{Filter, []string{"/"}},
		{ClearFilter, []string{"esc"}},
		{Refresh, []string{"R"}},
		{Read, []string{"r"}},
		{ReadAll, []string{"A"}},
		{Boards, []string{"b"}},
		{Keys, []string{"?"}},
		{Quit, []string{"q"}},
	}},
	{GroupMenu, []binding{
		{ByColumn, []string{"c"}},
		{ByParent, []string{"p"}},
		{ByEpic, []string{"e"}},
		{ByAssignee, []string{"a"}},
	}},
}

// Fixed are keys no action may take: ctrl+c always quits, and 1-9 open
// attachments. The confirmations' keys and the edit menu's keys are not
// rebindable either; they live in their own popups.
var Fixed = []string{"ctrl+c", "1", "2", "3", "4", "5", "6", "7", "8", "9"}

// Fixed keys of the popups (confirmations, edit and copy menu, status picker). quit
// works in every popup, so it may not take one.
var popupKeys = []string{"y", "n", "esc", "a", "s", "u", "b", "B", "j", "k", "up", "down", "enter",
	"space", "tab", "shift+tab", "left", "right", "h", "l"}

// Board actions that may share a key because they never apply at the same
// moment: esc closes the details, or else clears the filter.
var mayShare = [][2]string{{Close, ClearFilter}}

type Map map[string]map[string][]string

// Returns a fresh copy.
func Defaults() Map {
	m := Map{}
	for _, c := range defaults {
		m[c.context] = map[string][]string{}
		for _, b := range c.bindings {
			m[c.context][b.action] = slices.Clone(b.keys)
		}
	}
	return m
}

func Contexts() []string {
	var out []string
	for _, c := range defaults {
		out = append(out, c.context)
	}
	return out
}

// In display order.
func Actions(context string) []string {
	for _, c := range defaults {
		if c.context != context {
			continue
		}
		var out []string
		for _, b := range c.bindings {
			out = append(out, b.action)
		}
		return out
	}
	return nil
}

// Falls back to the default when m is nil or lacks the action.
func (m Map) Keys(context, action string) []string {
	if ks := m[context][action]; len(ks) > 0 {
		return ks
	}
	return defaultKeys(context, action)
}

// Returns a copy; nil when the context or action does not exist.
func defaultKeys(context, action string) []string {
	for _, c := range defaults {
		if c.context != context {
			continue
		}
		for _, b := range c.bindings {
			if b.action == action {
				return slices.Clone(b.keys)
			}
		}
	}
	return nil
}

// Rules: every context and action must exist, every action needs a key, no
// key may be fixed, and no key may serve two actions in one context (except
// the pairs in mayShare).
func Resolve(overrides Map) (Map, error) {
	m := Defaults()
	for ctx, actions := range overrides {
		if _, ok := m[ctx]; !ok {
			return nil, fmt.Errorf("unknown keybinding context %q, want one of: %s", ctx, strings.Join(Contexts(), ", "))
		}
		for action, keys := range actions {
			if _, ok := m[ctx][action]; !ok {
				return nil, fmt.Errorf("unknown action %q in keybinding.%s, want one of: %s", action, ctx, strings.Join(Actions(ctx), ", "))
			}
			if len(keys) == 0 {
				return nil, fmt.Errorf("keybinding.%s.%s: needs at least one key", ctx, action)
			}
			for _, k := range keys {
				if k == "" || strings.ContainsAny(k, " \t\n") {
					return nil, fmt.Errorf("keybinding.%s.%s: invalid key %q (write space as \"space\")", ctx, action, k)
				}
				if slices.Contains(Fixed, k) {
					return nil, fmt.Errorf("keybinding.%s.%s: %q is reserved (ctrl+c quits, 1-9 open attachments)", ctx, action, k)
				}
			}
			m[ctx][action] = slices.Clone(keys)
		}
	}
	for _, ctx := range Contexts() {
		if err := checkConflicts(ctx, m[ctx]); err != nil {
			return nil, err
		}
	}
	return m, checkQuit(m)
}

// quit wins over every popup, so a popup key bound to quit could never answer or pick.
func checkQuit(m Map) error {
	for _, k := range m[Board][Quit] {
		if slices.Contains(popupKeys, k) {
			return fmt.Errorf("keybinding.board.quit: %q is used inside popups (confirmations, esc, edit and copy menu, status picker); pick another key", k)
		}
		for _, action := range Actions(GroupMenu) {
			if slices.Contains(m[GroupMenu][action], k) {
				return fmt.Errorf("keybinding.board.quit: %q is bound to group_menu.%s too, and quit works inside the menu", k, action)
			}
		}
	}
	return nil
}

// Walks actions in display order so the message is stable.
func checkConflicts(ctx string, actions map[string][]string) error {
	owner := map[string]string{}
	for _, action := range Actions(ctx) {
		for _, k := range actions[action] {
			prev, taken := owner[k]
			if taken && prev != action && !shared(prev, action) {
				return fmt.Errorf("keybinding.%s: %q is bound to both %s and %s", ctx, k, prev, action)
			}
			if !taken {
				owner[k] = action
			}
		}
	}
	return nil
}

func shared(a, b string) bool {
	for _, p := range mayShare {
		if (p[0] == a && p[1] == b) || (p[0] == b && p[1] == a) {
			return true
		}
	}
	return false
}
