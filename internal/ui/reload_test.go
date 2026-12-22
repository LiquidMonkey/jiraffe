package ui

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/LiquidMonkey/jiraffe/internal/domain"
)

func screenOf(m Model) string { return ansi.Strip(m.content()) }

func TestReloadKeepsTheBoardOnScreen(t *testing.T) {
	m := send(t, loadedOpen(t), press("R"))
	if s := screenOf(m); m.state != stateLoading || !strings.Contains(s, "D-1") || !strings.Contains(s, "loading…") {
		t.Fatalf("state=%v, want the board and a loading note:\n%s", m.state, s)
	}
	// Moving works; a second reload or an edit does not start.
	m = send(t, m, press("down"))
	if is, _ := m.selected(); is.Key != "D-1" {
		t.Errorf("selected = %q, want the cursor to move while loading", is.Key)
	}
	tm, cmd := m.Update(press("v"))
	if m = tm.(Model); cmd != nil || m.view != viewOpen || m.status != "wait for the reload" {
		t.Errorf("v while loading: cmd=%v view=%v status=%q", cmd != nil, m.view, m.status)
	}
}

func TestFailedReloadKeepsTheBoard(t *testing.T) {
	m := send(t, loadedOpen(t), press("R"), loadFailedMsg{err: errors.New("HTTP 503")})
	if s := screenOf(m); m.state != stateReady || !strings.Contains(s, "D-1") || !strings.Contains(s, "could not reload: HTTP 503") {
		t.Fatalf("state=%v:\n%s", m.state, s)
	}

	// The digest needs finished issues; without them the view goes back.
	m = send(t, m, press("v"), loadFailedMsg{err: errors.New("HTTP 503")})
	if m.view != viewOpen || !slices.Contains(rowsText(m), "D-1") {
		t.Errorf("view=%v rows=%q, want open again", m.view, rowsText(m))
	}
}

// Jira or a proxy may answer with an HTML page.
func TestErrorWithLineBreaksStaysOnOneLine(t *testing.T) {
	err := errors.New("HTTP 503: <html>\n<body>\n\tDown\n</body>")
	m := send(t, loadedOpen(t), press("R"), loadFailedMsg{err: err})
	if s := ansi.Strip(m.title()); strings.Contains(s, "\n") || !strings.Contains(s, "HTTP 503: <html> <body> Down") {
		t.Errorf("title = %q", s)
	}
	if got := strings.Count(screenOf(m), "\n") + 1; got != m.height {
		t.Errorf("screen has %d lines, want %d", got, m.height)
	}

	p := newPicker(Launcher{}).resize(100, 20)
	p.query = "x"
	p, _ = p.update(searchMsg{err: err})
	if got := strings.Count(p.content(), "\n") + 1; got != 20 {
		t.Errorf("start screen has %d lines, want 20", got)
	}
}

func TestFailedReloadAfterAnEditSaysBoth(t *testing.T) {
	m, _ := update(loadedOpen(t), assignedMsg{key: "D-1"})
	m = send(t, m, loadFailedMsg{err: errors.New("HTTP 503")})
	if want := "assigned D-1 to you, but could not reload: HTTP 503"; m.status != want {
		t.Errorf("status = %q, want %q", m.status, want)
	}
}

func TestRefreshSummaryDoesNotReplaceAnOpenPopup(t *testing.T) {
	m := refreshModel(t, true)
	next := attentionBoard(m.now())
	next.Issues = next.Issues[1:]
	m = send(t, m, press("R"), press("g"), loadedMsg{board: next})
	if m.dialog.kind != dialogGroup || !strings.Contains(m.status, "1 issue(s) changed") {
		t.Errorf("dialog=%v status=%q, want the group menu kept", m.dialog.kind, m.status)
	}
}

func TestNewSprintAfterRefresh(t *testing.T) {
	m := refreshModel(t, true)
	next := attentionBoard(m.now())
	next.Sprint, next.Issues = "Sprint 10", next.Issues[1:]
	m = send(t, m, press("R"), loadedMsg{board: next})
	if m.dialog.kind != dialogNone || m.status != "the board moved on to Sprint 10" {
		t.Errorf("dialog=%v status=%q, want no summary across sprints", m.dialog.kind, m.status)
	}
}

type refetchSource struct {
	fakeSource
	n *int
}

func (r refetchSource) Refetch() { *r.n++ }

type wroteSource struct {
	fakeSource
	ids *[]string
}

func (w wroteSource) Wrote(id string) { *w.ids = append(*w.ids, id) }

func TestReloadAfterAnEditNamesTheIssue(t *testing.T) {
	var ids []string
	b := groupedBoard()
	b.Issues[0].ID = "101"
	m := New(1, wroteSource{fakeSource{board: b}, &ids}, Options{})
	m = send(t, m, m.fetchBoard()())
	m, _ = update(m, assignedMsg{key: "D-1"})
	if m.fetchBoard()(); strings.Join(ids, ",") != "101" {
		t.Errorf("ids = %v, want the edited issue", ids)
	}
}

