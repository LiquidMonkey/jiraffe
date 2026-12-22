package ui

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/LiquidMonkey/jiraffe/internal/domain"
	"github.com/LiquidMonkey/jiraffe/internal/keymap"
)

func testBoard(n int) Board {
	issues := make([]domain.Issue, n)
	for i := range issues {
		issues[i] = domain.Issue{
			Key:         fmt.Sprintf("DEMO-%d", i+1),
			Summary:     fmt.Sprintf("Summary %d with a fairly long description text", i+1),
			Status:      "Nog doen",
			Assignee:    "Alex Backend",
			Description: fmt.Sprintf("h2. Goal\n* step one for issue %d\n* step two with a much longer line that has to wrap inside the detail pane", i+1),
		}
	}
	return Board{Issues: issues}
}

func send(t *testing.T, m tea.Model, msgs ...tea.Msg) Model {
	t.Helper()
	for _, msg := range msgs {
		m, _ = m.Update(msg)
	}
	return m.(Model)
}

func press(s string) tea.KeyPressMsg {
	switch s {
	case "down":
		return tea.KeyPressMsg{Code: tea.KeyDown}
	case "enter":
		return tea.KeyPressMsg{Code: tea.KeyEnter}
	case "esc":
		return tea.KeyPressMsg{Code: tea.KeyEscape}
	case "tab":
		return tea.KeyPressMsg{Code: tea.KeyTab}
	case "space":
		return tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
	case "ctrl+c":
		return tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}
	}
	r := []rune(s)[0]
	return tea.KeyPressMsg{Code: r, Text: s}
}

type fakeSource struct {
	board Board
	err   error
}

func (f fakeSource) Board(_ context.Context, includeDone bool) (Board, error) {
	if f.err != nil {
		return Board{}, f.err
	}
	if includeDone {
		return f.board, nil
	}
	b := f.board
	b.Issues = domain.Open(b.Issues)
	return b, nil
}

func (fakeSource) Refetch()     {}
func (fakeSource) Wrote(string) {}

func TestFetchBoardProducesMessages(t *testing.T) {
	ok := New(1, fakeSource{board: testBoard(2)}, Options{})
	if msg, isLoaded := ok.fetchBoard()().(loadedMsg); !isLoaded || len(msg.board.Issues) != 2 {
		t.Fatalf("fetchBoard() = %#v, want loadedMsg with 2 issues", msg)
	}

	failing := New(1, fakeSource{err: errors.New("boom")}, Options{})
	if _, isFailed := failing.fetchBoard()().(loadFailedMsg); !isFailed {
		t.Fatal("fetchBoard() on error did not return loadFailedMsg")
	}
}

func TestLoadingThenReady(t *testing.T) {
	m := send(t, New(128, nil, Options{}), tea.WindowSizeMsg{Width: 100, Height: 20})
	if !strings.Contains(m.content(), "loading issues") {
		t.Fatalf("loading view = %q", m.content())
	}

	m = send(t, m, loadedMsg{board: testBoard(3)})
	out := ansi.Strip(m.content())
	for _, want := range []string{"board 128 · open · by column · 3 issues", "DEMO-1", "DEMO-3", "Alex Backend", "quit"} {
		if !strings.Contains(out, want) {
			t.Errorf("ready view missing %q", want)
		}
	}
}

func TestPartialBoardSaysSo(t *testing.T) {
	b := testBoard(2)
	b.More = true
	m := send(t, New(1, nil, Options{}), tea.WindowSizeMsg{Width: 100, Height: 20}, loadedMsg{board: b})
	if !strings.Contains(m.content(), "2 of 2+ issues") {
		t.Errorf("view = %q", m.content())
	}
}

func TestLoadFailedShowsError(t *testing.T) {
	m := send(t, New(1, nil, Options{}), loadFailedMsg{err: errors.New("HTTP 401")})
	if !strings.Contains(m.content(), "HTTP 401") || !strings.Contains(m.content(), "Press R to try again") {
		t.Errorf("view = %q", m.content())
	}
}

// R after a failed load fetches again, e.g. once a password manager that
// was locked hands over the token.
func TestRetryAfterFailedLoad(t *testing.T) {
	b := testBoard(2)
	m := send(t, New(1, fakeSource{board: b}, Options{}), tea.WindowSizeMsg{Width: 100, Height: 20}, loadFailedMsg{err: errors.New("token_command failed")})
	tm, cmd := m.Update(press("R"))
	if m = tm.(Model); m.state != stateLoading || cmd == nil {
		t.Fatalf("R: state = %v, cmd = %v; want a new load", m.state, cmd)
	}
	if m = send(t, m, loadedMsg{board: b}); m.state != stateReady || m.dialog.kind != dialogNone {
		t.Errorf("after the retry: state = %v, dialog = %v", m.state, m.dialog.kind)
	}
}

func TestViewFitsTerminal(t *testing.T) {
	for _, size := range []tea.WindowSizeMsg{{Width: 80, Height: 24}, {Width: 140, Height: 10}, {Width: 60, Height: 40}, {Width: 200, Height: 50}, {Width: 44, Height: 16}, {Width: 64, Height: 34}, {Width: 120, Height: 16}, {Width: 30, Height: 6}} {
		for _, mode := range []string{"list", "fullhelp", "detail", "zoom"} {
			name := fmt.Sprintf("%dx%d/%s", size.Width, size.Height, mode)
			t.Run(name, func(t *testing.T) {
				msgs := []tea.Msg{size, loadedMsg{board: testBoard(50)}}
				switch mode {
				case "fullhelp":
					msgs = append(msgs, press("?"))
				case "detail":
					msgs = append(msgs, press("down"), press("enter"))
				case "zoom":
					msgs = append(msgs, press("down"), press("enter"), press("+"))
				}
				out := send(t, New(1, nil, Options{}), msgs...).content()
				if h := lipgloss.Height(out); h > size.Height {
					t.Errorf("view is %d lines, terminal is %d", h, size.Height)
				}
				if w := lipgloss.Width(out); w > size.Width {
					t.Errorf("view is %d wide, terminal is %d", w, size.Width)
				}
			})
		}
	}
}

