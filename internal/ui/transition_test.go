package ui

import (
	"errors"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/LiquidMonkey/jiraffe/internal/domain"
)

// D-3 is in status "2"; the first transition leads there and must be hidden.
var testTransitions = []domain.Transition{
	{ID: "11", Name: "Actief", ToID: "2", To: "Actief", ToCategory: domain.CategoryInProgress},
	{ID: "21", Name: "Nog doen", ToID: "1", To: "Nog doen", ToCategory: domain.CategoryToDo},
	{ID: "31", Name: "Afronden", ToID: "3", To: "Gereed", ToCategory: domain.CategoryDone},
}

// transitionModel is loadedAttention with status changes enabled, recording
// calls, and the cursor on D-3.
func transitionModel(t *testing.T, listErr, runErr error) (Model, *[]string) {
	t.Helper()
	var calls []string
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	m := New(1, fakeSource{board: attentionBoard(now)}, Options{
		Transitions: func(issueKey string) ([]domain.Transition, error) {
			calls = append(calls, "list "+issueKey)
			return testTransitions, listErr
		},
		Transition: func(issueKey, id string) error {
			calls = append(calls, "run "+issueKey+"="+id)
			return runErr
		},
	})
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

// update sends one key and returns the model and command.
func update(m Model, msg tea.Msg) (Model, tea.Cmd) {
	next, cmd := m.Update(msg)
	return next.(Model), cmd
}

// openPicker presses e s and delivers the fetched transitions.
func openPicker(t *testing.T, m Model) Model {
	t.Helper()
	m = send(t, m, press("e"))
	m, cmd := update(m, press("s"))
	return run(t, m, cmd)
}

func TestEditMenuListsOnlyEnabledActions(t *testing.T) {
	m, _ := transitionModel(t, nil, nil)
	m = send(t, m, press("e"))
	screen := ansi.Strip(m.content())
	if !strings.Contains(screen, " Edit ") || !strings.Contains(screen, "change status") || strings.Contains(screen, "assign to me") {
		t.Errorf("screen:\n%s\nwant the edit menu with change status only", screen)
	}
	m = send(t, m, press("a")) // assigning is off: does nothing
	if m.dialog.kind != dialogEdit {
		t.Errorf("dialog = %v after a with assigning off, want the menu still open", m.dialog.kind)
	}
}

func TestEditMenuIgnoresOtherKeysAndCancels(t *testing.T) {
	m, calls := transitionModel(t, nil, nil)
	m = send(t, m, press("e"), press("v"))
	if m.dialog.kind != dialogEdit || m.view != viewOpen || len(*calls) != 0 {
		t.Errorf("dialog=%v view=%v calls=%v: v must do nothing", m.dialog.kind, m.view, *calls)
	}
	if m := send(t, m, press("esc")); m.dialog.kind != dialogNone || len(*calls) != 0 {
		t.Errorf("esc: dialog=%v calls=%v, want the menu closed", m.dialog.kind, *calls)
	}
}

func TestChangeStatusPickConfirmRun(t *testing.T) {
	m, calls := transitionModel(t, nil, nil)
	m = openPicker(t, m)
	if m.dialog.kind != dialogStatus || len(m.dialog.transitions) != 2 {
		t.Fatalf("dialog=%v transitions=%v, want the picker without the current status", m.dialog.kind, m.dialog.transitions)
	}
	screen := ansi.Strip(m.content())
	if !strings.Contains(screen, " Change status ") || !strings.Contains(screen, "Afronden to Gereed") || strings.Contains(screen, "1 Actief") {
		t.Errorf("screen:\n%s", screen)
	}
	m = send(t, m, press("j"), press("enter"))
	if m.dialog.kind != dialogTransition || m.dialog.picked.ID != "31" {
		t.Fatalf("dialog=%v picked=%+v, want the y/n for 31", m.dialog.kind, m.dialog.picked)
	}
	if !strings.Contains(ansi.Strip(m.content()), "new: Gereed") || strings.Join(*calls, ",") != "list D-3" {
		t.Errorf("calls=%v, want only the list call before y", *calls)
	}
	m, cmd := update(m, press("y"))
	m = run(t, m, cmd)
	if strings.Join(*calls, ",") != "list D-3,run D-3=31" {
		t.Errorf("calls = %v", *calls)
	}
	if m.state != stateLoading || m.status != "moved D-3 to Gereed" {
		t.Errorf("state=%v status=%q, want a reload with a confirmation", m.state, m.status)
	}
}

func TestChangeStatusNumberPicks(t *testing.T) {
	m, _ := transitionModel(t, nil, nil)
	m = send(t, openPicker(t, m), press("1"))
	if m.dialog.kind != dialogTransition || m.dialog.picked.ID != "21" {
		t.Errorf("dialog=%v picked=%+v, want 1 to pick the first listed", m.dialog.kind, m.dialog.picked)
	}
	m = send(t, m, press("9"))
	if m.dialog.kind != dialogTransition {
		t.Errorf("a key other than y, n, esc or q must leave the y/n open: dialog=%v", m.dialog.kind)
	}
	for _, k := range []string{"n", "esc"} {
		if m := send(t, m, press(k)); m.dialog.kind != dialogNone || m.status != "status not changed" {
			t.Errorf("%s: dialog=%v status=%q, want cancelled", k, m.dialog.kind, m.status)
		}
	}
}

func TestQuitFromConfirmationSendsNothing(t *testing.T) {
	m, calls := transitionModel(t, nil, nil)
	m = send(t, openPicker(t, m), press("1"))
	_, cmd := m.Update(press("q"))
	if cmd == nil {
		t.Fatal("q in the y/n: no command, want quit")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok || strings.Join(*calls, ",") != "list D-3" {
		t.Errorf("quit=%v calls=%v, want quit and no transition run", ok, *calls)
	}
}

func TestChangeStatusCancelled(t *testing.T) {
	m, calls := transitionModel(t, nil, nil)
	m = send(t, openPicker(t, m), press("esc"))
	if m.dialog.kind != dialogNone || m.detailOpen || len(*calls) != 1 {
		t.Errorf("dialog=%v calls=%v, want the picker closed and no run", m.dialog.kind, *calls)
	}
	m = send(t, openPicker(t, m), press("enter"), press("n"))
	if m.dialog.kind != dialogNone || m.neededOnly || strings.Contains(strings.Join(*calls, ","), "run") {
		t.Errorf("dialog=%v neededOnly=%v calls=%v, want n to cancel only", m.dialog.kind, m.neededOnly, *calls)
	}
}

func TestChangeStatusErrors(t *testing.T) {
	m, _ := transitionModel(t, errors.New("HTTP 404"), nil)
	m = openPicker(t, m)
	if m.dialog.kind != dialogNone || !strings.Contains(m.status, "could not load statuses for D-3: HTTP 404") {
		t.Errorf("dialog=%v status=%q", m.dialog.kind, m.status)
	}

	m, _ = transitionModel(t, nil, errors.New("HTTP 400: Field Resolution is required."))
	m, cmd := update(send(t, openPicker(t, m), press("enter")), press("y"))
	m = run(t, m, cmd)
	if m.state != stateReady || !strings.Contains(m.status, "could not change the status of D-3: HTTP 400") {
		t.Errorf("state=%v status=%q", m.state, m.status)
	}
}

func TestChangeStatusNothingToPick(t *testing.T) {
	m, _ := transitionModel(t, nil, nil)
	m.opts.Transitions = func(string) ([]domain.Transition, error) { return testTransitions[:1], nil }
	m = openPicker(t, m)
	if m.dialog.kind != dialogNone || !strings.Contains(m.status, "no other status") {
		t.Errorf("dialog=%v status=%q", m.dialog.kind, m.status)
	}
}

func TestTransitionsArrivingAfterReloadAreDropped(t *testing.T) {
	m, _ := transitionModel(t, nil, nil)
	m = send(t, m, press("e"))
	m, cmd := update(m, press("s"))
	m = send(t, m, press("r")) // reload before the list arrives
	m = run(t, m, cmd)
	if m.dialog.kind != dialogNone {
		t.Errorf("dialog = %v, want no picker over a loading board", m.dialog.kind)
	}
}
