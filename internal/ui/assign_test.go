package ui

import (
	"errors"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// assignModel is loadedAttention with assigning enabled, recording calls,
// and the cursor on D-3 (assigned to someone else).
func assignModel(t *testing.T, assignErr error) (Model, *[]string) {
	t.Helper()
	var calls []string
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	m := New(1, fakeSource{board: attentionBoard(now)}, Options{Assign: func(issueKey, accountID string) error {
		calls = append(calls, issueKey+"="+accountID)
		return assignErr
	}})
	m.now = func() time.Time { return now }
	m = send(t, m, tea.WindowSizeMsg{Width: 120, Height: 30}, loadedMsg{board: attentionBoard(now)})
	for range 5 {
		if is, ok := m.selected(); ok && is.Key == "D-3" {
			return m, &calls
		}
		m = send(t, m, press("down"))
	}
	t.Fatal("cursor never reached D-3")
	return m, nil
}

// run executes a command and feeds its message back, as Bubble Tea would.
func run(t *testing.T, m Model, cmd tea.Cmd) Model {
	t.Helper()
	if cmd == nil {
		t.Fatal("no command returned")
	}
	return send(t, m, cmd())
}

func TestAssignToMeAsksFirst(t *testing.T) {
	m, calls := assignModel(t, nil)
	m = send(t, m, press("e"), press("a"))
	screen := ansi.Strip(m.content())
	if !strings.Contains(screen, " Assign to you ") || !strings.Contains(screen, "now: Other") || len(*calls) != 0 {
		t.Fatalf("calls = %v, screen:\n%s\nwant the dialog and no call yet", *calls, screen)
	}
	if got := len(strings.Split(screen, "\n")); got != 30 {
		t.Errorf("screen has %d lines with the dialog, want the terminal height 30", got)
	}
	next, cmd := m.Update(press("y"))
	m = run(t, next.(Model), cmd)
	if strings.Join(*calls, ",") != "D-3=me" {
		t.Errorf("calls = %v, want D-3 assigned to me", *calls)
	}
	if m.state != stateLoading || !strings.Contains(m.status, "assigned D-3 to you") {
		t.Errorf("state=%v status=%q, want a reload with a confirmation", m.state, m.status)
	}
}

func TestAssignToMeCancelled(t *testing.T) {
	m, calls := assignModel(t, nil)
	next, cmd := send(t, m, press("e"), press("a")).Update(press("n"))
	m = next.(Model)
	if cmd != nil || len(*calls) != 0 || m.dialog.kind != dialogNone || m.status != "not assigned" {
		t.Errorf("calls=%v dialog=%v status=%q, want cancelled", *calls, m.dialog.kind, m.status)
	}
	if m.neededOnly {
		t.Error("the n that cancelled also toggled the needs-me filter")
	}
}

func TestAssignToMeFails(t *testing.T) {
	m, _ := assignModel(t, errors.New("HTTP 403: no permission"))
	next, cmd := send(t, m, press("e"), press("a")).Update(press("y"))
	m = run(t, next.(Model), cmd)
	if m.state != stateReady || !strings.Contains(m.status, "could not assign D-3: HTTP 403") {
		t.Errorf("state=%v status=%q", m.state, m.status)
	}
}

func TestAssignToMeSkipsMyOwnIssue(t *testing.T) {
	m, calls := assignModel(t, nil)
	m = send(t, m, press("up")) // D-2 is mine
	m = send(t, m, press("e"), press("a"))
	if m.dialog.kind != dialogNone || len(*calls) != 0 || !strings.Contains(m.status, "already yours") {
		t.Errorf("dialog=%v calls=%v status=%q", m.dialog.kind, *calls, m.status)
	}
}

func TestAssignDisabledWithoutOption(t *testing.T) {
	m := send(t, loadedAttention(t), press("e"), press("a"))
	if m.dialog.kind != dialogNone || strings.Contains(m.help.View(m.keys), "edit") {
		t.Error("e and a must do nothing, and e stay out of the help, when no write is on")
	}
}

func TestCtrlCQuitsFromAssignPopup(t *testing.T) {
	m, calls := assignModel(t, nil)
	_, cmd := send(t, m, press("e"), press("a")).Update(press("ctrl+c"))
	if cmd == nil || len(*calls) != 0 {
		t.Fatalf("cmd = %v, calls = %v: want quit and no assign", cmd, *calls)
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Error("ctrl+c in the popup did not quit")
	}
}