func TestNavigationMovesCursor(t *testing.T) {
	m := send(t, New(1, nil, Options{}), tea.WindowSizeMsg{Width: 100, Height: 20}, loadedMsg{board: testBoard(5)}, press("down"), press("j"))
	if got := m.list.cursor; got != 2 {
		t.Errorf("cursor = %d, want 2", got)
	}
}

func TestQuitKeys(t *testing.T) {
	for _, k := range []string{"q", "ctrl+c"} {
		_, cmd := New(1, nil, Options{}).Update(press(k))
		if cmd == nil {
			t.Fatalf("%s: no command", k)
		}
		if _, ok := cmd().(tea.QuitMsg); !ok {
			t.Errorf("%s: command did not quit", k)
		}
	}
}

func TestDetailPaneOpenSwitchClose(t *testing.T) {
	src := fakeSource{board: testBoard(5)}
	m := send(t, New(1, src, Options{}), tea.WindowSizeMsg{Width: 160, Height: 30}, loadedMsg{board: src.board}, press("down"), press("down"), press("enter"))
	out := ansi.Strip(m.content())
	if !m.split() || m.focus != paneDetail {
		t.Fatalf("split=%v focus=%v, want split with detail focus", m.split(), m.focus)
	}
	for _, want := range []string{"DEMO-2  Summary 2", "Goal", "• step one for issue 2", "No comments."} {
		if !strings.Contains(out, want) {
			t.Errorf("detail missing %q", want)
		}
	}
	if strings.Contains(out, "h2.") {
		t.Error("wiki markup not converted")
	}

	// tab back to the list: moving the cursor updates the preview.
	m = send(t, m, press("tab"), press("down"))
	if m.focus != paneList || !strings.Contains(ansi.Strip(m.content()), "DEMO-3  Summary 3") {
		t.Errorf("preview did not follow cursor; focus=%v", m.focus)
	}

	m = send(t, m, press("esc"))
	if m.detailOpen || strings.Contains(ansi.Strip(m.content()), "Description") {
		t.Error("esc did not close the detail pane")
	}
}

func TestDetailFullScreenWhenNarrow(t *testing.T) {
	m := send(t, New(1, nil, Options{}), tea.WindowSizeMsg{Width: 80, Height: 30}, loadedMsg{board: testBoard(3)}, press("down"), press("enter"))
	out := ansi.Strip(m.content())
	if m.split() || !strings.Contains(out, "Description") || strings.Contains(out, "Assignee") {
		t.Errorf("want full-screen detail without the table, got:\n%s", out)
	}
}

func TestDetailShowsLatestCommentsNewestFirst(t *testing.T) {
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	b := testBoard(1)
	b.Issues[0].Comments = []domain.Comment{
		{AuthorName: "Old One", Body: "first", Created: now.Add(-96 * time.Hour)},
		{AuthorName: "Pat Client", Body: "*Any* update?", Created: now.Add(-50 * time.Hour), Role: domain.RolePO},
		{AuthorName: "Sam Internal", Body: "reviewed", Created: now.Add(-3 * time.Hour), Role: domain.RoleInternal},
		{AuthorName: "Alex Backend", Body: "deployed", Created: now.Add(-5 * time.Minute), Role: domain.RoleMe},
	}
	b.Issues[0].CommentTotal = 6
	m := New(1, nil, Options{})
	m.now = func() time.Time { return now }
	m = send(t, m, tea.WindowSizeMsg{Width: 160, Height: 40}, loadedMsg{board: b}, press("down"), press("enter"))
	out := ansi.Strip(m.content())

	iDeployed, iReviewed, iUpdate := strings.Index(out, "deployed"), strings.Index(out, "reviewed"), strings.Index(out, "Any update?")
	if iDeployed < 0 || iReviewed < 0 || iUpdate < 0 || !(iDeployed < iReviewed && iReviewed < iUpdate) {
		t.Errorf("comments not newest-first or markup kept:\n%s", out)
	}
	if !strings.Contains(out, "first") || !strings.Contains(out, "2 older comment(s) not loaded") {
		t.Errorf("want every loaded comment plus a note about the rest:\n%s", out)
	}
	for _, want := range []string{"Alex Backend (me) · 5m ago", "Sam Internal (INT) · 3h ago", "Pat Client (PO) · 2d ago", "Comments (6)"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q", want)
		}
	}
}

func TestRelTime(t *testing.T) {
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	tests := map[time.Duration]string{
		10 * time.Second:    "just now",
		5 * time.Minute:     "5m ago",
		3 * time.Hour:       "3h ago",
		50 * time.Hour:      "2d ago",
		40 * 24 * time.Hour: "2026-10-30",
	}
	for ago, want := range tests {
		if got := relTime(now, now.Add(-ago)); got != want {
			t.Errorf("relTime(-%v) = %q, want %q", ago, got, want)
		}
	}
	if got := relTime(now, time.Time{}); got != "unknown" {
		t.Errorf("zero time = %q", got)
	}
}

// groupedBoard has two columns, two parents and a done issue.
func groupedBoard() Board {
	return Board{
		Name: "Demo Backlog",
		Columns: []domain.Column{
			{Name: "Nog doen", StatusIDs: []string{"1"}},
			{Name: "Actief", StatusIDs: []string{"2"}},
			{Name: "Gereed", StatusIDs: []string{"3"}},
		},
		Issues: []domain.Issue{
			{Key: "D-1", Summary: "todo one", StatusID: "1", StatusCategory: domain.CategoryToDo, Assignee: "Sam", Parent: "D-10 Story B"},
			{Key: "D-2", Summary: "active one", StatusID: "2", StatusCategory: domain.CategoryInProgress, Assignee: "Alex", Parent: "D-9 Story A"},
			{Key: "D-3", Summary: "done one", StatusID: "3", StatusCategory: domain.CategoryDone, Assignee: "Alex", Parent: "D-9 Story A"},
		},
	}
}

