package keymap

import (
	"reflect"
	"strings"
	"testing"
)

func TestDefaultsResolveCleanly(t *testing.T) {
	m, err := Resolve(nil)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(m, Defaults()) {
		t.Error("Resolve(nil) differs from Defaults()")
	}
}

func TestResolveOverrides(t *testing.T) {
	m, err := Resolve(Map{
		Board:     {PageDown: {"f", "pgdown"}, Bottom: {"G"}},
		GroupMenu: {ByAssignee: {"u"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := m[Board][PageDown]; !reflect.DeepEqual(got, []string{"f", "pgdown"}) {
		t.Errorf("page_down = %v", got)
	}
	if got := m[Board][Top]; !reflect.DeepEqual(got, []string{"<", "home"}) {
		t.Errorf("top kept its default? got %v", got)
	}
	// group_menu keys live in their own context: u does not clash with
	// the board's half_page_up.
	if got := m[GroupMenu][ByAssignee]; !reflect.DeepEqual(got, []string{"u"}) {
		t.Errorf("assignee = %v", got)
	}
}

func TestResolveErrors(t *testing.T) {
	tests := []struct {
		name string
		in   Map
		want string
	}{
		{"unknown context", Map{"list": {Up: {"k"}}}, `unknown keybinding context "list"`},
		{"unknown action", Map{Board: {"jump": {"x"}}}, `unknown action "jump" in keybinding.board`},
		{"empty list", Map{Board: {Up: {}}}, "needs at least one key"},
		{"blank key", Map{Board: {Up: {" "}}}, `write space as "space"`},
		{"ctrl+c", Map{Board: {Refresh: {"ctrl+c"}}}, `"ctrl+c" is reserved`},
		{"digit", Map{Board: {Refresh: {"1"}}}, `"1" is reserved`},
		{"clash with a default", Map{Board: {FoldAll: {"g"}}}, `"g" is bound to both fold_all and group_menu`},
		{"clash in the menu", Map{GroupMenu: {ByColumn: {"p"}}}, `keybinding.group_menu: "p" is bound to both column and parent`},
		{"esc on a third action", Map{Board: {Refresh: {"esc"}}}, `"esc" is bound to both close and refresh`},
		{"quit on y", Map{Board: {Quit: {"y"}, Copy: {"Y"}}}, `keybinding.board.quit: "y" is used inside popups`},
		{"quit on space", Map{Board: {Quit: {"space"}, Fold: {"z"}}}, `keybinding.board.quit: "space" is used inside popups`},
		{"quit on a menu key", Map{Board: {Quit: {"Q"}}, GroupMenu: {ByColumn: {"Q"}}}, `"Q" is bound to group_menu.column too`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Resolve(tt.in)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("err = %v, want %q", err, tt.want)
			}
		})
	}
}

func TestSwapKeysBetweenActions(t *testing.T) {
	// Moving a key means freeing it too: swapping two keys works.
	if _, err := Resolve(Map{Board: {Group: {"G"}, Bottom: {"g", "end"}}}); err != nil {
		t.Error(err)
	}
}

func TestKeysFallsBackToDefault(t *testing.T) {
	var m Map
	if got := m.Keys(Board, Quit); !reflect.DeepEqual(got, []string{"q"}) {
		t.Errorf("nil map quit = %v", got)
	}
}
