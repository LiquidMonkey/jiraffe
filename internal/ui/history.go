package ui

import (
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/LiquidMonkey/jiraffe/internal/domain"
)

// Local memory of the board: the recent list and the "changed since you
// last looked" markers (docs/adr/0004-local-board-history.md). Nothing here
// is sent to Jira. A failing state file only shows in the title line.

// trackHistory runs after every load: it records the board once, marks my
// own writes as seen, and works out which issues changed.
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
	changed, err := h.Changed(m.board.Issues)
	m.historyErr(err)
	if changed == nil {
		changed = map[string]bool{}
	}
	m.changed = changed
	m.justSeen = ""
}

// restoreView applies the board's remembered grouping and digest/all
// view, before the first fetch so the right issues load. Filters are never
// restored: they would hide issues without the user noticing.
func (m *Model) restoreView() {
	if m.opts.History == nil {
		return
	}
	name, all, ok := m.opts.History.LastView()
	if !ok {
		return
	}
	if g, known := domain.ParseGroupBy(name); known {
		m.groupBy = g
	}
	m.showAll = all
}

// saveView remembers the grouping and digest/all view for next time.
func (m *Model) saveView() {
	if m.opts.History != nil {
		m.historyErr(m.opts.History.SaveView(m.groupBy.String(), m.showAll))
	}
}

// noteWrite remembers an issue I changed in Jira, to mark it seen after
// the reload.
func (m *Model) noteWrite(issueKey string) {
	if m.wrote == nil {
		m.wrote = map[string]bool{}
	}
	m.wrote[issueKey] = true
}

// markSeen clears one issue's marker and records it.
func (m *Model) markSeen(is domain.Issue) {
	delete(m.changed, is.Key)
	m.historyErr(m.opts.History.MarkSeen(is))
}

// markAllSeen clears the marker of every visible changed issue (the
// filter and needs-me view apply).
func (m Model) markAllSeen() (tea.Model, tea.Cmd) {
	var seen []domain.Issue
	for _, is := range m.visibleIssues() {
		if m.changed[is.Key] {
			seen = append(seen, is)
		}
	}
	if len(seen) == 0 {
		m.status = "nothing changed"
		return m, nil
	}
	for _, is := range seen {
		delete(m.changed, is.Key)
	}
	m.status = fmt.Sprintf("marked %d seen", len(seen))
	m.historyErr(m.opts.History.MarkSeen(seen...))
	return m, nil
}

// changedCount counts the visible issues with a marker.
func (m Model) changedCount() int {
	n := 0
	for _, is := range m.visibleIssues() {
		if m.changed[is.Key] {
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