// rowsText lists the visible rows: "# Group (n)" / "> Group (n)" for open /
// folded headers, the issue key otherwise.
func rowsText(m Model) []string {
	var out []string
	for _, r := range m.list.rows {
		switch {
		case r.header && r.collapsed:
			out = append(out, fmt.Sprintf("> %s (%d)", r.group, r.count))
		case r.header:
			out = append(out, fmt.Sprintf("# %s (%d)", r.group, r.count))
		default:
			out = append(out, r.issue.Key)
		}
	}
	return out
}

func loadedOpen(t *testing.T) Model {
	t.Helper()
	src := fakeSource{board: groupedBoard()}
	m := New(1, src, Options{})
	b, _ := src.Board(context.Background(), false)
	return send(t, m, tea.WindowSizeMsg{Width: 100, Height: 30}, loadedMsg{board: b})
}

func TestOpenGroupedByColumn(t *testing.T) {
	m := loadedOpen(t)
	want := []string{"# Nog doen (1)", "D-1", "# Actief (1)", "D-2"}
	if got := rowsText(m); !reflect.DeepEqual(got, want) {
		t.Errorf("rows = %q, want %q", got, want)
	}
	if title := ansi.Strip(m.title()); !strings.Contains(title, "Demo Backlog · open · by column · 2 issues") {
		t.Errorf("title = %q", title)
	}
}

// Only a status that says more than the header shows.
func TestStatusLeftOutUnderItsOwnColumn(t *testing.T) {
	b := groupedBoard()
	b.Columns[1].StatusIDs = []string{"2", "4"}
	b.Issues[1].Status = "actief"
	b.Issues[2].StatusID, b.Issues[2].Status, b.Issues[2].StatusCategory = "4", "Geblokkeerd", domain.CategoryInProgress
	for _, w := range []int{120, 80, 45} {
		m := send(t, New(1, nil, Options{}), tea.WindowSizeMsg{Width: w, Height: 30}, loadedMsg{board: b})
		if s := ansi.Strip(m.list.view()); strings.Contains(s, "actief") || !strings.Contains(s, "Geblokke") {
			t.Errorf("width %d by column:\n%s", w, s)
		}
		m = send(t, m, press("g"), press("a"))
		if s := ansi.Strip(m.list.view()); !strings.Contains(s, "actief") {
			t.Errorf("width %d by assignee lost the status:\n%s", w, s)
		}
	}
}

func TestGroupMenu(t *testing.T) {
	m := send(t, loadedOpen(t), press("g"))
	if m.dialog.kind != dialogGroup || !strings.Contains(ansi.Strip(m.View().Content), "Group by") {
		t.Fatalf("g did not open the group menu: dialog=%v", m.dialog.kind)
	}
	m = send(t, m, press("p"))
	if got, want := rowsText(m), []string{"# D-10 Story B (1)", "D-1", "# D-9 Story A (1)", "D-2"}; !reflect.DeepEqual(got, want) {
		t.Errorf("by parent rows = %q, want %q", got, want)
	}
	m = send(t, m, press("g"), press("e"))
	if m.groupBy != domain.ByEpic || !strings.Contains(ansi.Strip(m.title()), "by epic") {
		t.Errorf("after g e: groupBy=%v title=%q", m.groupBy, ansi.Strip(m.title()))
	}
	m = send(t, m, press("g"), press("a"))
	if got, want := rowsText(m), []string{"# Alex (1)", "D-2", "# Sam (1)", "D-1"}; !reflect.DeepEqual(got, want) {
		t.Errorf("by assignee rows = %q, want %q", got, want)
	}
	if !strings.Contains(ansi.Strip(m.title()), "by assignee") {
		t.Errorf("title = %q", ansi.Strip(m.title()))
	}
	m = send(t, m, press("g"), press("x")) // other key: menu stays open
	if m.dialog.kind != dialogGroup || m.groupBy != domain.ByAssignee {
		t.Errorf("after g x: dialog=%v groupBy=%v, want the menu still open", m.dialog.kind, m.groupBy)
	}
	if m := send(t, m, press("esc")); m.dialog.kind != dialogNone || m.groupBy != domain.ByAssignee {
		t.Errorf("after esc: dialog=%v groupBy=%v, want closed, grouping kept", m.dialog.kind, m.groupBy)
	}
}

// Quit wins over every popup; esc is what closes one.
func TestQuitWorksInsidePopups(t *testing.T) {
	for _, open := range []string{"g", "?"} {
		m := send(t, loadedOpen(t), press(open))
		_, cmd := m.Update(press("q"))
		if cmd == nil {
			t.Fatalf("q after %s: no command, want quit", open)
		}
		if _, ok := cmd().(tea.QuitMsg); !ok {
			t.Errorf("q after %s did not quit", open)
		}
	}
}

func TestRegroupKeepsSelectedIssue(t *testing.T) {
	m := send(t, loadedOpen(t), press("down"), press("down"), press("down")) // D-2
	m = send(t, m, press("g"), press("a"))
	if is, ok := m.selected(); !ok || is.Key != "D-2" {
		t.Errorf("selected = %v %v, want D-2", is.Key, ok)
	}
}

