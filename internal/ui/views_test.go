package ui

import (
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/LiquidMonkey/jiraffe/internal/domain"
)

// D-1 and D-2 wait on me (attentionBoard); D-3 changed, D-4 was reopened.
func digestModel(t *testing.T) (Model, *fakeHistory) {
	t.Helper()
	h := &fakeHistory{tracking: true, changed: []string{"D-3"}, reopened: []string{"D-4"}, view: &[2]string{"column", "digest"}}
	return historyModel(t, h), h
}

func TestDigestShowsWhatNeedsMeOrChanged(t *testing.T) {
	m, _ := digestModel(t)
	if m.view != viewDigest {
		t.Fatalf("view = %v, want the remembered digest", m.view)
	}
	// Reopened first, then waiting on me, then the content change.
	want := []string{"# Actief (4)", "D-4", "D-1", "D-2", "D-3"}
	if got := rowsText(m); !reflect.DeepEqual(got, want) {
		t.Errorf("digest rows = %q, want %q", got, want)
	}
	if !strings.Contains(ansi.Strip(m.title()), "· digest ·") {
		t.Errorf("title = %q", ansi.Strip(m.title()))
	}
}

func TestDigestKeepsReadIssuesUntilReload(t *testing.T) {
	m, h := digestModel(t)
	m = send(t, m, press("j"), press("enter")) // open D-4: marks it read
	if !slices.Contains(h.seen, "D-4") {
		t.Fatalf("seen = %v, want D-4 marked read", h.seen)
	}
	m = send(t, m, press("esc"), press("/"), press("D"), tea.KeyPressMsg{Code: tea.KeyEnter})
	if got := rowsText(m); !slices.Contains(got, "D-4") {
		t.Errorf("rows after a rebuild = %q, want read D-4 still listed", got)
	}
}

func TestStatusMoveShowsInList(t *testing.T) {
	m, _ := digestModel(t)
	line := rowLine(m, "D-4")
	if !strings.Contains(line, "⇄ Done→") {
		t.Errorf("D-4 row = %q, want the old status before the new one", line)
	}
	if strings.Contains(rowLine(m, "D-1"), "→") {
		t.Errorf("D-1 row = %q, its status did not move", rowLine(m, "D-1"))
	}
}

func TestRefreshChangesRanked(t *testing.T) {
	t0 := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	issue := func(k string, cat domain.StatusCategory) domain.Issue {
		return domain.Issue{Key: k, StatusID: string(cat), Status: string(cat), StatusCategory: cat, Updated: t0}
	}
	before := []domain.Issue{
		issue("D-1", domain.CategoryInProgress), issue("D-2", domain.CategoryInProgress),
		issue("D-3", domain.CategoryToDo), issue("D-4", domain.CategoryToDo),
		issue("D-6", domain.CategoryDone), issue("D-7", domain.CategoryToDo),
	}
	after := []domain.Issue{
		issue("D-1", domain.CategoryToDo),       // back: in progress → to do
		issue("D-2", domain.CategoryDone),       // forward
		issue("D-3", domain.CategoryToDo),       // new comment, below
		issue("D-5", domain.CategoryToDo),       // new on the board
		issue("D-6", domain.CategoryInProgress), // reopened
		issue("D-7", domain.CategoryToDo),       // unchanged
	}
	after[2].Comments = []domain.Comment{{AuthorID: "po", Created: t0.Add(time.Minute)}, {AuthorID: "me", Created: t0.Add(time.Minute)}}
	items := refreshChanges(before, after, "me")
	var got []string
	for _, it := range items {
		got = append(got, it.issue.Key)
	}
	if want := []string{"D-6", "D-3", "D-1", "D-2", "D-5", "D-4"}; !reflect.DeepEqual(got, want) {
		t.Errorf("order = %v, want %v", got, want)
	}
	if items[1].change.NewComments != 1 {
		t.Errorf("D-3 new comments = %d, want 1 (mine do not count)", items[1].change.NewComments)
	}
	if !items[4].added || !items[5].removed {
		t.Errorf("want D-5 added and D-4 removed: %+v %+v", items[4], items[5])
	}
}

func refreshModel(t *testing.T, summary bool) Model {
	t.Helper()
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	m := New(1, nil, Options{RefreshSummary: summary})
	m.now = func() time.Time { return now }
	return send(t, m, tea.WindowSizeMsg{Width: 120, Height: 30}, loadedMsg{board: attentionBoard(now)})
}

func TestRefreshSummaryPopup(t *testing.T) {
	m := refreshModel(t, true)
	next := attentionBoard(m.now())
	next.Issues[2].StatusID, next.Issues[2].Status, next.Issues[2].StatusCategory = "1", "Nog doen", domain.CategoryToDo
	tm, _ := m.Update(press("R"))
	m = send(t, tm.(Model), loadedMsg{board: next})
	if m.dialog.kind != dialogRefresh || len(m.dialog.refresh) != 1 {
		t.Fatalf("dialog=%v items=%d, want the summary with D-3", m.dialog.kind, len(m.dialog.refresh))
	}
	screen := ansi.Strip(m.View().Content)
	for _, want := range []string{"Since the last refresh: 1", "D-3", "→ Nog doen"} {
		if !strings.Contains(screen, want) {
			t.Errorf("summary missing %q:\n%s", want, screen)
		}
	}
	m = send(t, m, press("enter"))
	if is, _ := m.selected(); m.dialog.kind != dialogNone || is.Key != "D-3" {
		t.Errorf("enter: dialog=%v selected=%q, want closed on D-3", m.dialog.kind, is.Key)
	}
}

func TestRefreshSummaryQuietCases(t *testing.T) {
	m := refreshModel(t, true)
	tm, _ := m.Update(press("R"))
	m = send(t, tm.(Model), loadedMsg{board: attentionBoard(m.now())})
	if m.dialog.kind != dialogNone || !strings.Contains(m.status, "nothing changed") {
		t.Errorf("unchanged refresh: dialog=%v status=%q", m.dialog.kind, m.status)
	}

	off := refreshModel(t, false)
	next := attentionBoard(off.now())
	next.Issues = next.Issues[1:]
	tm, _ = off.Update(press("R"))
	if off = send(t, tm.(Model), loadedMsg{board: next}); off.dialog.kind != dialogNone {
		t.Error("refresh_summary off must not open the summary")
	}

	// A load that was not a refresh (first load, view switch) stays quiet.
	if m := refreshModel(t, true); m.dialog.kind != dialogNone {
		t.Error("first load must not open the summary")
	}
}

func TestMarkSelectedRead(t *testing.T) {
	m, h := digestModel(t)
	m = send(t, m, press("j"), press("r")) // D-4, reopened
	if !slices.Contains(h.seen, "D-4") || m.status != "marked D-4 read" {
		t.Fatalf("seen=%v status=%q, want D-4 marked read", h.seen, m.status)
	}
	if strings.Contains(rowLine(m, "D-4"), "⇄") || m.detailOpen {
		t.Errorf("row %q, detail open %v: want the marker gone, details closed", rowLine(m, "D-4"), m.detailOpen)
	}
	if got := rowsText(m); !slices.Contains(got, "D-4") {
		t.Errorf("rows = %q, want D-4 kept in the digest", got)
	}
	if m = send(t, m, press("r")); m.status != "D-4 has nothing unread" {
		t.Errorf("second r: status %q", m.status)
	}
}
