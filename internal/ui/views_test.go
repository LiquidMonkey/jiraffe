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

// D-1 waits on me, D-2 is only stale (attentionBoard); D-3 changed, D-4 was reopened.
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
	want := []string{"# Actief (3)", "D-4", "D-1", "D-3"}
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
	m = send(t, m, press("r"))
	if m.status != "marked D-4 unread" || slices.Contains(h.seen, "D-4") || !strings.Contains(rowLine(m, "D-4"), "⇄") {
		t.Errorf("second r: status %q seen %v row %q", m.status, h.seen, rowLine(m, "D-4"))
	}
	if m = send(t, m, press("j"), press("r")); m.status != "D-1 has nothing unread" {
		t.Errorf("r on an unchanged issue: status %q", m.status)
	}
}

// refreshedModel is refreshModel on a w × h screen after an R that moved D-3.
func refreshedModel(t *testing.T, w, h int) Model {
	t.Helper()
	m := send(t, refreshModel(t, true), tea.WindowSizeMsg{Width: w, Height: h})
	next := attentionBoard(m.now())
	next.Issues[2].StatusID, next.Issues[2].Status, next.Issues[2].StatusCategory = "1", "Nog doen", domain.CategoryToDo
	tm, _ := m.Update(press("R"))
	return send(t, tm.(Model), loadedMsg{board: next})
}

func TestWideRefreshSummaryPreviews(t *testing.T) {
	m := refreshedModel(t, 140, 40)
	screen := ansi.Strip(m.View().Content)
	for _, want := range []string{"Since the last refresh: 1", "Since the last refresh\n", "Description", "Comments (1)"} {
		if !strings.Contains(screen, strings.TrimSuffix(want, "\n")) {
			t.Errorf("wide summary missing %q:\n%s", want, screen)
		}
	}
	for i, line := range strings.Split(m.View().Content, "\n") {
		if w := ansi.StringWidth(line); w > 140 {
			t.Errorf("line %d is %d wide, screen is 140", i, w)
		}
	}

	// Below 110 × 24 the summary keeps the one-column popup.
	for _, size := range [][2]int{{109, 40}, {140, 23}} {
		small := ansi.Strip(refreshedModel(t, size[0], size[1]).View().Content)
		if strings.Contains(small, "Description") || !strings.Contains(small, "Since the last refresh: 1") {
			t.Errorf("%dx%d: want the plain summary:\n%s", size[0], size[1], small)
		}
	}
}

func TestWideReadMenuPreviewsAndPicks(t *testing.T) {
	h := &fakeHistory{tracking: true, changed: []string{"D-1"}, moved: []string{"D-3"}}
	m := send(t, historyModel(t, h), tea.WindowSizeMsg{Width: 140, Height: 40}, press("A"))
	screen := ansi.Strip(m.View().Content)
	if !strings.Contains(screen, "Status changes to mark read") || !strings.Contains(screen, "D-3") {
		t.Fatalf("status-only preview missing D-3:\n%s", screen)
	}
	m = send(t, m, press("j"))
	screen = ansi.Strip(m.View().Content)
	for _, want := range []string{"Changes to mark read", "Changed (1)", "D-1", "Status moved (1)"} {
		if !strings.Contains(screen, want) {
			t.Fatalf("everything preview missing %q:\n%s", want, screen)
		}
	}
	if strings.Index(screen, "Changed (1)") > strings.Index(screen, "Status moved (1)") {
		t.Error("sections must follow the digest order: changes before status moves")
	}
	m = send(t, m, press("enter"))
	if m.dialog.kind != dialogNone || len(h.seen) != 2 {
		t.Errorf("enter on everything: dialog=%v seen=%v", m.dialog.kind, h.seen)
	}
}

// Tiers that show the status as a glyph show a move as old glyph → new.
func TestStatusMoveShowsInGlyphTiers(t *testing.T) {
	h := &fakeHistory{tracking: true, changed: []string{"D-3"}, reopened: []string{"D-4"}}
	m := send(t, historyModel(t, h), tea.WindowSizeMsg{Width: 60, Height: 30})
	if m.list.tier() != tierCompact {
		t.Fatalf("tier = %v, want compact", m.list.tier())
	}
	done := StatusDoneGlyph.For(false)
	if line := rowLine(m, "D-4"); !strings.Contains(line, done+"→") {
		t.Errorf("D-4 row = %q, want the old glyph %q then →", line, done)
	}
	if line := rowLine(m, "D-3"); strings.Contains(line, "→") || !strings.Contains(line, "●") {
		t.Errorf("D-3 row = %q, want only the changed dot", line)
	}
}

// J/K scroll a wide popup's preview, even with the details closed; moving
// the cursor scrolls back to the top.
func TestWidePopupPreviewScrolls(t *testing.T) {
	m := refreshModel(t, true)
	next := attentionBoard(m.now())
	next.Issues[2].StatusID, next.Issues[2].Status, next.Issues[2].StatusCategory = "1", "Nog doen", domain.CategoryToDo
	next.Issues[2].Description = strings.Repeat("line\n\n", 40)
	m = send(t, m, tea.WindowSizeMsg{Width: 140, Height: 30})
	tm, _ := m.Update(press("R"))
	m = send(t, tm.(Model), loadedMsg{board: next})
	if !strings.Contains(ansi.Strip(m.View().Content), "J/K scroll") {
		t.Fatalf("key line must name J/K:\n%s", ansi.Strip(m.View().Content))
	}
	m = send(t, m, press("J"), press("J"), press("J"))
	if m.dialog.scroll != 3 || !strings.Contains(ansi.Strip(m.View().Content), "↑ 4 more line(s)") {
		t.Fatalf("scroll = %d, want 3 with the lines above counted:\n%s", m.dialog.scroll, ansi.Strip(m.View().Content))
	}
	m = send(t, m, press("K"))
	if m.dialog.scroll != 2 {
		t.Errorf("K: scroll = %d, want 2", m.dialog.scroll)
	}
	for range 200 {
		m = send(t, m, press("J"))
	}
	l, preview := m.widePreview()
	if m.dialog.scroll != maxScroll(preview, l.rows) || strings.Contains(ansi.Strip(m.View().Content), "↓") {
		t.Errorf("scroll = %d, want it to stop at the end (%d)", m.dialog.scroll, maxScroll(preview, l.rows))
	}
}