func TestSpaceAndEnterFoldGroups(t *testing.T) {
	m := send(t, loadedOpen(t), press("down"), press("space")) // fold from an issue row
	if got, want := rowsText(m), []string{"> Nog doen (1)", "# Actief (1)", "D-2"}; !reflect.DeepEqual(got, want) {
		t.Errorf("after fold rows = %q, want %q", got, want)
	}
	if r, _ := m.list.current(); !r.header || r.group != "Nog doen" {
		t.Errorf("cursor not on folded header: %+v", r)
	}
	m = send(t, m, press("enter")) // enter on a header unfolds
	if got := rowsText(m); got[0] != "# Nog doen (1)" || m.detailOpen {
		t.Errorf("enter on header: rows=%q detailOpen=%v", got, m.detailOpen)
	}
}

func TestFoldAndUnfoldAll(t *testing.T) {
	m := send(t, loadedOpen(t), press("down"), press("-"))
	if got, want := rowsText(m), []string{"> Nog doen (1)", "> Actief (1)"}; !reflect.DeepEqual(got, want) {
		t.Errorf("after fold all rows = %q, want %q", got, want)
	}
	if r, _ := m.list.current(); !r.header || r.group != "Nog doen" {
		t.Errorf("cursor not on its group header: %+v", r)
	}
	m = send(t, m, press("down"), press("-")) // all folded already: stays folded
	if got, want := rowsText(m), []string{"> Nog doen (1)", "> Actief (1)"}; !reflect.DeepEqual(got, want) {
		t.Errorf("fold all again, rows = %q, want %q", got, want)
	}
	m = send(t, m, press("="))
	if got, want := rowsText(m), []string{"# Nog doen (1)", "D-1", "# Actief (1)", "D-2"}; !reflect.DeepEqual(got, want) {
		t.Errorf("after unfold all rows = %q, want %q", got, want)
	}
	if r, _ := m.list.current(); !r.header || r.group != "Actief" {
		t.Errorf("cursor moved off its group: %+v", r)
	}
}

func TestShiftJKScrollDetailsFromList(t *testing.T) {
	b := groupedBoard()
	b.Issues[0].Description = strings.Repeat("line\n", 80)
	m := send(t, New(1, fakeSource{board: b}, Options{}), tea.WindowSizeMsg{Width: 200, Height: 30}, loadedMsg{board: b})
	if m = send(t, m, press("down"), press("J")); m.detail.YOffset() != 0 {
		t.Fatalf("J scrolled closed details: offset %d", m.detail.YOffset())
	}
	m = send(t, m, press("enter"), press("tab")) // details open, focus back on the list
	m = send(t, m, press("J"), press("J"))
	if m.detail.YOffset() != 2 || m.focus != paneList {
		t.Errorf("after J J: offset=%d focus=%v, want 2 on the list", m.detail.YOffset(), m.focus)
	}
	if m = send(t, m, press("K")); m.detail.YOffset() != 1 {
		t.Errorf("after K: offset=%d, want 1", m.detail.YOffset())
	}
}

// With the details focused, J and K move the list to the next or previous
// issue, skipping group headers, and the details follow.
func TestShiftJKMoveListFromDetails(t *testing.T) {
	m := send(t, loadedOpen(t), tea.WindowSizeMsg{Width: 200, Height: 30}, press("down"), press("enter")) // D-1, details beside the list, focused
	if m.focus != paneDetail {
		t.Fatalf("focus = %v, want the details", m.focus)
	}
	m = send(t, m, press("J"))
	if r, _ := m.list.current(); r.issue.Key != "D-2" || m.focus != paneDetail || m.shownKey != "D-2" {
		t.Errorf("after J: cursor=%q shown=%q focus=%v, want D-2 shown, focus kept", r.issue.Key, m.shownKey, m.focus)
	}
	m = send(t, m, press("K"))
	if r, _ := m.list.current(); r.issue.Key != "D-1" || m.shownKey != "D-1" {
		t.Errorf("after K: cursor=%q shown=%q, want D-1", r.issue.Key, m.shownKey)
	}
}

