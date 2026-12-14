package ui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// layout sizes every component to the terminal and current mode.
func (m *Model) layout() {
	m.keys.Close.SetEnabled(m.detailOpen)
	m.keys.Switch.SetEnabled(m.split())
	m.keys.Open.SetEnabled(!m.detailOpen || m.focus == paneList)
	m.help.SetWidth(m.width)
	m.search.SetWidth(max(10, m.width-2))

	helpLines := lipgloss.Height(m.footer())
	bodyHeight := max(1, m.height-chromeHeight-helpLines+1)

	listWidth := m.width
	detailWidth := m.width
	if m.split() {
		listWidth = m.width * listShare / 100
		// The border and its padding take two columns.
		detailWidth = m.width - listWidth - 2
	}

	m.list.setSize(listWidth, bodyHeight)
	m.list.focused = m.focus == paneList

	m.detail.SetWidth(detailWidth)
	m.detail.SetHeight(bodyHeight)
	if m.detailOpen {
		// Width changed, so the text must be re-wrapped.
		m.renderDetail(false)
	}
}

// View renders the whole screen.
func (m Model) View() tea.View {
	v := tea.NewView(m.content())
	v.AltScreen = true
	v.WindowTitle = "jiraffe · " + m.boardName()
	return v
}

func (m Model) boardName() string {
	if m.board.Name != "" {
		return m.board.Name
	}
	return fmt.Sprintf("board %d", m.boardID)
}

func (m Model) content() string {
	switch m.state {
	case stateLoading:
		return fmt.Sprintf("%s\n\n%s loading issues…\n", titleStyle.Render("jiraffe · "+m.boardName()), m.spinner.View())
	case stateFailed:
		return fmt.Sprintf("%s\n\nCould not load the board:\n%v\n\nPress q to quit.\n", titleStyle.Render("jiraffe · "+m.boardName()), m.err)
	}
	return fmt.Sprintf("%s\n\n%s\n%s", m.title(), m.body(), m.footer())
}

// footer is the search input while searching, else the key help.
func (m Model) footer() string {
	if m.searching {
		return m.search.View()
	}
	return m.help.View(m.keys)
}

// title is the top line: board, sprint, view, grouping and counts.
func (m Model) title() string {
	parts := []string{titleStyle.Render("jiraffe · " + m.boardName())}
	if m.board.Sprint != "" {
		parts = append(parts, m.board.Sprint)
	}
	view := "digest"
	if m.showAll {
		view = "all cards"
	}
	if m.neededOnly {
		view += " (needs me)"
	}
	parts = append(parts, view, "by "+m.groupBy.String())
	if m.query != "" {
		parts = append(parts, fmt.Sprintf("filter %q", m.query))
	}

	n := len(m.visibleIssues())
	count := fmt.Sprintf("%d issues", n)
	if m.board.Total > len(m.board.Issues) {
		count = fmt.Sprintf("%d of %d issues", n, m.board.Total)
	}
	parts = append(parts, count)
	if m.confirmAssign != "" {
		parts = append(parts, statusStyle.Render(fmt.Sprintf("assign %s to you? y/n", m.confirmAssign)))
	}
	if m.status != "" {
		parts = append(parts, statusStyle.Render(m.status))
	}
	return fit(strings.Join(parts, " · "), m.width)
}

func (m Model) body() string {
	switch {
	case m.split():
		return lipgloss.JoinHorizontal(lipgloss.Top, m.list.view(), borderStyle.Render(m.detail.View()))
	case m.detailOpen:
		return m.detail.View()
	}
	return m.list.view()
}
