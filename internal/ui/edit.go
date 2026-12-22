package ui

import (
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/LiquidMonkey/jiraffe/internal/domain"
)

// Every Jira write sits behind the e menu and a confirmation (ADR 0003, 0017).
// Popups close the lazygit way: esc cancels (n too in a confirmation), quit
// still quits, other keys do nothing (ADR 0010).

func isCancel(k string) bool { return k == "esc" }

// The two buttons of a confirmation; the zero value has the accept button focused.
type confirm struct {
	onCancel bool
}

// decided is false while the question stays open.
func (c *confirm) answer(k string) (yes, decided bool) {
	switch k {
	case "y":
		return true, true
	case "n", "esc":
		return false, true
	case "enter", "space":
		return !c.onCancel, true
	case "tab", "shift+tab":
		c.onCancel = !c.onCancel
	case "left", "h":
		c.onCancel = false
	case "right", "l":
		c.onCancel = true
	}
	return false, false
}

type dialogKind int

const (
	dialogNone dialogKind = iota
	dialogEdit
	dialogAssign
	dialogStatus
	// Writes nothing to Jira.
	dialogGroup
	// Writes nothing to Jira.
	dialogRead
	dialogRefresh
	// Writes nothing to Jira.
	dialogCopy
)

type groupItem struct {
	key key.Binding
	by  domain.GroupBy
}

func (m Model) groupMenu() []groupItem {
	return []groupItem{
		{m.keys.ByColumn, domain.ByColumn},
		{m.keys.ByParent, domain.ByParent},
		{m.keys.ByEpic, domain.ByEpic},
		{m.keys.ByAssignee, domain.ByAssignee},
	}
}

// The issue is kept by key, so a reload under the popup does not change
// which issue it acts on.
type dialog struct {
	kind dialogKind
	key  string
	// Status picker: cursor is noChoice until the user selects one.
	transitions []domain.Transition
	cursor      int
	loading     bool // the transitions are still on their way
	confirm     confirm
	// Accept was pressed with nothing selected: the picker points at the list.
	// Only shown while nothing is selected.
	needChoice bool
	// The refresh summary's list; cursor selects in it too.
	refresh []refreshItem
	// Wide popup preview offset; moving the cursor resets it.
	scroll int
}

// No status is selected when the picker opens, so a stray accept key writes nothing.
const noChoice = -1

func (d dialog) chosen() (domain.Transition, bool) {
	if d.cursor < 0 || d.cursor >= len(d.transitions) {
		return domain.Transition{}, false
	}
	return d.transitions[d.cursor], true
}

func (o Options) canAssign() bool { return o.Assign != nil }

func (o Options) canTransition() bool { return o.Transitions != nil && o.Transition != nil }

func (m Model) openEdit() (tea.Model, tea.Cmd) {
	is, ok := m.selected()
	if !ok {
		return m, nil
	}
	m.dialog = dialog{kind: dialogEdit, key: is.Key}
	return m, nil
}

func (m Model) handleDialogKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch m.dialog.kind {
	case dialogEdit:
		return m.handleEditMenu(msg)
	case dialogAssign:
		return m.handleConfirmAssign(msg)
	case dialogStatus:
		return m.handlePickStatus(msg)
	case dialogGroup:
		return m.handleGroupMenu(msg)
	case dialogRead:
		return m.handleReadMenu(msg)
	case dialogRefresh:
		return m.handleRefreshSummary(msg)
	case dialogCopy:
		return m.handleCopyMenu(msg)
	}
	m.dialog = dialog{}
	return m, nil
}

func (m Model) handleEditMenu(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	issueKey := m.dialog.key
	switch {
	case isCancel(msg.String()):
		m.dialog = dialog{}
	case msg.String() == "a" && m.opts.canAssign():
		m.dialog = dialog{}
		return m.askAssign(issueKey)
	case msg.String() == "s" && m.opts.canTransition():
		m.dialog = dialog{}
		return m.askTransitions(issueKey)
	}
	return m, nil
}

func (m Model) handleGroupMenu(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if isCancel(msg.String()) {
		m.dialog = dialog{}
		return m, nil
	}
	for _, g := range m.groupMenu() {
		if !key.Matches(msg, g.key) {
			continue
		}
		m.dialog = dialog{}
		m.groupBy = g.by
		m.saveView()
		m.rebuild()
		m.syncDetail()
		return m, nil
	}
	return m, nil
}

