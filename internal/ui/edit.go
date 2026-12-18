package ui

import (
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/LiquidMonkey/jiraffe/internal/domain"
)

// Every change jiraffe writes to Jira sits behind the e key (see
// docs/adr/0003-edit-menu-and-status-transitions.md). e opens the edit
// menu; a write only goes out after a y/n confirmation.
//
// Popups close the lazygit way: esc cancels (n too in a y/n), quit still
// quits, and other keys do nothing (docs/adr/0010-popups-cancel-with-esc.md).

// isCancel reports a key that closes a popup without acting.
func isCancel(k string) bool { return k == "esc" }

// answer reads a key in a y/n confirmation: yes for y, decided for y, n
// or esc. Any other key leaves the question open.
func answer(k string) (yes, decided bool) {
	switch {
	case k == "y":
		return true, true
	case k == "n" || isCancel(k):
		return false, true
	}
	return false, false
}

type dialogKind int

const (
	dialogNone dialogKind = iota
	// dialogEdit is the edit menu: a assign to me, s change status.
	dialogEdit
	// dialogAssign asks y/n before assigning the issue to me.
	dialogAssign
	// dialogStatus lists the issue's transitions to pick one.
	dialogStatus
	// dialogTransition asks y/n before running the picked transition.
	dialogTransition
	// dialogGroup is the group-by menu. It writes nothing to Jira.
	dialogGroup
	// dialogRead marks status changes or everything read. It writes
	// nothing to Jira.
	dialogRead
	// dialogRefresh lists what changed with the last refresh (R).
	dialogRefresh
)

// groupItem is one item of the group-by menu.
type groupItem struct {
	key key.Binding
	by  domain.GroupBy
}

// groupMenu lists the group-by menu's items, in menu order.
func (m Model) groupMenu() []groupItem {
	return []groupItem{
		{m.keys.ByColumn, domain.ByColumn},
		{m.keys.ByParent, domain.ByParent},
		{m.keys.ByEpic, domain.ByEpic},
		{m.keys.ByAssignee, domain.ByAssignee},
	}
}

// dialog is the popup state. The issue is kept by key, so a reload under
// the popup does not change which issue it acts on.
type dialog struct {
	kind dialogKind
	key  string
	// transitions and cursor are the status picker's list and selection;
	// picked is the transition waiting for its y/n.
	transitions []domain.Transition
	cursor      int
	picked      domain.Transition
	// refresh is the refresh summary's list; cursor selects in it too.
	refresh []refreshItem
	// scroll is how far a wide popup's preview is scrolled; moving the
	// cursor resets it.
	scroll int
}

func (o Options) canAssign() bool { return o.Assign != nil }

func (o Options) canTransition() bool { return o.Transitions != nil && o.Transition != nil }

// openEdit opens the edit menu for the selected issue.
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
	case dialogTransition:
		return m.handleConfirmTransition(msg)
	case dialogGroup:
		return m.handleGroupMenu(msg)
	case dialogRead:
		return m.handleReadMenu(msg)
	case dialogRefresh:
		return m.handleRefreshSummary(msg)
	}
	m.dialog = dialog{}
	return m, nil
}

// handleEditMenu runs the chosen menu item; esc closes the menu.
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

// handleGroupMenu regroups by the chosen item; esc closes the menu.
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

// askAssign opens the y/n confirmation for assigning an issue to me.
// Nothing is sent to Jira until the user presses y.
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

// handleConfirmAssign takes the answer to the assign confirmation: y
// assigns, n or esc cancels, other keys do nothing.
func (m Model) handleConfirmAssign(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	yes, decided := answer(msg.String())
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

// askTransitions fetches the transitions Jira allows for the issue now;
// the picker opens when they arrive (gotTransitions).
func (m Model) askTransitions(issueKey string) (tea.Model, tea.Cmd) {
	list := m.opts.Transitions
	m.status = "loading statuses for " + issueKey + "…"
	return m, func() tea.Msg {
		ts, err := list(issueKey)
		return transitionsMsg{key: issueKey, list: ts, err: err}
	}
}

// gotTransitions opens the status picker, without the transitions that
// lead to the status the issue is already in.
func (m Model) gotTransitions(msg transitionsMsg) (tea.Model, tea.Cmd) {
	if msg.err != nil {
		m.status = "could not load statuses for " + msg.key + ": " + msg.err.Error()
		return m, nil
	}
	is, ok := m.issueByKey(msg.key)
	// The board was reloaded or another popup opened meanwhile: drop it.
	if !ok || m.state != stateReady || m.dialog.kind != dialogNone {
		m.status = ""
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
		m.status = msg.key + " has no other status to move to"
		return m, nil
	}
	m.status = ""
	m.dialog = dialog{kind: dialogStatus, key: msg.key, transitions: ts}
	return m, nil
}

// handlePickStatus moves through the picker; enter or a number picks a
// transition and asks y/n, esc cancels. Other keys do nothing.
func (m Model) handlePickStatus(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	d := &m.dialog
	k := msg.String()
	switch {
	case isCancel(k):
		m.dialog = dialog{}
		m.status = "status not changed"
	case k == "up" || k == "k":
		d.cursor = max(0, d.cursor-1)
	case k == "down" || k == "j":
		d.cursor = min(len(d.transitions)-1, d.cursor+1)
	case k == "enter":
		d.picked = d.transitions[d.cursor]
		d.kind = dialogTransition
	case len(k) == 1 && k >= "1" && k <= "9" && int(k[0]-'1') < len(d.transitions):
		d.cursor = int(k[0] - '1')
		d.picked = d.transitions[d.cursor]
		d.kind = dialogTransition
	}
	return m, nil
}

// handleConfirmTransition takes the answer to the status confirmation: y
// runs the transition, n or esc cancels, other keys do nothing.
func (m Model) handleConfirmTransition(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	yes, decided := answer(msg.String())
	if !decided {
		return m, nil
	}
	issueKey, t := m.dialog.key, m.dialog.picked
	m.dialog = dialog{}
	if !yes {
		m.status = "status not changed"
		return m, nil
	}
	run := m.opts.Transition
	m.status = "moving " + issueKey + " to " + t.To + "…"
	return m, func() tea.Msg {
		return transitionedMsg{key: issueKey, to: t.To, err: run(issueKey, t.ID)}
	}
}

// transitionLabel names a transition by the status it leads to, plus its
// own name when that says something else ("Reject", to "Closed").
func transitionLabel(t domain.Transition) (name, to string) {
	if t.Name == "" || strings.EqualFold(t.Name, t.To) {
		return "", t.To
	}
	return t.Name, t.To
}
