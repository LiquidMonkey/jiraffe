package ui

import (
	"context"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// fakeLauncher records calls; boards open with an empty fake source.
type fakeLauncher struct {
	recent   []BoardRef
	found    []BoardRef
	sprints  map[int][]SprintRef
	opened   []int
	sprintOf []int // the sprint each opened board was asked for
	searched []string
	forgot   []int
}

func (f *fakeLauncher) launcher() Launcher {
	return Launcher{
		Open: func(id, sprint int) (Source, History) {
			f.opened = append(f.opened, id)
			f.sprintOf = append(f.sprintOf, sprint)
			return fakeSource{board: Board{Name: "Board"}}, nil
		},
		Recent:  func() ([]BoardRef, error) { return f.recent, nil },
		Sprints: func(id int) ([]SprintRef, error) { return f.sprints[id], nil },
		Forget: func(id int) error {
			f.forgot = append(f.forgot, id)
			var keep []BoardRef
			for _, b := range f.recent {
				if b.ID != id {
					keep = append(keep, b)
				}
			}
			f.recent = keep
			return nil
		},
		Search: func(q string) ([]BoardRef, error) {
			f.searched = append(f.searched, q)
			return f.found, nil
		},
	}
}

// drive sends messages to the root, running every command it returns
// (like Bubble Tea, but synchronously and without ticks).
func drive(t *testing.T, r Root, msgs ...tea.Msg) Root {
	t.Helper()
	for _, msg := range msgs {
		r = runAll(t, r, msg, 0)
	}
	return r
}

func runAll(t *testing.T, r Root, msg tea.Msg, depth int) Root {
	t.Helper()
	if depth > 20 {
		t.Fatal("command loop")
	}
	next, cmd := r.Update(msg)
	r = next.(Root)
	for _, m := range flatten(cmd) {
		if isTick(m) {
			continue
		}
		r = runAll(t, r, m, depth+1)
	}
	return r
}

// flatten runs a command and unpacks batches into their messages.
func flatten(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}
	msg := cmd()
	if b, ok := msg.(tea.BatchMsg); ok {
		var out []tea.Msg
		for _, c := range b {
			out = append(out, flatten(c)...)
		}
		return out
	}
	if msg == nil {
		return nil
	}
	return []tea.Msg{msg}
}

func unwrap(m tea.Msg) tea.Msg {
	if b, ok := m.(boardMsg); ok {
		return b.msg
	}
	return m
}

// isTick drops spinner ticks and cursor blinks, which would loop forever.
func isTick(m tea.Msg) bool {
	switch unwrap(m).(type) {
	case loadedMsg, loadFailedMsg, recentMsg, searchMsg, sprintsMsg, openBoardMsg, backMsg, openedMsg:
		return false
	}
	return true
}

func startScreen(t *testing.T, f *fakeLauncher) Root {
	t.Helper()
	r := NewRoot(f.launcher(), Options{}, 0)
	r.picker.now = func() time.Time { return time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC) }
	return drive(t, r, tea.WindowSizeMsg{Width: 100, Height: 20}, recentMsg{list: f.recent})
}

func screen(r Root) string { return ansi.Strip(r.picker.content()) }

func TestStartScreenListsRecentAndOpens(t *testing.T) {
	f := &fakeLauncher{recent: []BoardRef{
		{ID: 112, Name: "Website", LastOpened: time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)},
		{ID: 128, Name: "Modules List", LastOpened: time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)},
	}}
	r := startScreen(t, f)
	s := screen(r)
	if !strings.Contains(s, "Recent boards") || !strings.Contains(s, "112") || !strings.Contains(s, "Modules List") {
		t.Fatalf("screen:\n%s", s)
	}
	r = drive(t, r, press("down"), press("enter"))
	if !r.inBoard || len(f.opened) != 1 || f.opened[0] != 128 {
		t.Fatalf("inBoard=%v opened=%v, want board 128", r.inBoard, f.opened)
	}
	if r.board.state != stateReady || r.board.width != 100 {
		t.Errorf("board state=%v width=%d, want loaded and sized", r.board.state, r.board.width)
	}
}