// Nothing is sent to Jira until the user accepts.
func (m Model) askAssign(issueKey string) (tea.Model, tea.Cmd) {
	is, ok := m.issueByKey(issueKey)
	if !ok {
		return m, nil
	}
	if m.board.Me == "" {
		m.status = "your Jira account is unknown, cannot assign"
		return m, nil
	}
	if is.AssigneeID == m.board.Me {
		m.status = is.Key + " is already yours"
		return m, nil
	}
	m.dialog = dialog{kind: dialogAssign, key: is.Key}
	return m, nil
}

func (m Model) handleConfirmAssign(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	yes, decided := m.dialog.confirm.answer(msg.String())
	if !decided {
		return m, nil
	}
	issueKey := m.dialog.key
	m.dialog = dialog{}
	if !yes {
		m.status = "not assigned"
		return m, nil
	}
	assign, me := m.opts.Assign, m.board.Me
	m.status = "assigning " + issueKey + "…"
	return m, func() tea.Msg { return assignedMsg{key: issueKey, err: assign(issueKey, me)} }
}

// The picker opens at once and waits for the list: with no popup open, keys
// typed ahead would act on the board.
func (m Model) askTransitions(issueKey string) (tea.Model, tea.Cmd) {
	list := m.opts.Transitions
	m.transitionSeq++
	seq := m.transitionSeq
	m.dialog = dialog{kind: dialogStatus, key: issueKey, cursor: noChoice, loading: true}
	return m, func() tea.Msg {
		ts, err := list(issueKey)
		return transitionsMsg{seq: seq, key: issueKey, list: ts, err: err}
	}
}

// Transitions to the issue's current status are left out.
func (m Model) gotTransitions(msg transitionsMsg) (tea.Model, tea.Cmd) {
	// Cancelled meanwhile, or an answer to an earlier picker: drop it.
	if msg.seq != m.transitionSeq || m.dialog.kind != dialogStatus || !m.dialog.loading {
		return m, nil
	}
	if msg.err != nil {
		m.dialog = dialog{}
		m.status = "could not load statuses for " + msg.key + ": " + msg.err.Error()
		return m, nil
	}
	is, ok := m.issueByKey(msg.key)
	// The board is reloading, so the issue's current status is unknown.
	if !ok || m.state != stateReady {
		m.dialog = dialog{}
		return m, nil
	}
	var ts []domain.Transition
	for _, t := range msg.list {
		if t.ToID != "" && t.ToID == is.StatusID {
			continue
		}
		ts = append(ts, t)
	}
	if len(ts) == 0 {
		m.dialog = dialog{}
		m.status = msg.key + " has no other status to move to"
		return m, nil
	}
	m.dialog.loading, m.dialog.transitions = false, ts
	return m, nil
}

// Choosing only selects; accepting is a separate key, so no single key both
// picks a status and writes it (ADR 0017).
func (m Model) handlePickStatus(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	d := &m.dialog
	k := msg.String()
	if d.loading {
		if k == "n" || isCancel(k) {
			m.dialog = dialog{}
			m.status = "status not changed"
		}
		return m, nil
	}
	switch {
	case k == "up" || k == "k":
		d.cursor = max(0, d.cursor-1)
		return m, nil
	case k == "down" || k == "j":
		d.cursor = min(len(d.transitions)-1, d.cursor+1)
		return m, nil
	case len(k) == 1 && k >= "1" && k <= "9":
		if i := int(k[0] - '1'); i < len(d.transitions) {
			d.cursor = i
		}
		return m, nil
	}
	yes, decided := d.confirm.answer(k)
	if !decided {
		return m, nil
	}
	if !yes {
		m.dialog = dialog{}
		m.status = "status not changed"
		return m, nil
	}
	t, ok := d.chosen()
	if !ok {
		d.needChoice = true
		return m, nil
	}
	issueKey, run := d.key, m.opts.Transition
	m.dialog = dialog{}
	m.status = "moving " + issueKey + " to " + t.To + "…"
	return m, func() tea.Msg {
		return transitionedMsg{key: issueKey, to: t.To, err: run(issueKey, t.ID)}
	}
}

// Adds the transition's own name when it says something else ("Reject", to "Closed").
func transitionLabel(t domain.Transition) (name, to string) {
	if t.Name == "" || strings.EqualFold(t.Name, t.To) {
		return "", t.To
	}
	return t.Name, t.To
}
