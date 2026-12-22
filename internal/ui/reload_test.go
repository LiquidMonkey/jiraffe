package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func screenOf(m Model) string { return ansi.Strip(m.content()) }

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