func TestReboundKeys(t *testing.T) {
	km, err := keymap.Resolve(keymap.Map{
		keymap.Board:     {keymap.FoldAll: {"z"}, keymap.Group: {"G"}, keymap.Bottom: {"g"}, keymap.Quit: {"Q"}},
		keymap.GroupMenu: {keymap.ByAssignee: {"w"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	src := fakeSource{board: groupedBoard()}
	b, _ := src.Board(context.Background(), false)
	m := send(t, New(1, src, Options{Keys: km}), tea.WindowSizeMsg{Width: 100, Height: 30}, loadedMsg{board: b})

	if m = send(t, m, press("-")); rowsText(m)[0] != "# Nog doen (1)" {
		t.Errorf("old key - still folds: %q", rowsText(m))
	}
	if m = send(t, m, press("z")); rowsText(m)[0] != "> Nog doen (1)" {
		t.Errorf("z did not fold all: %q", rowsText(m))
	}
	m = send(t, m, press("G"))
	if m.dialog.kind != dialogGroup || !strings.Contains(ansi.Strip(m.View().Content), "w  assignee") {
		t.Fatalf("G did not open the group menu showing w: dialog=%v", m.dialog.kind)
	}
	if m = send(t, m, press("w")); m.groupBy != domain.ByAssignee {
		t.Errorf("w in the menu: groupBy = %v", m.groupBy)
	}
	if !regexp.MustCompile(`\bQ +quit\b`).MatchString(ansi.Strip(keysBox(m.width, m.height, m.keys.groups()))) {
		t.Error("keys overlay does not show the rebound quit key")
	}
	if _, cmd := m.Update(press("q")); cmd != nil {
		t.Error("q still quits after rebinding quit to Q")
	}
	if _, cmd := m.Update(press("ctrl+c")); cmd == nil {
		t.Error("ctrl+c no longer quits")
	}
}

func TestReloadKeepsDetailScroll(t *testing.T) {
	b := groupedBoard()
	b.Issues[0].Description = strings.Repeat("line\n", 80) // D-1
	b.Issues[1].Description = strings.Repeat("line\n", 80) // D-2
	b.Issues[0].StatusID = "2"                             // D-1 and D-2 both in Actief, D-1 first
	m := send(t, New(1, fakeSource{board: b}, Options{}), tea.WindowSizeMsg{Width: 200, Height: 30}, loadedMsg{board: b})
	m = send(t, m, press("down"), press("enter"), press("tab"), press("J"), press("J"), press("J"))
	if m.detail.YOffset() != 3 {
		t.Fatalf("offset before reload = %d, want 3", m.detail.YOffset())
	}

	m = send(t, m, loadedMsg{board: b}) // same issue still there
	if is, _ := m.selected(); is.Key != "D-1" || m.detail.YOffset() != 3 {
		t.Errorf("after reload: selected %s offset %d, want D-1 still at 3", is.Key, m.detail.YOffset())
	}

	gone := b
	gone.Issues = slices.Clone(b.Issues[1:]) // D-1 left the board
	m = send(t, m, loadedMsg{board: gone})
	if r, _ := m.list.current(); !r.header || m.detail.YOffset() != 0 {
		t.Errorf("after D-1 left: row %+v offset %d, want the top header from the top", r, m.detail.YOffset())
	}
}

func TestViewCyclesOpenDigestAll(t *testing.T) {
	m := loadedOpen(t)
	// open → digest needs finished issues: fetch again.
	tm, cmd := m.Update(press("v"))
	m = tm.(Model)
	if m.view != viewDigest || m.state != stateLoading || cmd == nil {
		t.Fatalf("v from open: view=%v state=%v, want a digest reload", m.view, m.state)
	}
	m = send(t, m, m.fetchBoard()())
	if !m.loadedAll {
		t.Fatal("digest board must include finished issues")
	}
	// Nothing changed and nothing waits on me: the digest is empty.
	if got := rowsText(m); len(got) != 0 {
		t.Errorf("digest rows = %q, want none", got)
	}
	if !strings.Contains(ansi.Strip(m.list.view()), "nothing waits on you") {
		t.Errorf("empty digest should say why:\n%s", ansi.Strip(m.list.view()))
	}

	// digest → all has every issue loaded already: no fetch.
	tm, cmd = m.Update(press("v"))
	m = tm.(Model)
	if m.view != viewAll || m.state != stateReady || cmd != nil {
		t.Fatalf("v from digest: view=%v state=%v cmd=%v, want all without a fetch", m.view, m.state, cmd != nil)
	}
	// The all-done Gereed group starts folded.
	want := []string{"# Nog doen (1)", "D-1", "# Actief (1)", "D-2", "> Gereed (1)"}
	if got := rowsText(m); !reflect.DeepEqual(got, want) {
		t.Errorf("all rows = %q, want %q", got, want)
	}
	if !strings.Contains(ansi.Strip(m.title()), "· all ·") {
		t.Errorf("title = %q", ansi.Strip(m.title()))
	}

	// all → open filters the loaded board.
	m = send(t, m, press("v"))
	if m.view != viewOpen || m.state != stateReady {
		t.Fatalf("v from all: view=%v state=%v", m.view, m.state)
	}
	if got := rowsText(m); !reflect.DeepEqual(got, want[:4]) {
		t.Errorf("open rows = %q, want %q", got, want[:4])
	}
}

func TestListScrollsWithCursor(t *testing.T) {
	m := send(t, New(1, nil, Options{}), tea.WindowSizeMsg{Width: 100, Height: 12}, loadedMsg{board: testBoard(30)})
	for range 20 {
		m = send(t, m, press("down"))
	}
	out := ansi.Strip(m.list.view())
	if !strings.Contains(out, "DEMO-20") || strings.Contains(out, "DEMO-1 ") {
		t.Errorf("list did not scroll to cursor:\n%s", out)
	}
}

// attentionBoard: D-1 waits on me (PO replied), D-2 is mine and stale,
// D-3 is someone else's, D-4 is mine and I replied last.
func attentionBoard(now time.Time) Board {
	day := 24 * time.Hour
	return Board{
		Me:        "me",
		StaleDays: 5,
		Columns:   []domain.Column{{Name: "Actief", StatusIDs: []string{"2"}}},
		Issues: []domain.Issue{
			{Key: "D-1", StatusID: "2", StatusCategory: domain.CategoryInProgress, AssigneeID: "me", Assignee: "Me",
				Comments: []domain.Comment{{Role: domain.RolePO, Created: now.Add(-2 * day)}}},
			{Key: "D-2", StatusID: "2", StatusCategory: domain.CategoryInProgress, AssigneeID: "me", Assignee: "Me",
				StatusChanged: now.Add(-6 * day)},
			{Key: "D-3", StatusID: "2", StatusCategory: domain.CategoryInProgress, AssigneeID: "other", Assignee: "Other",
				Comments: []domain.Comment{{Role: domain.RoleInternal, Created: now.Add(-3 * time.Hour)}}},
			{Key: "D-4", StatusID: "2", StatusCategory: domain.CategoryInProgress, AssigneeID: "me", Assignee: "Me",
				Comments: []domain.Comment{{Role: domain.RoleMe, Created: now.Add(-day)}}},
		},
	}
}

func loadedAttention(t *testing.T) Model {
	t.Helper()
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	m := New(1, nil, Options{})
	m.now = func() time.Time { return now }
	return send(t, m, tea.WindowSizeMsg{Width: 120, Height: 30}, loadedMsg{board: attentionBoard(now)})
}

func TestSignalsAndMarkers(t *testing.T) {
	m := loadedAttention(t)
	want := map[string]struct {
		signal string
		needed bool
	}{
		"D-1": {"PO 2d", true},
		"D-2": {"⧖6d", false},
		"D-3": {"INT 3h", false},
		"D-4": {"me 1d", false},
	}
	for _, r := range m.list.rows {
		if r.header {
			continue
		}
		w := want[r.issue.Key]
		if got := ansi.Strip(r.styled); got != w.signal || r.needed != w.needed {
			t.Errorf("%s: signal=%q needed=%v, want %q %v", r.issue.Key, got, r.needed, w.signal, w.needed)
		}
	}
	out := ansi.Strip(m.list.view())
	if !strings.Contains(out, "! D-1") || strings.Contains(out, "! D-3") {
		t.Errorf("needed marker wrong:\n%s", out)
	}
}

func TestNeededFilter(t *testing.T) {
	m := send(t, loadedAttention(t), press("n"))
	if got, want := rowsText(m), []string{"# Actief (1)", "D-1"}; !reflect.DeepEqual(got, want) {
		t.Errorf("rows = %q, want %q", got, want)
	}
	if !strings.Contains(ansi.Strip(m.title()), "open (needs me)") {
		t.Errorf("title = %q", ansi.Strip(m.title()))
	}
	m = send(t, m, press("n"))
	if len(rowsText(m)) != 5 {
		t.Errorf("filter did not toggle off: %q", rowsText(m))
	}
}

func TestDetailExplainsAttention(t *testing.T) {
	m := send(t, loadedAttention(t), press("down"), press("enter"))
	out := ansi.Strip(m.content())
	if !strings.Contains(out, "! waiting on you: PO commented last") {
		t.Errorf("detail missing reason:\n%s", out)
	}
	m = send(t, m, press("tab"), press("down"))
	if out := ansi.Strip(m.content()); strings.Contains(out, "waiting on you") || !strings.Contains(out, "in this status 6d") {
		t.Errorf("a stale issue does not wait on me:\n%s", out)
	}
}

func TestEmptyListMessage(t *testing.T) {
	b := attentionBoard(time.Now())
	b.Issues = b.Issues[2:3] // only someone else's issue
	m := send(t, New(1, nil, Options{}), tea.WindowSizeMsg{Width: 120, Height: 20}, loadedMsg{board: b}, press("n"))
	if !strings.Contains(ansi.Strip(m.content()), "nothing to show") {
		t.Error("empty filtered list shows no message")
	}
}

func typeText(t *testing.T, m Model, text string) Model {
	t.Helper()
	for _, r := range text {
		m = send(t, m, tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	return m
}

func TestSearchFiltersAsYouType(t *testing.T) {
	m := send(t, loadedOpen(t), press("/"))
	if !m.searching {
		t.Fatal("/ did not start searching")
	}
	m = typeText(t, m, "d-9") // matches D-2 by its parent "D-9 Story A"
	if got, want := rowsText(m), []string{"# Actief (1)", "D-2"}; !reflect.DeepEqual(got, want) {
		t.Errorf("rows = %q, want %q", got, want)
	}
	if out := ansi.Strip(m.content()); !strings.Contains(out, "/d-9") {
		t.Errorf("search input not shown:\n%s", out)
	}

	// q is text while searching, not quit.
	m2, cmd := m.Update(press("q"))
	if cmd != nil {
		if _, quit := cmd().(tea.QuitMsg); quit {
			t.Fatal("q quit while searching")
		}
	}

	m = send(t, m2, press("enter"))
	if m.searching || !strings.Contains(ansi.Strip(m.title()), `filter "d-9q"`) {
		t.Errorf("enter should keep the filter; searching=%v title=%q", m.searching, ansi.Strip(m.title()))
	}
	m = send(t, m, press("esc"))
	if m.query != "" || len(rowsText(m)) != 4 {
		t.Errorf("esc did not clear the filter: query=%q rows=%q", m.query, rowsText(m))
	}
}

func TestSearchEscCancels(t *testing.T) {
	m := typeText(t, send(t, loadedOpen(t), press("/")), "nomatch")
	if !strings.Contains(ansi.Strip(m.content()), "nothing to show") {
		t.Error("no-match filter should show the empty message")
	}
	m = send(t, m, press("esc"))
	if m.searching || m.query != "" || len(rowsText(m)) != 4 {
		t.Errorf("esc while typing did not cancel: searching=%v query=%q", m.searching, m.query)
	}
}

func TestMatchesQuery(t *testing.T) {
	is := domain.Issue{Key: "GOUD-12", Summary: "Events op website", Assignee: "Sam", Parent: "GOUD-1 Livegang", Status: "Actief"}
	for q, want := range map[string]bool{
		"goud-12": true, "events website": true, "livegang": true, "sam actief": true, "events nope": false,
	} {
		if got := matchesQuery(is, q); got != want {
			t.Errorf("matchesQuery(%q) = %v, want %v", q, got, want)
		}
	}
}

func TestOpenInBrowser(t *testing.T) {
	var opened string
	src := fakeSource{board: groupedBoard()}
	m := New(1, src, Options{Open: func(k string) error { opened = k; return nil }})
	b, _ := src.Board(context.Background(), false)
	m = send(t, m, tea.WindowSizeMsg{Width: 100, Height: 30}, loadedMsg{board: b}, press("down"))

	tm, cmd := m.Update(press("o"))
	if cmd == nil {
		t.Fatal("o started no command")
	}
	m = send(t, tm, cmd())
	if opened != "D-1" || !strings.Contains(ansi.Strip(m.title()), "opened D-1 in the browser") {
		t.Errorf("opened=%q title=%q", opened, ansi.Strip(m.title()))
	}

	m = send(t, m, openedMsg{key: "D-1", err: errors.New("no browser")})
	if !strings.Contains(ansi.Strip(m.title()), "could not open the browser: no browser") {
		t.Errorf("error not shown: %q", ansi.Strip(m.title()))
	}
	m = send(t, m, press("down"))
	if m.status != "" {
		t.Error("status should clear on the next key")
	}
}

func attachmentBoard() Board {
	return Board{Issues: []domain.Issue{{
		Key:         "D-1",
		Summary:     "Menu",
		Status:      "Nog doen",
		Description: "See !menu.png|thumbnail! and !other.png!",
		Attachments: []domain.Attachment{
			{ID: "10057", Filename: "menu.png", MimeType: "image/png", Size: 54718},
			{ID: "10058", Filename: "spec.pdf", MimeType: "application/pdf", Size: 3 << 20},
		},
	}}}
}

func TestOpenAttachment(t *testing.T) {
	var opened domain.Attachment
	m := New(1, fakeSource{}, Options{OpenAttachment: func(a domain.Attachment) error { opened = a; return nil }})
	m = send(t, m, tea.WindowSizeMsg{Width: 100, Height: 30}, loadedMsg{board: attachmentBoard()}, press("down"))

	tm, cmd := m.Update(press("2"))
	if cmd == nil {
		t.Fatal("2 started no command")
	}
	m = send(t, tm, cmd())
	if opened.ID != "10058" || !strings.Contains(ansi.Strip(m.title()), "opened spec.pdf in the browser") {
		t.Errorf("opened=%+v title=%q", opened, ansi.Strip(m.title()))
	}

	tm, cmd = m.Update(press("3"))
	if cmd != nil {
		t.Error("3 should open nothing: the issue has 2 attachments")
	}
	if got := tm.(Model).status; got != "D-1 has no attachment 3" {
		t.Errorf("status = %q", got)
	}
}

func TestAttachmentKeysDisabledWithoutOpener(t *testing.T) {
	m := send(t, New(1, fakeSource{}, Options{}), tea.WindowSizeMsg{Width: 100, Height: 30}, loadedMsg{board: attachmentBoard()}, press("down"))
	if _, cmd := m.Update(press("1")); cmd != nil {
		t.Error("1 should do nothing without an attachment opener")
	}
}

func TestDetailListsAttachments(t *testing.T) {
	is := attachmentBoard().Issues[0]
	got := ansi.Strip(renderDetail(is, domain.Attention{}, nil, nil, 80, time.Now()))
	for _, want := range []string{
		"See [image 1: menu.png] and [image: other.png]",
		"Attachments (2)",
		"1 menu.png · 53 KB",
		"2 spec.pdf · 3.0 MB",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("detail lacks %q:\n%s", want, got)
		}
	}

	is.Attachments = nil
	if strings.Contains(ansi.Strip(renderDetail(is, domain.Attention{}, nil, nil, 80, time.Now())), "Attachments") {
		t.Error("attachments section shown for an issue without attachments")
	}
}

func TestOpenDisabledWithoutOpener(t *testing.T) {
	m := send(t, loadedOpen(t), press("down"))
	if _, cmd := m.Update(press("o")); cmd != nil {
		t.Error("o should do nothing without an opener")
	}
}

func TestRefreshReloads(t *testing.T) {
	m := loadedOpen(t)
	tm, cmd := m.Update(press("R"))
	m = tm.(Model)
	if m.state != stateLoading || cmd == nil {
		t.Fatalf("r: state=%v cmd=%v", m.state, cmd != nil)
	}
	m = send(t, m, m.fetchBoard()())
	if m.state != stateReady || m.view != viewOpen {
		t.Errorf("after refresh: state=%v view=%v (view must not change)", m.state, m.view)
	}
}

func TestListOffsetNeverLeavesBlankTail(t *testing.T) {
	m := send(t, New(1, nil, Options{}), tea.WindowSizeMsg{Width: 100, Height: 12}, loadedMsg{board: testBoard(30)})
	m = send(t, m, press(">")) // bottom: scrolls far down
	// Grow the terminal: the list must pull rows back into view rather
	// than keep the old offset and leave the end of the pane empty.
	m = send(t, m, tea.WindowSizeMsg{Width: 100, Height: 40})
	if got, maxOffset := m.list.offset, max(len(m.list.rows)-m.list.visibleRows(), 0); got > maxOffset {
		t.Errorf("offset = %d, want <= %d", got, maxOffset)
	}
}

func TestDetailShowsGroupOnHeader(t *testing.T) {
	m := send(t, loadedOpen(t), tea.WindowSizeMsg{Width: 160, Height: 30}, press("down"), press("enter"), press("tab"))
	if !strings.Contains(ansi.Strip(m.content()), "D-1  todo one") {
		t.Fatal("detail did not show D-1")
	}
	m = send(t, m, press("up")) // onto the "Nog doen" header
	out := ansi.Strip(m.content())
	if strings.Contains(out, "D-1  todo one") || !strings.Contains(out, "1 issue(s) · open") {
		t.Errorf("header should replace the stale issue with a group summary:\n%s", out)
	}
}

func TestSignalTextGlyphs(t *testing.T) {
	a := domain.Attention{Stale: true, InStatus: 6 * 24 * time.Hour}
	if got := SignalText(a, domain.Checklist{}, time.Now(), false); got != "⧖6d" {
		t.Errorf("plain = %q", got)
	}
	got := SignalText(a, domain.Checklist{}, time.Now(), true)
	if got != "\U000F051F6d" {
		t.Errorf("nerd = %q", got)
	}
	// The list pads columns by display width; the glyph must count as one.
	if w := lipgloss.Width(got); w != 3 {
		t.Errorf("nerd signal width = %d, want 3", w)
	}
}

func TestSignalTextChecklist(t *testing.T) {
	cl := domain.Checklist{Total: 3, Unchecked: 2}
	a := domain.Attention{HasComment: true, LastBy: domain.RolePO, LastAt: time.Now().Add(-49 * time.Hour), ChecklistOpen: true}
	if got := SignalText(a, cl, time.Now(), false); got != "PO 2d ☐1/3" {
		t.Errorf("plain = %q", got)
	}
	if got := SignalText(a, cl, time.Now(), true); got != "PO 2d \U000F07561/3" {
		t.Errorf("nerd = %q", got)
	}
	a.ChecklistOpen = false
	if got := SignalText(a, cl, time.Now(), false); got != "PO 2d" {
		t.Errorf("closed checklist shown: %q", got)
	}
}

func TestDetailShowsChecklist(t *testing.T) {
	is := domain.Issue{Key: "D-1", Summary: "s", Checklist: domain.Checklist{
		Total: 3, Unchecked: 2, UncheckedMandatory: 1, Items: "Check spacing Check colour",
	}}
	got := ansi.Strip(renderDetail(is, domain.Attention{}, nil, nil, 80, time.Now()))
	for _, want := range []string{"Checklist (1/3 done)", "1 required item(s) open", "Check spacing Check colour", "press o"} {
		if !strings.Contains(got, want) {
			t.Errorf("detail lacks %q:\n%s", want, got)
		}
	}

	is.Checklist = domain.Checklist{}
	if strings.Contains(ansi.Strip(renderDetail(is, domain.Attention{}, nil, nil, 80, time.Now())), "Checklist") {
		t.Error("checklist section shown for an issue without a checklist")
	}
}

func TestColouredListKeepsColumns(t *testing.T) {
	m := loadedAttention(t)
	lines := strings.Split(m.list.view(), "\n")
	for i, l := range lines[:6] {
		if w := ansi.StringWidth(l); w != m.list.width {
			t.Errorf("line %d is %d wide, want %d: %q", i, w, m.list.width, ansi.Strip(l))
		}
	}
	// Row D-1 (not under the cursor) is drawn in colour: key, signal,
	// marker, and my name as assignee.
	row := lines[2]
	for _, want := range []string{st.Key.Render("D-1"), st.roleStyle(domain.RolePO).Render("PO 2d"), st.Needed.Render("!"), st.Mine.Render("Me")} {
		if !strings.Contains(row, want) {
			t.Errorf("row %q lacks %q", row, want)
		}
	}
}

func TestFutureSprintMarkedInTitle(t *testing.T) {
	b := testBoard(1)
	b.Sprint = "Q4"
	m := send(t, New(1, nil, Options{}), tea.WindowSizeMsg{Width: 120, Height: 20}, loadedMsg{board: b})
	if got := ansi.Strip(m.title()); !strings.Contains(got, "Q4 (not started)") {
		t.Errorf("title = %q, want the future sprint marked", got)
	}
	b.SprintStarted = true
	m = send(t, m, loadedMsg{board: b})
	if got := ansi.Strip(m.title()); strings.Contains(got, "not started") {
		t.Errorf("title = %q, an active sprint is started", got)
	}
}

func TestSignalTextMention(t *testing.T) {
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	a := domain.Attention{HasComment: true, LastBy: domain.RoleInternal, LastAt: now.Add(-time.Hour),
		Needed: true, MentionBy: domain.RolePO, MentionAt: now.Add(-48 * time.Hour)}
	if got := SignalText(a, domain.Checklist{}, now, false); got != "@PO 2d" {
		t.Errorf("SignalText = %q, want the mention instead of the last comment", got)
	}
	if got := neededReason(a); got != "PO mentioned you" {
		t.Errorf("reason = %q", got)
	}
}

func TestNudge(t *testing.T) {
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	is := domain.Issue{Key: "D-1", Updated: now}
	a := domain.Attention{HasComment: true, LastBy: domain.RoleMe, LastAt: now.Add(-6 * 24 * time.Hour),
		NudgeAt: now.Add(-6 * 24 * time.Hour), NudgeWho: []string{"a", "gone"}}
	if got := SignalText(a, domain.Checklist{}, now, false); got != "nudge 6d" {
		t.Errorf("SignalText = %q", got)
	}
	out := ansi.Strip(renderDetail(is, a, nil, map[string]string{"a": "Alex"}, 100, now))
	if !strings.Contains(out, "you wait on Alex, someone: no comment for 6d") {
		t.Errorf("detail:\n%s", out)
	}
}

func TestDaysLeft(t *testing.T) {
	ams := time.FixedZone("CET", 3600)
	now := time.Date(2026, 12, 22, 23, 30, 0, 0, ams)
	for _, tt := range []struct {
		end  string
		want string
	}{
		{"2026-12-22T01:00:00Z", "ends today"},
		{"2026-12-22T23:30:00Z", "1 day left"}, // the 23rd here
		{"2026-12-31T04:06:13Z", "9 days left"},
		{"2026-12-21T12:00:00Z", "1 day over"},
		{"2026-12-17T22:00:00Z", "5 days over"},
	} {
		end, err := time.Parse(time.RFC3339, tt.end)
		if err != nil {
			t.Fatal(err)
		}
		if got := daysLeft(now, end); got != tt.want {
			t.Errorf("%s: %q, want %q", tt.end, got, tt.want)
		}
	}
}

func TestTitleSprintDaysLeft(t *testing.T) {
	m := loadedAttention(t)
	b := m.board
	b.Sprint, b.SprintStarted, b.SprintEnd = "Sprint 9", true, m.now().Add(3*24*time.Hour)
	m = send(t, m, loadedMsg{board: b})
	if got := ansi.Strip(m.title()); !strings.Contains(got, "Sprint 9 (3 days left)") {
		t.Errorf("title = %q", got)
	}
	m = send(t, m, tea.WindowSizeMsg{Width: 45, Height: 30})
	if got := ansi.Strip(m.title()); strings.Contains(got, "days left") || !strings.Contains(got, "Sprint 9") {
		t.Errorf("narrow title = %q, want the sprint without its days", got)
	}
	b.SprintStarted = false
	m = send(t, m, tea.WindowSizeMsg{Width: 120, Height: 30}, loadedMsg{board: b})
	if got := ansi.Strip(m.title()); strings.Contains(got, "days left") {
		t.Errorf("future sprint: title = %q", got)
	}
}
