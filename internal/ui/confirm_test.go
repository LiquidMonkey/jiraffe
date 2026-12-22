package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestConfirmKeys(t *testing.T) {
	shiftTab := tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift}
	left, right := tea.KeyPressMsg{Code: tea.KeyLeft}, tea.KeyPressMsg{Code: tea.KeyRight}
	tests := []struct {
		name string
		keys []tea.KeyPressMsg
		want bool
	}{
		{"space", []tea.KeyPressMsg{press("space")}, true},
		{"enter", []tea.KeyPressMsg{press("enter")}, true},
		{"y", []tea.KeyPressMsg{press("y")}, true},
		{"n", []tea.KeyPressMsg{press("n")}, false},
		{"esc", []tea.KeyPressMsg{press("esc")}, false},
		{"tab space", []tea.KeyPressMsg{press("tab"), press("space")}, false},
		{"tab enter", []tea.KeyPressMsg{press("tab"), press("enter")}, false},
		{"tab y", []tea.KeyPressMsg{press("tab"), press("y")}, true},
		{"tab tab space", []tea.KeyPressMsg{press("tab"), press("tab"), press("space")}, true},
		{"shift+tab space", []tea.KeyPressMsg{shiftTab, press("space")}, false},
		{"l enter", []tea.KeyPressMsg{press("l"), press("enter")}, false},
		{"l h enter", []tea.KeyPressMsg{press("l"), press("h"), press("enter")}, true},
		{"right enter", []tea.KeyPressMsg{right, press("enter")}, false},
		{"right left enter", []tea.KeyPressMsg{right, left, press("enter")}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, calls := assignModel(t, nil)
			m = send(t, m, press("e"), press("a"))
			var cmd tea.Cmd
			for _, k := range tt.keys {
				if cmd != nil || m.dialog.kind != dialogAssign {
					t.Fatal("decided before the last key")
				}
				m, cmd = update(m, k)
			}
			if m.dialog.kind != dialogNone || (cmd != nil) != tt.want {
				t.Fatalf("dialog=%v sends=%v, want closed and sends=%v", m.dialog.kind, cmd != nil, tt.want)
			}
			if tt.want {
				run(t, m, cmd)
			}
			if (len(*calls) == 1) != tt.want {
				t.Errorf("calls = %v, want sent=%v", *calls, tt.want)
			}
		})
	}
}

func TestConfirmShowsFocus(t *testing.T) {
	m, _ := assignModel(t, nil)
	m = send(t, m, press("e"), press("a"))
	if s := ansi.Strip(m.content()); !strings.Contains(s, "[ Assign ]  [ Cancel ]") {
		t.Errorf("screen:\n%s\nwant both buttons", s)
	}
	for _, onCancel := range []bool{false, true} {
		row := confirmButtons("Assign", m.dialog.confirm)[0]
		if yes, no := row[0].style.GetReverse(), row[2].style.GetReverse(); yes == onCancel || no != onCancel {
			t.Errorf("reversed: accept=%v cancel=%v, want only the focused button (cancel=%v)", yes, no, onCancel)
		}
		m = send(t, m, press("tab"))
	}
}

func TestAcceptWithoutAChoiceDoesNothing(t *testing.T) {
	m, calls := transitionModel(t, nil, nil)
	m = openPicker(t, m)
	if s := ansi.Strip(m.content()); !strings.Contains(s, "new: choose a status") || strings.Contains(s, "> 1") {
		t.Errorf("screen:\n%s\nwant nothing selected", s)
	}
	for _, k := range []string{"space", "enter", "y"} {
		var cmd tea.Cmd
		if m, cmd = update(m, press(k)); cmd != nil || m.dialog.kind != dialogStatus {
			t.Errorf("%s: sends=%v dialog=%v, want the picker still open", k, cmd != nil, m.dialog.kind)
		}
		if s := ansi.Strip(m.content()); !strings.Contains(s, "! choose a status first") {
			t.Errorf("%s: screen:\n%s\nwant to be told to choose", k, s)
		}
	}
	if got := strings.Join(*calls, ","); got != "list D-3" {
		t.Errorf("calls = %v, want no run", got)
	}
	m = send(t, m, press("j"))
	if s := ansi.Strip(m.content()); strings.Contains(s, "choose a status first") || !strings.Contains(s, "new: Nog doen") {
		t.Errorf("screen:\n%s\nwant the warning gone after choosing", s)
	}
}

func TestChooseThenAcceptMovesTheIssue(t *testing.T) {
	for _, choose := range []string{"j", "1"} {
		for _, accept := range []string{"space", "enter", "y"} {
			m, calls := transitionModel(t, nil, nil)
			m = send(t, openPicker(t, m), press(choose))
			m, cmd := update(m, press(accept))
			run(t, m, cmd)
			if got := strings.Join(*calls, ","); got != "list D-3,run D-3=21" {
				t.Errorf("%s %s: calls = %v", choose, accept, got)
			}
		}
	}
}

func TestPickerCancelButton(t *testing.T) {
	m, _ := transitionModel(t, nil, nil)
	m, cmd := update(send(t, openPicker(t, m), press("1"), press("tab")), press("space"))
	if cmd != nil || m.dialog.kind != dialogNone || m.status != "status not changed" {
		t.Errorf("sends=%v dialog=%v status=%q, want cancelled", cmd != nil, m.dialog.kind, m.status)
	}
}

func TestForgetBoardButtons(t *testing.T) {
	f := &fakeLauncher{recent: []BoardRef{{ID: 112, Name: "Website"}, {ID: 128, Name: "Modules"}}}
	r := drive(t, startScreen(t, f), press("d"), press("tab"), press("space"))
	if len(f.forgot) != 0 {
		t.Fatalf("forgot = %v, want kept", f.forgot)
	}
	// Focus starts on Forget again, not where the last popup left it.
	drive(t, r, press("d"), press("space"))
	if len(f.forgot) != 1 {
		t.Errorf("forgot = %v, want one board", f.forgot)
	}
}