func TestStartScreenTypedID(t *testing.T) {
	f := &fakeLauncher{recent: []BoardRef{{ID: 1, Name: "One"}}}
	r := drive(t, startScreen(t, f), press("1"), press("1"), press("2"), press("enter"))
	if !r.inBoard || len(f.opened) != 1 || f.opened[0] != 112 {
		t.Errorf("opened = %v, want 112", f.opened)
	}
}

func TestStartScreenSearch(t *testing.T) {
	f := &fakeLauncher{
		recent: []BoardRef{{ID: 1, Name: "One"}},
		found:  []BoardRef{{ID: 7, Name: "Website", Scrum: true, Project: "WEB"}},
	}
	r := drive(t, startScreen(t, f), press("/"), press("w"), press("e"), press("b"), press("enter"))
	if strings.Join(f.searched, ",") != "web" {
		t.Fatalf("searched = %v", f.searched)
	}
	s := screen(r)
	if !strings.Contains(s, `Boards matching "web"`) || !strings.Contains(s, "scrum · WEB") || strings.Contains(s, "One") {
		t.Fatalf("screen:\n%s", s)
	}
	if r = drive(t, r, press("esc")); !strings.Contains(screen(r), "Recent boards") {
		t.Errorf("esc must go back to the recent list:\n%s", screen(r))
	}
}

func TestStaleSearchIsDropped(t *testing.T) {
	f := &fakeLauncher{recent: []BoardRef{{ID: 1, Name: "One"}}}
	r := startScreen(t, f)
	r.picker.seq = 2
	r.picker.query = "new"
	r = drive(t, r, searchMsg{seq: 1, list: []BoardRef{{ID: 9, Name: "Old answer"}}})
	if strings.Contains(screen(r), "Old answer") {
		t.Error("an answer to an older search was shown")
	}
}

func TestForgetBoardOnlyInJiraffe(t *testing.T) {
	f := &fakeLauncher{recent: []BoardRef{{ID: 112, Name: "Website"}, {ID: 128, Name: "Modules"}}}
	r := drive(t, startScreen(t, f), press("d"))
	s := screen(r)
	if !strings.Contains(s, "Forget board") || !strings.Contains(s, "Jira is not changed") {
		t.Fatalf("screen:\n%s", s)
	}
	if r = drive(t, r, press("n")); len(f.forgot) != 0 || !strings.Contains(r.picker.status, "kept Website") {
		t.Fatalf("forgot=%v status=%q, want kept", f.forgot, r.picker.status)
	}
	r = drive(t, r, press("d"), press("y"))
	if len(f.forgot) != 1 || f.forgot[0] != 112 || len(r.picker.recent) != 1 || strings.Contains(screen(r), "  112 ") {
		t.Errorf("forgot=%v, screen:\n%s", f.forgot, screen(r))
	}
}

func TestNoRecentStartsTyping(t *testing.T) {
	r := startScreen(t, &fakeLauncher{})
	if !r.picker.typing || !strings.Contains(screen(r), "none yet") {
		t.Errorf("typing=%v screen:\n%s", r.picker.typing, screen(r))
	}
}

func TestBackToBoardsAndStaleBoardMessages(t *testing.T) {
	f := &fakeLauncher{recent: []BoardRef{{ID: 112, Name: "Website"}}}
	r := NewRoot(f.launcher(), Options{}, 112)
	if !r.inBoard {
		t.Fatal("with a board id the board opens first")
	}
	r = drive(t, r, tea.WindowSizeMsg{Width: 100, Height: 20}, boardMsg{gen: r.gen, msg: loadedMsg{board: Board{Name: "Website"}}})
	oldGen := r.gen
	r = drive(t, r, press("b"))
	if r.inBoard || !strings.Contains(screen(r), "Recent boards") {
		t.Fatalf("b must show the board list:\n%s", screen(r))
	}
	// A load of the board just left arrives late: dropped.
	r = drive(t, r, boardMsg{gen: oldGen, msg: loadedMsg{board: Board{Name: "Late"}}})
	if r.inBoard {
		t.Error("a late message reopened the old board")
	}
}

