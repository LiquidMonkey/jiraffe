package ui

import (
	"strings"
	"testing"
)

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