func TestOnlyRefreshRenewsTheSprint(t *testing.T) {
	n := 0
	m := New(1, refetchSource{fakeSource{board: groupedBoard()}, &n}, Options{})
	m = send(t, m, m.fetchBoard()())
	if n != 0 {
		t.Fatalf("first load refetched %d times", n)
	}
	m = send(t, m, press("R"))
	if m.fetchBoard()(); n != 1 {
		t.Errorf("R refetched %d times, want 1", n)
	}
}

func TestTitleShowsTheAge(t *testing.T) {
	m := loadedOpen(t)
	if strings.Contains(ansi.Strip(m.title()), "loaded") {
		t.Errorf("fresh title = %q", ansi.Strip(m.title()))
	}
	later := m.now().Add(2 * time.Hour)
	m.now = func() time.Time { return later }
	m = send(t, m, tea.FocusMsg{})
	if !strings.Contains(ansi.Strip(m.title()), "loaded 2h ago") {
		t.Errorf("title = %q", ansi.Strip(m.title()))
	}
}

// Rows: header, D-1, D-2, D-3 changed... The details are open beside the list.
func browsing(t *testing.T) (Model, *fakeHistory) {
	t.Helper()
	h := &fakeHistory{tracking: true, changed: []string{"D-1", "D-2", "D-3"}}
	return send(t, historyModel(t, h), press("down"), press("enter")), h
}

func TestPassingAnIssueKeepsItUnread(t *testing.T) {
	m, h := browsing(t)
	if !slices.Equal(h.seen, []string{"D-1"}) {
		t.Fatalf("seen = %v, want the opened D-1 at once", h.seen)
	}
	tm, cmd := m.Update(press("]"))
	m = tm.(Model)
	if cmd == nil || m.dwellKey != "D-2" {
		t.Fatalf("dwellKey = %q, want D-2 waiting", m.dwellKey)
	}
	passed := dwellMsg{m.dwellSeq}
	m = send(t, m, press("]"), passed)
	if slices.Contains(h.seen, "D-2") || !has(m, "D-2") {
		t.Errorf("seen = %v: D-2 was only passed", h.seen)
	}
	key := m.shownKey
	m = send(t, m, dwellMsg{m.dwellSeq})
	if !slices.Contains(h.seen, key) || has(m, key) {
		t.Errorf("seen = %v, want %s read after the wait", h.seen, key)
	}
	if !strings.Contains(ansi.Strip(m.detail.View()), "Since you last looked") {
		t.Error("the details must still say what changed")
	}
}

func TestPopupStopsTheReadWait(t *testing.T) {
	m, h := browsing(t)
	m = send(t, m, press("]"))
	wait := dwellMsg{m.dwellSeq}
	if m = send(t, m, press("g"), wait); slices.Contains(h.seen, "D-2") {
		t.Error("read behind a popup")
	}
	if m = send(t, m, press("esc")); m.dwellKey != "D-2" || m.dwellSeq == wait.seq {
		t.Errorf("dwellKey=%q: the wait must start again", m.dwellKey)
	}
}

func TestMarkUnreadStaysUnread(t *testing.T) {
	m, h := browsing(t)
	m = send(t, m, press("r"))
	if !has(m, "D-1") || slices.Contains(h.seen, "D-1") || m.status != "marked D-1 unread" {
		t.Fatalf("changed=%v seen=%v status=%q", m.changed, h.seen, m.status)
	}
	if m.dwellKey != "" {
		t.Error("the open issue must not be marked read again by itself")
	}
	// Coming back to it later does.
	m = send(t, m, press("]"), press("["))
	if m.dwellKey != "D-1" {
		t.Errorf("dwellKey = %q, want D-1", m.dwellKey)
	}
}

func TestMentionNamesFromTheBoard(t *testing.T) {
	b := testBoard(1)
	b.Me = "me"
	b.Issues[0].AssigneeID = "a:1"
	b.Issues[0].Description = "[~accountid:a:1] and [~accountid:me] and [~accountid:x]"
	m := send(t, New(1, nil, Options{}), tea.WindowSizeMsg{Width: 160, Height: 40}, loadedMsg{board: b}, press("down"), press("enter"))
	if s := screenOf(m); !strings.Contains(s, "@Alex Backend and @you and @someone") {
		t.Errorf("detail:\n%s", s)
	}
}

func TestCopyMenu(t *testing.T) {
	m := loadedOpen(t)
	m.now = func() time.Time { return time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC) }
	m.opts.IssueURL = func(k string) string { return "https://x.example/browse/" + k }
	for key, want := range map[string]string{"y": "D-1", "u": "https://x.example/browse/D-1", "b": "202612_D-1", "B": "202612_todo-one"} {
		c := send(t, m, press("down"), press("y"))
		if c.dialog.kind != dialogCopy || !strings.Contains(screenOf(c), "202612_todo-one") {
			t.Fatalf("y did not open the copy menu:\n%s", screenOf(c))
		}
		tm, cmd := c.Update(press(key))
		if cmd == nil || tm.(Model).dialog.kind != dialogNone {
			t.Fatalf("%s: no command, or the popup stayed", key)
		}
		if got := cmd(); got != (copyMsg{want}) {
			t.Errorf("%s copied %#v, want %q", key, got, want)
		}
	}
}

