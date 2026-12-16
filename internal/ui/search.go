package ui

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/LiquidMonkey/jiraffe/internal/domain"
)

// handleSearchKey edits the search text; the list filters as you type.
// enter keeps the filter, esc clears it, ctrl+c still quits.
func (m Model) handleSearchKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit
	case "esc":
		m.query = ""
		fallthrough
	case "enter":
		m.searching = false
		m.search.Blur()
		m.layout()
		m.rebuild()
		m.syncDetail()
		return m, nil
	}
	var cmd tea.Cmd
	m.search, cmd = m.search.Update(msg)
	m.query = strings.TrimSpace(m.search.Value())
	m.rebuild()
	m.syncDetail()
	return m, cmd
}

// matchesQuery reports whether an issue contains every word of the query in
// its key, summary, status, assignee or parent, ignoring case.
func matchesQuery(is domain.Issue, query string) bool {
	hay := strings.ToLower(strings.Join([]string{is.Key, is.Summary, is.Status, is.Assignee, is.Parent, is.Epic}, " "))
	for _, word := range strings.Fields(strings.ToLower(query)) {
		if !strings.Contains(hay, word) {
			return false
		}
	}
	return true
}