func TestBoardLoadFailureOffersBack(t *testing.T) {
	r := NewRoot((&fakeLauncher{}).launcher(), Options{}, 5)
	r = drive(t, r, boardMsg{gen: r.gen, msg: loadFailedMsg{err: context.DeadlineExceeded}})
	if !strings.Contains(ansi.Strip(r.board.content()), "Press b for the board list") {
		t.Errorf("content:\n%s", ansi.Strip(r.board.content()))
	}
}

func TestStartScreenAsksSprintWhenSeveralOpen(t *testing.T) {
	f := &fakeLauncher{
		recent: []BoardRef{{ID: 623, Name: "Updates"}, {ID: 112, Name: "Website"}},
		sprints: map[int][]SprintRef{
			623: {{ID: 6259, Name: "Search upgrade", Active: true}, {ID: 6391, Name: "Updates Q4", Active: true}, {ID: 6437, Name: "Updates Q1"}},
			112: {{ID: 1, Name: "Only sprint", Active: true}},
		},
	}
	r := drive(t, startScreen(t, f), press("enter"))
	s := screen(r)
	if r.inBoard || !strings.Contains(s, "Sprints of Updates · 623") || !strings.Contains(s, "Updates Q4") || !strings.Contains(s, "future") {
		t.Fatalf("inBoard=%v screen:\n%s", r.inBoard, s)
	}
	if r = drive(t, r, press("esc")); !strings.Contains(screen(r), "Recent boards") {
		t.Fatalf("esc must go back to the boards:\n%s", screen(r))
	}
	r = drive(t, r, press("enter"), press("down"), press("enter"))
	if !r.inBoard || len(f.opened) != 1 || f.opened[0] != 623 || f.sprintOf[0] != 6391 {
		t.Fatalf("opened=%v sprint=%v, want 623 at sprint 6391", f.opened, f.sprintOf)
	}
}

func TestStartScreenOpensSingleSprintBoardDirectly(t *testing.T) {
	f := &fakeLauncher{
		recent:  []BoardRef{{ID: 112, Name: "Website"}},
		sprints: map[int][]SprintRef{112: {{ID: 1, Name: "Only sprint", Active: true}}},
	}
	r := drive(t, startScreen(t, f), press("enter"))
	if !r.inBoard || len(f.opened) != 1 || f.sprintOf[0] != 0 {
		t.Errorf("opened=%v sprint=%v, want 112 straight away", f.opened, f.sprintOf)
	}
}

func TestStaleSprintAnswerIsDropped(t *testing.T) {
	f := &fakeLauncher{recent: []BoardRef{{ID: 1, Name: "One"}}}
	r := startScreen(t, f)
	r.picker.pick, r.picker.sprintSeq = BoardRef{ID: 1}, 2
	r = drive(t, r, sprintsMsg{seq: 1, list: nil})
	if r.inBoard {
		t.Error("an answer for a board the user left opened it")
	}
}

func TestLongSprintListKeepsCursorAndFooter(t *testing.T) {
	var many []SprintRef
	for i := 1; i <= 40; i++ {
		many = append(many, SprintRef{ID: 1000 + i, Name: "Sprint", Active: i == 1})
	}
	f := &fakeLauncher{recent: []BoardRef{{ID: 9, Name: "Big"}}, sprints: map[int][]SprintRef{9: many}}
	r := drive(t, startScreen(t, f), press("enter"))
	for range 30 {
		r = drive(t, r, press("j"))
	}
	s := screen(r)
	if lines := strings.Count(s, "\n") + 1; lines > 20 {
		t.Errorf("%d lines on a 20-line screen", lines)
	}
	if !strings.Contains(s, "1031") || !strings.Contains(s, "open sprint") {
		t.Errorf("cursor row or footer off screen:\n%s", s)
	}
}

func TestWindow(t *testing.T) {
	for _, tc := range []struct{ n, cursor, room, from, to int }{
		{5, 0, 10, 0, 5},
		{40, 0, 16, 0, 16},
		{40, 30, 16, 15, 31},
		{40, 39, 16, 24, 40},
		{40, 3, 0, 0, 40},
	} {
		if from, to := window(tc.n, tc.cursor, tc.room); from != tc.from || to != tc.to {
			t.Errorf("window(%d, %d, %d) = %d, %d, want %d, %d", tc.n, tc.cursor, tc.room, from, to, tc.from, tc.to)
		}
	}
}
