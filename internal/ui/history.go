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

// restoreView applies the board's remembered grouping and view, before the first fetch so the right issues load. Filters are never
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

// saveView remembers the grouping and view for next time.
func (m *Model) saveView() {
	if m.opts.History != nil {
		m.historyErr(m.opts.History.SaveView(m.groupBy.String(), m.view.String()))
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

// seenChange is the change the detail pane cleared on opening an issue.
type seenChange struct {
	key    string
	change domain.Change
}

// markSeen clears one issue's marker and records it.
func (m *Model) markSeen(is domain.Issue) {
	delete(m.changed, is.Key)
	m.historyErr(m.opts.History.MarkSeen(is))
}

// openReadMenu opens the mark-read popup, which offers to clear status
// changes only or everything. The filter and needs-me view apply.
func (m Model) openReadMenu() (tea.Model, tea.Cmd) {
	if m.anyCount() == 0 {
		m.status = "nothing changed"
		return m, nil
	}
	m.dialog = dialog{kind: dialogRead}
	return m, nil
}

// handleReadMenu marks status changes (s) or everything (a) read; esc
// closes the menu. The keys live in the popup and are fixed, as in the
// edit menu. A wide popup adds a cursor: j/k choose, enter marks.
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

// markSelectedRead clears the selected issue's markers without opening
// it. In the digest it stays listed until the next load.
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

// markAllRead clears every marker of the visible issues.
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

// markStatusRead clears the status changes of the visible issues; other
// changes keep their marker.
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

// changedCount counts the visible issues with a content change (the
// changed marker).
func (m Model) changedCount() int {
	return m.countChanges(domain.Change.Content)
}

// movedCount counts the visible issues whose status changed.
func (m Model) movedCount() int {
	return m.countChanges(func(c domain.Change) bool { return c.StatusMoved })
}

// anyCount counts the visible issues with any change.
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