// Bubble Tea only knows its own clipboard message, so it must leave Root
// without the board tag.
func TestCopyReachesBubbleTea(t *testing.T) {
	r := NewRoot((&fakeLauncher{}).launcher(), Options{}, 7)
	tagged := r.tag(func() tea.Msg { return copyMsg{"D-1"} })()
	_, cmd := r.Update(tagged)
	if cmd == nil {
		t.Fatal("no clipboard command")
	}
	if got, want := cmd(), tea.SetClipboard("D-1")(); got != want {
		t.Errorf("got %#v, want %#v", got, want)
	}
}

func TestCountBoard(t *testing.T) {
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	b := attentionBoard(now)
	old := domain.Snap(b.Issues[2])
	old.Summary = "before"
	got := CountBoard(b, map[string]domain.Seen{b.Issues[2].Key: {At: now, Snap: &old}}, nil, now)
	if got != (BoardCounts{NeedMe: 1, Changed: 1}) {
		t.Errorf("counts = %+v, want 1 needs me, 1 changed", got)
	}
}

func TestStartScreenCounts(t *testing.T) {
	f := &fakeLauncher{}
	for id := 1; id <= 7; id++ {
		f.recent = append(f.recent, BoardRef{ID: id, Name: "Board"})
	}
	l := f.launcher()
	var counted []int
	l.Counts = func(id int) (BoardCounts, error) {
		counted = append(counted, id)
		if id == 2 {
			return BoardCounts{}, errors.New("locked")
		}
		return BoardCounts{NeedMe: id, Changed: 1}, nil
	}
	r := NewRoot(l, Options{}, 0)
	r = drive(t, r, tea.WindowSizeMsg{Width: 100, Height: 20}, recentMsg{list: f.recent})
	if len(counted) != maxCounted {
		t.Fatalf("counted %v, want the first %d", counted, maxCounted)
	}
	for _, want := range []string{"1 needs you 1 changed", "could not count", "3 need you 1 changed"} {
		if s := screen(r); !strings.Contains(s, want) {
			t.Errorf("missing %q:\n%s", want, s)
		}
	}
	// Only the failed one is tried again soon after; the board just left
	// brings its own counts.
	counted = nil
	r = drive(t, r, press("enter"), press("b"))
	if !slices.Equal(counted, []int{2}) || !strings.Contains(screen(r), "nothing new") {
		t.Errorf("counted again: %v\n%s", counted, screen(r))
	}
	for _, w := range []int{44, 75, 120} {
		r = drive(t, r, tea.WindowSizeMsg{Width: w, Height: 20})
		for _, line := range strings.Split(screen(r), "\n") {
			if ansi.StringWidth(line) > w {
				t.Errorf("width %d: line %q too wide", w, line)
			}
		}
		if !strings.Contains(screen(r), "changed") {
			t.Errorf("width %d lost the counts:\n%s", w, screen(r))
		}
	}
}

func TestLeavingAnOldBoardCountsItAgain(t *testing.T) {
	f := &fakeLauncher{recent: []BoardRef{{ID: 1, Name: "Board"}}}
	l := f.launcher()
	counted := 0
	l.Counts = func(int) (BoardCounts, error) {
		counted++
		return BoardCounts{NeedMe: 3}, nil
	}
	r := drive(t, NewRoot(l, Options{}, 0), tea.WindowSizeMsg{Width: 100, Height: 20}, recentMsg{list: f.recent}, press("enter"))
	counted = 0
	r.board.loadedAt = time.Now().Add(-5 * time.Hour)
	r = drive(t, r, press("b"))
	if counted != 1 || !strings.Contains(screen(r), "3 need you") {
		t.Errorf("counted %d times, want 1:\n%s", counted, screen(r))
	}
}

func TestStartScreenRecount(t *testing.T) {
	f := &fakeLauncher{recent: []BoardRef{{ID: 1, Name: "One"}, {ID: 2, Name: "Two"}}}
	l := f.launcher()
	err := errors.New("locked")
	counted := 0
	l.Counts = func(int) (BoardCounts, error) {
		counted++
		return BoardCounts{NeedMe: 3}, err
	}
	r := drive(t, NewRoot(l, Options{}, 0), tea.WindowSizeMsg{Width: 100, Height: 20}, recentMsg{list: f.recent})
	if s := screen(r); !strings.Contains(s, "could not count") || !strings.Contains(s, "R recount") {
		t.Fatalf("want failed counts and the key to retry:\n%s", s)
	}
	err, counted = nil, 0
	r = drive(t, r, press("R"))
	if s := screen(r); counted != 2 || strings.Contains(s, "could not count") || !strings.Contains(s, "3 need you") {
		t.Errorf("counted %d times, want both again:\n%s", counted, s)
	}
	// Fresh counts are renewed too; a count still running is not started twice.
	next, cmd := r.Update(press("R"))
	if cmd == nil {
		t.Fatal("R did not recount fresh boards")
	}
	if _, cmd = next.(Root).Update(press("R")); cmd != nil {
		t.Error("R started a second count while one runs")
	}
}
