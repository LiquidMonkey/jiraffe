package ui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/LiquidMonkey/jiraffe/internal/domain"
)

func testBoard(n int) Board {
	issues := make([]domain.Issue, n)
	for i := range issues {
		issues[i] = domain.Issue{
			Key:      fmt.Sprintf("DEMO-%d", i+1),
			Summary:  fmt.Sprintf("Summary %d with a fairly long description text", i+1),
			Status:   "Nog doen",
			Assignee: "Alex Backend",
		}
	}
	return Board{Issues: issues, Total: n}
}

// send applies messages in order and returns the resulting model.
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
	case "ctrl+c":
		return tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}
	}
	r := []rune(s)[0]
	return tea.KeyPressMsg{Code: r, Text: s}
}

func TestFetchCommandProducesMessages(t *testing.T) {
	ok := New(1, func(context.Context) (Board, error) { return testBoard(2), nil })
	if msg, isLoaded := ok.fetch()().(loadedMsg); !isLoaded || len(msg.board.Issues) != 2 {
		t.Fatalf("fetch() = %#v, want loadedMsg with 2 issues", msg)
	}

	failing := New(1, func(context.Context) (Board, error) { return Board{}, errors.New("boom") })
	if _, isFailed := failing.fetch()().(loadFailedMsg); !isFailed {
		t.Fatal("fetch() on error did not return loadFailedMsg")
	}
}

func TestLoadingThenReady(t *testing.T) {
	m := send(t, New(128, nil), tea.WindowSizeMsg{Width: 100, Height: 20})
	if !strings.Contains(m.content(), "loading issues") {
		t.Fatalf("loading view = %q", m.content())
	}

	m = send(t, m, loadedMsg{board: testBoard(3)})
	out := ansi.Strip(m.content())
	for _, want := range []string{"board 128 · 3 issues", "DEMO-1", "DEMO-3", "Alex Backend", "quit"} {
		if !strings.Contains(out, want) {
			t.Errorf("ready view missing %q", want)
		}
	}
}

func TestPartialBoardShowsTotal(t *testing.T) {
	b := testBoard(2)
	b.Total = 80
	m := send(t, New(1, nil), tea.WindowSizeMsg{Width: 100, Height: 20}, loadedMsg{board: b})
	if !strings.Contains(m.content(), "2 of 80 issues") {
		t.Errorf("view = %q", m.content())
	}
}

func TestLoadFailedShowsError(t *testing.T) {
	m := send(t, New(1, nil), loadFailedMsg{err: errors.New("HTTP 401")})
	if !strings.Contains(m.content(), "HTTP 401") {
		t.Errorf("view = %q", m.content())
	}
}

func TestViewFitsTerminal(t *testing.T) {
	for _, size := range []tea.WindowSizeMsg{{Width: 80, Height: 24}, {Width: 140, Height: 10}, {Width: 60, Height: 40}} {
		for _, showAll := range []bool{false, true} {
			name := fmt.Sprintf("%dx%d/fullhelp=%v", size.Width, size.Height, showAll)
			t.Run(name, func(t *testing.T) {
				msgs := []tea.Msg{size, loadedMsg{board: testBoard(50)}}
				if showAll {
					msgs = append(msgs, press("?"))
				}
				out := send(t, New(1, nil), msgs...).content()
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
	m := send(t, New(1, nil), tea.WindowSizeMsg{Width: 100, Height: 20}, loadedMsg{board: testBoard(5)}, press("down"), press("j"))
	if got := m.table.Cursor(); got != 2 {
		t.Errorf("cursor = %d, want 2", got)
	}
}

func TestQuitKeys(t *testing.T) {
	for _, k := range []string{"q", "ctrl+c"} {
		_, cmd := New(1, nil).Update(press(k))
		if cmd == nil {
			t.Fatalf("%s: no command", k)
		}
		if _, ok := cmd().(tea.QuitMsg); !ok {
			t.Errorf("%s: command did not quit", k)
		}
	}
}
