package ui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/LiquidMonkey/jiraffe/internal/domain"
)

// Handled by Root, which sets the terminal's clipboard (OSC 52).
type copyMsg struct{ text string }

type copyItem struct{ key, name, text string }

// The popup keys are fixed, as in the edit menu.
func (m Model) copyItems(is domain.Issue) []copyItem {
	items := []copyItem{{"y", "key", is.Key}}
	if m.opts.IssueURL != nil {
		items = append(items, copyItem{"u", "URL", m.opts.IssueURL(is.Key)})
	}
	items = append(items, copyItem{"b", "branch", domain.KeyBranch(is, m.now())})
	if branch := domain.NameBranch(is, m.now()); branch != "" {
		items = append(items, copyItem{"B", "branch", branch})
	}
	return items
}

func (m Model) openCopy() (tea.Model, tea.Cmd) {
	is, ok := m.selected()
	if !ok {
		return m, nil
	}
	m.dialog = dialog{kind: dialogCopy, key: is.Key}
	return m, nil
}

func (m Model) handleCopyMenu(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	is, ok := m.issueByKey(m.dialog.key)
	if isCancel(msg.String()) || !ok {
		m.dialog = dialog{}
		return m, nil
	}
	for _, c := range m.copyItems(is) {
		if msg.String() != c.key {
			continue
		}
		m.dialog = dialog{}
		m.status = "copied " + c.text
		return m, func() tea.Msg { return copyMsg{text: c.text} }
	}
	return m, nil
}
