package ui

import (
	"fmt"
	"time"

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
	handled, err := h.Handled()
	m.historyErr(err)
	m.handled = handled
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
	seen, err := h.Seen(m.board.SprintID, m.board.Issues)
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
	m.read, m.seen = map[string]domain.Change{}, seen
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

// How long the details must show an unread issue before it counts as read, so
// moving past issues does not mark them.
const readDelay = time.Second

type dwellMsg struct{ seq int }

// Runs after every message: starts the wait when the details come to show an
// unread issue, and drops it when they no longer do. nil when nothing starts.
func (m *Model) dwell() tea.Cmd {
	waiting := ""
	if _, unread := m.changed[m.shownKey]; unread && m.detailOpen && m.dialog.kind == dialogNone && !m.showKeys && m.shownKey != m.keepUnread {
		waiting = m.shownKey
	}
	if waiting == m.dwellKey {
		return nil
	}
	m.dwellKey = waiting
	m.dwellSeq++
	if waiting == "" {
		return nil
	}
	seq := m.dwellSeq
	return tea.Tick(readDelay, func(time.Time) tea.Msg { return dwellMsg{seq: seq} })
}

// The details keep saying what changed.
func (m *Model) markShownRead() {
	m.keepUnread = ""
	is, ok := m.issueByKey(m.shownKey)
	if _, unread := m.changed[m.shownKey]; !ok || !unread {
		return
	}
	m.markSeen(is)
}

func (m *Model) markSeen(is domain.Issue) {
	m.noteRead(is.Key)
	delete(m.changed, is.Key)
	m.historyErr(m.opts.History.MarkSeen(is))
}

// The first change noted wins: after "status changes only" it is the full one.
func (m *Model) noteRead(issueKey string) {
	if _, ok := m.read[issueKey]; !ok {
		m.read[issueKey] = m.changed[issueKey]
	}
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

// Only what was marked read since the last load can go back to unread. In the
// digest a read issue stays listed until the next load.
func (m *Model) toggleRead() {
	is, ok := m.selected()
	if !ok {
		return
	}
	if _, unread := m.changed[is.Key]; !unread {
		m.markUnread(is.Key)
		return
	}
	m.markSeen(is)
	m.status = "marked " + is.Key + " read"
}

func (m *Model) markUnread(issueKey string) {
	change, wasRead := m.read[issueKey]
	if !wasRead {
		m.status = issueKey + " has nothing unread"
		return
	}
	m.changed[issueKey] = change
	delete(m.read, issueKey)
	m.keepUnread = issueKey
	m.status = "marked " + issueKey + " unread"
	m.historyErr(m.opts.History.MarkUnread(issueKey, m.seen[issueKey]))
}

// Local only: Jira never hears of it. A newer comment that asks me something
// brings the ! back (ADR 0022).
func (m *Model) toggleHandled() {
	is, ok := m.selected()
	if !ok {
		return
	}
	a := m.attn[is.Key]
	if !a.Needed && !a.Handled {
		m.status = is.Key + " does not wait on you"
		return
	}
	m.status = "marked " + is.Key + " handled"
	if a.Handled {
		m.status = is.Key + " waits on you again"
	}
	if m.handled == nil {
		m.handled = map[string]time.Time{}
	}
	// AskAt is zero on a handled issue, which removes the mark.
	m.handled[is.Key] = a.AskAt
	m.historyErr(m.opts.History.SetHandled(is.Key, a.AskAt))
	m.assess()

	at := m.list.cursor
	m.rebuild()
	if now, ok := m.selected(); !ok || now.Key != is.Key {
		// "Needs me" just dropped the row: stay in place, on the next one.
		m.list.cursor = at
		m.list.clamp()
	}
	if m.detailOpen {
		m.showDetail(m.detailKey() != m.shownKey)
	}
}

func (m *Model) markAllRead() {
	var seen []domain.Issue
	for _, is := range m.visibleIssues() {
		if _, ok := m.changed[is.Key]; ok {
			seen = append(seen, is)
			m.noteRead(is.Key)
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
		m.noteRead(is.Key)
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
