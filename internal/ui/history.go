package ui

import (
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/LiquidMonkey/jiraffe/internal/domain"
)

// Local board memory (ADR 0004). Nothing here is sent to Jira. A failing
// state file only shows in the title line.

// Runs after every load.
func (m *Model) trackHistory() {
	h := m.opts.History
	if h == nil {
		return
	}
	if !m.opened {
		m.opened = true
		m.historyErr(h.Opened(m.boardName()))
	}
	if !h.Tracking() {
		return
	}
	var mine []domain.Issue
	for k := range m.wrote {
		if is, ok := m.issueByKey(k); ok {
			mine = append(mine, is)
		}
	}
	m.wrote = nil
	m.historyErr(h.MarkSeen(mine...))
	seen, err := h.Seen(m.board.Issues)
	m.historyErr(err)
	m.changed = map[string]domain.Change{}
	for _, is := range m.board.Issues {
		s, ok := seen[is.Key]
		if !ok {
			continue
		}
		if c := domain.Diff(s, is, m.board.Me); c.Any() {
			m.changed[is.Key] = c
		}
	}
	m.justSeen = nil
}

// Before the first fetch so the right issues load. Filters are never
// restored: they would hide issues without the user noticing.
func (m *Model) restoreView() {
	if m.opts.History == nil {
		return
	}
	name, view, ok := m.opts.History.LastView()
	if !ok {
		return
	}
	if g, known := domain.ParseGroupBy(name); known {
		m.groupBy = g
	}
	m.view = parseViewMode(view)
}

func (m *Model) saveView() {
	if m.opts.History != nil {
		m.historyErr(m.opts.History.SaveView(m.groupBy.String(), m.view.String()))
	}
}

// My own writes are marked seen after the reload.
func (m *Model) noteWrite(issueKey string) {
	if m.wrote == nil {
		m.wrote = map[string]bool{}
	}
	m.wrote[issueKey] = true
}

// seenChange is the change the detail pane cleared on opening an issue.
type seenChange struct {
	key    string
	change domain.Change
}

func (m *Model) markSeen(is domain.Issue) {
	delete(m.changed, is.Key)
	m.historyErr(m.opts.History.MarkSeen(is))
}

// The filter and needs-me view apply.
func (m Model) openReadMenu() (tea.Model, tea.Cmd) {
	if m.anyCount() == 0 {
		m.status = "nothing changed"
		return m, nil
	}
	m.dialog = dialog{kind: dialogRead}
	return m, nil
}

// The popup keys are fixed, as in the edit menu.
func (m Model) handleReadMenu(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	k := msg.String()
	if m.scrollPreview(msg) {
		return m, nil
	}
	if m.widePopups() {
		switch k {
		case "up", "k":
			m.dialog.cursor, m.dialog.scroll = max(0, m.dialog.cursor-1), 0
			return m, nil
		case "down", "j":
			m.dialog.cursor, m.dialog.scroll = min(len(readOptions)-1, m.dialog.cursor+1), 0
			return m, nil
		case "enter":
			k = readOptions[m.dialog.cursor]
		}
	}
	switch k {
	case "esc":
		m.dialog = dialog{}
	case "s":
		m.dialog = dialog{}
		m.markStatusRead()
	case "a":
		m.dialog = dialog{}
		m.markAllRead()
	}
	return m, nil
}

// In the digest the issue stays listed until the next load.
func (m *Model) markSelectedRead() {
	is, ok := m.selected()
	if !ok {
		return
	}
	if _, changed := m.changed[is.Key]; !changed {
		m.status = is.Key + " has nothing unread"
		return
	}
	m.markSeen(is)
	m.status = "marked " + is.Key + " read"
}

func (m *Model) markAllRead() {
	var seen []domain.Issue
	for _, is := range m.visibleIssues() {
		if _, ok := m.changed[is.Key]; ok {
			seen = append(seen, is)
			delete(m.changed, is.Key)
		}
	}
	m.status = fmt.Sprintf("marked %d read", len(seen))
	m.historyErr(m.opts.History.MarkSeen(seen...))
}

// Other changes keep their marker.
func (m *Model) markStatusRead() {
	var seen []domain.Issue
	for _, is := range m.visibleIssues() {
		c, ok := m.changed[is.Key]
		if !ok || !c.StatusMoved {
			continue
		}
		seen = append(seen, is)
		c.StatusMoved, c.FromStatus = false, ""
		m.changed[is.Key] = c
		if !c.Any() {
			delete(m.changed, is.Key)
		}
	}
	m.status = fmt.Sprintf("marked %d status change(s) read", len(seen))
	m.historyErr(m.opts.History.MarkStatusSeen(seen...))
}

// Content changes only (the changed marker).
func (m Model) changedCount() int {
	return m.countChanges(domain.Change.Content)
}

func (m Model) movedCount() int {
	return m.countChanges(func(c domain.Change) bool { return c.StatusMoved })
}

func (m Model) anyCount() int {
	return m.countChanges(domain.Change.Any)
}

func (m Model) countChanges(match func(domain.Change) bool) int {
	n := 0
	for _, is := range m.visibleIssues() {
		if match(m.changed[is.Key]) {
			n++
		}
	}
	return n
}

func (m *Model) historyErr(err error) {
	if err != nil {
		m.status = "history: " + err.Error()
	}
}
