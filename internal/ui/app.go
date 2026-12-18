// Package ui is jiraffe's Bubble Tea interface.
package ui

import (
	"context"
	"fmt"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/spinner"
	"charm.land/bubbles/v2/textinput"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"

	"github.com/LiquidMonkey/jiraffe/internal/domain"
	"github.com/LiquidMonkey/jiraffe/internal/keymap"
)

// Board is what the UI needs from a fetch.
type Board struct {
	Name string
	// Sprint is the shown sprint's name on scrum boards, else empty.
	Sprint string
	// SprintStarted is false for a future sprint, which Jira lists under
	// the backlog.
	SprintStarted bool
	Columns       []domain.Column
	Issues        []domain.Issue
	// Total is the number of issues in scope; larger than len(Issues) when
	// not every page was fetched.
	Total int
	// Me is my Jira accountId; StaleDays the stale threshold. Both feed the
	// attention signals.
	Me        string
	StaleDays int
}

// Options are optional capabilities supplied by the caller.
type Options struct {
	// Open opens an issue in the browser; nil disables the o key.
	Open func(issueKey string) error
	// OpenAttachment opens an attachment in the browser; nil disables the
	// 1-9 keys.
	OpenAttachment func(a domain.Attachment) error
	// NerdFont draws Nerd Font glyphs instead of plain Unicode ones.
	NerdFont bool
	// Assign sets an issue's assignee in Jira; nil hides "assign to me" in
	// the edit menu.
	Assign func(issueKey, accountID string) error
	// Transitions lists an issue's allowed transitions and Transition runs
	// one; both must be set for "change status" in the edit menu.
	Transitions func(issueKey string) ([]domain.Transition, error)
	Transition  func(issueKey, transitionID string) error
	// History is the board's local memory (recent list, seen times); nil
	// keeps nothing.
	History History
	// Back enables the b key, which returns to the board list. Set by
	// the Root model.
	Back bool
	// Layout is the layout setting: LayoutAuto (also for ""), LayoutSplit,
	// LayoutPortrait or LayoutSingle.
	Layout string
	// GroupBy is the grouping a board starts in, unless its History
	// remembers another.
	GroupBy domain.GroupBy
	// Keys holds the keybinding setting, resolved (keymap.Resolve); nil
	// means the default keys.
	Keys keymap.Map
	// RefreshSummary opens a popup after r that lists what changed since
	// the previous load.
	RefreshSummary bool
	// LoadHint, when set, says how to fix a failed board load (a rejected
	// token, a failing token_command); "" adds nothing.
	LoadHint func(error) string
}

// backMsg asks the Root model to show the board list again.
type backMsg struct{}

// History is what the UI needs from the local state (internal/store).
type History interface {
	// Opened records the board for the recent list.
	Opened(boardName string) error
	// Tracking reports whether change markers are on.
	Tracking() bool
	// Seen returns when I last saw each issue and what it looked like
	// then (domain.Diff tells what changed), and records new issues as
	// seen without returning them.
	Seen(issues []domain.Issue) (map[string]domain.Seen, error)
	// MarkSeen records the issues as seen as they are now.
	MarkSeen(issues ...domain.Issue) error
	// MarkStatusSeen records only the issues' current status as seen.
	MarkStatusSeen(issues ...domain.Issue) error
	// LastView returns the grouping (domain.GroupBy name) and view (all,
	// open or digest) last used on the board; ok is false when none is
	// remembered.
	LastView() (groupBy, view string, ok bool)
	// SaveView remembers the grouping and view.
	SaveView(groupBy, view string) error
}

// Source supplies Jira data. Injected so the UI never imports the Jira
// client and tests can supply canned data.
type Source interface {
	// Board fetches the board's issues: open ones only unless includeDone.
	Board(ctx context.Context, includeDone bool) (Board, error)
}

type state int

const (
	stateLoading state = iota
	stateReady
	stateFailed
)

type pane int

const (
	paneList pane = iota
	paneDetail
)

// Messages produced by commands.
type (
	loadedMsg struct {
		board       Board
		includeDone bool
	}
	loadFailedMsg struct{ err error }
	openedMsg     struct {
		key string // what was opened: an issue key or a filename
		err error
	}
	assignedMsg struct {
		key string
		err error
	}
	transitionsMsg struct {
		key  string
		list []domain.Transition
		err  error
	}
	transitionedMsg struct {
		key, to string
		err     error
	}
)

const (
	// splitMinWidth is the narrowest terminal that shows list and detail
	// side by side.
	splitMinWidth = 110
	// portraitMinHeight is the shortest terminal that shows the details
	// below the list; shorter, narrow terminals show them full-screen.
	portraitMinHeight = 34
	// listShare is the list's share of the width in split mode, in percent.
	listShare = 50
)

// Model is the Bubble Tea model for one board; Root switches between it
// and the start screen.
type Model struct {
	boardID int
	source  Source
	opts    Options
	now     func() time.Time

	// status is a one-off message for the title line, e.g. "opened X".
	status string
	// changed holds what changed on each issue since I last saw it, only
	// issues with a change; justSeen is the change the detail pane cleared,
	// still shown there while the issue stays on screen.
	changed  map[string]domain.Change
	justSeen *seenChange
	// wrote holds issues I just changed through e; after the reload they
	// are marked seen, so my own change is not flagged.
	wrote map[string]bool
	// opened is set once the board is recorded in the recent list.
	opened bool

	// dialog is the open popup (edit menu, status picker, confirmation);
	// its zero value means none.
	dialog dialog

	state state
	err   error
	board Board

	// view is the shown view (all, open, digest); loadedAll records whether
	// the loaded board includes finished issues.
	view      viewMode
	loadedAll bool
	// digest holds the digest view's issues and their rank, fixed when
	// the view is entered or the board loads (captureDigest).
	digest map[string]int
	// refreshing is set while a fetch started by r runs, so its result
	// opens the refresh summary.
	refreshing bool
	// neededOnly hides issues that are not waiting on me.
	neededOnly bool
	groupBy    domain.GroupBy
	// attn holds each loaded issue's attention signals, by key.
	attn map[string]domain.Attention
	// folded holds explicit fold toggles per "<grouping>:<group>"; groups
	// without an entry use the default (fold when all issues are done).
	folded map[string]bool

	// searching is true while the search input has focus; query is the
	// active text filter (kept after the input closes).
	searching bool
	search    textinput.Model
	query     string

	width, height int

	detailOpen bool
	focus      pane
	shownKey   string // issue currently rendered in the detail pane
	// zoom is the details' zoom level (zoomNormal, zoomWide, zoomFull),
	// kept for the session; showKeys shows the keys overlay.
	zoom     int
	showKeys bool

	keys    keyMap
	spinner spinner.Model
	list    listModel
	detail  viewport.Model
}

// New returns the model for one board.
func New(boardID int, source Source, opts Options) Model {
	list := newList(opts.Keys)
	search := textinput.New()
	search.Prompt = "/"
	search.Placeholder = "filter by key, summary, assignee, parent"
	keys := newKeyMap(list.keys, opts.Keys)
	keys.OpenBrowser.SetEnabled(opts.Open != nil)
	keys.Attachment.SetEnabled(opts.OpenAttachment != nil)
	keys.Edit.SetEnabled(opts.canAssign() || opts.canTransition())
	tracking := opts.History != nil && opts.History.Tracking()
	keys.Read.SetEnabled(tracking)
	keys.ReadAll.SetEnabled(tracking)
	keys.Back.SetEnabled(opts.Back)
	list.mark = ChangedGlyph.For(opts.NerdFont)
	list.moved = StatusMovedGlyph.For(opts.NerdFont)
	list.nerd = opts.NerdFont
	m := Model{
		boardID: boardID,
		source:  source,
		opts:    opts,
		search:  search,
		now:     time.Now,
		folded:  map[string]bool{},
		attn:    map[string]domain.Attention{},
		keys:    keys,
		spinner: spinner.New(spinner.WithSpinner(spinner.Dot)),
		list:    list,
		groupBy: opts.GroupBy,
		view:    viewOpen,
		detail:  viewport.New(),
	}
	m.restoreView()
	return m
}

// Init starts the spinner and the board fetch in parallel.
func (m Model) Init() tea.Cmd {
	return tea.Batch(m.spinner.Tick, m.fetchBoard())
}

func (m Model) fetchBoard() tea.Cmd {
	includeDone := m.view.includeDone()
	return func() tea.Msg {
		b, err := m.source.Board(context.Background(), includeDone)
		if err != nil {
			return loadFailedMsg{err: err}
		}
		return loadedMsg{board: b, includeDone: includeDone}
	}
}

// Update handles one message.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.layout()
		return m, nil

	case loadedMsg:
		before, sameScope := m.board.Issues, m.state == stateLoading && m.loadedAll == msg.includeDone
		summarize := m.refreshing && sameScope && m.opts.RefreshSummary
		m.refreshing = false
		m.state = stateReady
		m.board = msg.board
		m.loadedAll = msg.includeDone
		m.trackHistory()
		m.assess()
		m.captureDigest()
		m.rebuild()
		if summarize {
			m.showRefreshSummary(before)
		}
		// layout redraws open details in place, so a reload keeps their
		// scroll position.
		m.layout()
		return m, nil

	case loadFailedMsg:
		m.state = stateFailed
		m.err = msg.err
		m.refreshing = false
		return m, nil

	case openedMsg:
		m.status = "opened " + msg.key + " in the browser"
		if msg.err != nil {
			m.status = "could not open the browser: " + msg.err.Error()
		}
		return m, nil

	case assignedMsg:
		return m.afterWrite(msg.key, msg.err, "could not assign "+msg.key, "assigned "+msg.key+" to you")

	case transitionsMsg:
		return m.gotTransitions(msg)

	case transitionedMsg:
		return m.afterWrite(msg.key, msg.err, "could not change the status of "+msg.key, "moved "+msg.key+" to "+msg.to)

	case spinner.TickMsg:
		// Stop ticking once loading ends, so an idle UI uses no CPU.
		if m.state != stateLoading {
			return m, nil
		}
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd

	case tea.KeyPressMsg:
		return m.handleKey(msg)
	}
	return m, nil
}

func (m Model) handleKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	m.status = ""
	if m.searching {
		return m.handleSearchKey(msg)
	}
	// Quit wins over any popup: esc is what closes one. Quitting from a
	// confirmation sends nothing to Jira.
	if key.Matches(msg, m.keys.Quit) {
		return m, tea.Quit
	}
	if m.showKeys {
		// esc or the keys key close the overlay. Other keys do nothing,
		// so a stray key does not close it.
		if isCancel(msg.String()) || key.Matches(msg, m.keys.Help) {
			m.showKeys = false
		}
		return m, nil
	}
	if m.dialog.kind != dialogNone {
		return m.handleDialogKey(msg)
	}
	switch {
	case key.Matches(msg, m.keys.Help):
		m.showKeys = true
		return m, nil
	case key.Matches(msg, m.keys.Back):
		return m, func() tea.Msg { return backMsg{} }
	case m.state == stateFailed && key.Matches(msg, m.keys.Refresh):
		// Try again: a locked password manager may be open by now.
		return m.reload()
	}
	if m.state != stateReady {
		return m, nil
	}

	switch {
	case key.Matches(msg, m.keys.View):
		return m.switchView()
	case key.Matches(msg, m.keys.Refresh):
		m.refreshing = true
		return m.reload()
	case key.Matches(msg, m.keys.Search):
		m.searching = true
		m.search.SetValue(m.query)
		m.layout()
		return m, m.search.Focus()
	case key.Matches(msg, m.keys.ClearSearch) && m.query != "" && !m.detailOpen:
		m.query = ""
		m.rebuild()
		m.syncDetail()
		return m, nil
	case key.Matches(msg, m.keys.OpenBrowser):
		is, ok := m.selected()
		if !ok {
			return m, nil
		}
		open := m.opts.Open
		return m, func() tea.Msg { return openedMsg{key: is.Key, err: open(is.Key)} }
	case key.Matches(msg, m.keys.Attachment):
		return m.openAttachment(int(msg.String()[0] - '1'))
	case key.Matches(msg, m.keys.Edit):
		return m.openEdit()
	case key.Matches(msg, m.keys.Read):
		m.markSelectedRead()
		return m, nil
	case key.Matches(msg, m.keys.ReadAll):
		return m.openReadMenu()
	case key.Matches(msg, m.keys.Needed):
		m.neededOnly = !m.neededOnly
		m.rebuild()
		m.syncDetail()
		return m, nil
	case key.Matches(msg, m.keys.Group):
		m.dialog = dialog{kind: dialogGroup}
		return m, nil
	case key.Matches(msg, m.keys.ScrollDown):
		m.moveOtherPane(1)
		return m, nil
	case key.Matches(msg, m.keys.ScrollUp):
		m.moveOtherPane(-1)
		return m, nil
	case key.Matches(msg, m.keys.Close):
		m.detailOpen = false
		m.focus = paneList
		m.layout()
		return m, nil
	case key.Matches(msg, m.keys.Switch):
		m.focus = 1 - m.focus
		m.layout()
		return m, nil
	case key.Matches(msg, m.keys.Zoom):
		m.zoom++
		m.layout()
		return m, nil
	case key.Matches(msg, m.keys.Unzoom):
		m.zoom--
		m.layout()
		return m, nil
	case key.Matches(msg, m.keys.Next), key.Matches(msg, m.keys.Prev):
		dir := 1
		if key.Matches(msg, m.keys.Prev) {
			dir = -1
		}
		if m.list.moveIssue(dir) {
			m.syncDetail()
		}
		return m, nil
	}

	if m.focus == paneDetail {
		var cmd tea.Cmd
		m.detail, cmd = m.detail.Update(msg)
		return m, cmd
	}
	return m.handleListKey(msg)
}

// moveOtherPane moves the pane without focus by one step (J/K): with the
// list focused it scrolls the details, with the details focused it moves
// the list to the next or previous issue. Without the list on screen the
// details scroll.
func (m *Model) moveOtherPane(dir int) {
	if m.focus == paneDetail && m.arrangement() != arrFull {
		if m.list.moveIssue(dir) {
			m.syncDetail()
		}
		return
	}
	if dir > 0 {
		m.detail.ScrollDown(1)
	} else {
		m.detail.ScrollUp(1)
	}
}

// handleListKey handles a key on the focused list: folding, opening the
// details, and the list's own movement.
func (m Model) handleListKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	r, ok := m.list.current()
	switch {
	case !ok:
		return m, nil
	case key.Matches(msg, m.keys.Fold) || (key.Matches(msg, m.keys.Open) && r.header):
		m.toggleFold(r.group)
		m.syncDetail()
		return m, nil
	case key.Matches(msg, m.keys.FoldAll), key.Matches(msg, m.keys.UnfoldAll):
		m.setAllFolded(key.Matches(msg, m.keys.FoldAll), r.group)
		m.syncDetail()
		return m, nil
	case key.Matches(msg, m.keys.Open):
		m.detailOpen = true
		m.focus = paneDetail
		m.layout() // sizes the pane and renders the selected issue
		m.detail.GotoTop()
		return m, nil
	}

	if m.list.update(msg) {
		m.syncDetail()
	}
	return m, nil
}

// afterWrite reports a write to Jira: on failure fail plus the error, else
// it reloads the board and reports ok. The issue is noted first, so my own
// change is not flagged as changed.
func (m Model) afterWrite(issueKey string, err error, fail, ok string) (tea.Model, tea.Cmd) {
	if err != nil {
		m.status = fail + ": " + err.Error()
		return m, nil
	}
	m.noteWrite(issueKey)
	next, cmd := m.reload()
	nm := next.(Model)
	nm.status = ok
	return nm, cmd
}

// reload fetches the board again for the current view.
func (m Model) reload() (tea.Model, tea.Cmd) {
	m.state = stateLoading
	return m, tea.Batch(m.spinner.Tick, m.fetchBoard())
}

// visibleIssues applies the current view and filter to the loaded board.
func (m Model) visibleIssues() []domain.Issue {
	issues := m.board.Issues
	switch m.view {
	case viewOpen:
		// The open fetch already excludes done issues; filtering again
		// keeps the view right while a board with them is loaded.
		issues = domain.Open(issues)
	case viewDigest:
		issues = m.digestIssues(issues)
	}
	if !m.neededOnly && m.query == "" {
		return issues
	}
	var out []domain.Issue
	for _, is := range issues {
		if m.neededOnly && !m.attn[is.Key].Needed {
			continue
		}
		if m.query != "" && !matchesQuery(is, m.query) {
			continue
		}
		out = append(out, is)
	}
	return out
}

// assess computes the attention signals of every loaded issue.
func (m *Model) assess() {
	now := m.now()
	m.attn = make(map[string]domain.Attention, len(m.board.Issues))
	for _, is := range m.board.Issues {
		m.attn[is.Key] = domain.Assess(is, m.board.Me, m.board.StaleDays, now)
	}
}

// rebuild regroups the visible issues into list rows.
func (m *Model) rebuild() {
	groups := domain.GroupIssues(m.visibleIssues(), m.groupBy, m.board.Columns)
	now := m.now()
	m.list.me = m.board.Me
	m.list.changed = m.changed
	m.list.noAssignee = m.groupBy == domain.ByAssignee
	m.list.empty = "nothing to show"
	if m.view == viewDigest && m.query == "" && !m.neededOnly {
		m.list.empty = "nothing waits on you or changed since you last looked"
	}
	m.list.setRows(buildRows(groups, m.isFolded, func(is domain.Issue) (string, bool) {
		a := m.attn[is.Key]
		return styledSignal(a, is.Checklist, now, m.opts.NerdFont), a.Needed
	}))
}

func (m Model) foldKey(group string) string {
	return m.groupBy.String() + ":" + group
}

// isFolded reports whether a group is folded: an explicit toggle wins,
// otherwise groups holding only finished issues start folded.
func (m Model) isFolded(g domain.Group) bool {
	if f, ok := m.folded[m.foldKey(g.Name)]; ok {
		return f
	}
	for _, is := range g.Issues {
		if is.StatusCategory != domain.CategoryDone {
			return false
		}
	}
	return len(g.Issues) > 0
}

func (m *Model) toggleFold(group string) {
	folded := false
	for _, r := range m.list.rows {
		if r.header && r.group == group {
			folded = r.collapsed
			break
		}
	}
	m.folded[m.foldKey(group)] = !folded
	m.rebuild()
	m.list.cursorToGroup(group)
}

// setAllFolded folds or unfolds every shown group. The cursor stays on
// current's header.
func (m *Model) setAllFolded(fold bool, current string) {
	for _, r := range m.list.rows {
		if !r.header {
			continue
		}
		m.folded[m.foldKey(r.group)] = fold
	}
	m.rebuild()
	m.list.cursorToGroup(current)
}

// openAttachment opens attachment n (0-based) of the selected issue.
func (m Model) openAttachment(n int) (tea.Model, tea.Cmd) {
	is, ok := m.selected()
	if !ok {
		return m, nil
	}
	if n >= len(is.Attachments) {
		m.status = fmt.Sprintf("%s has no attachment %d", is.Key, n+1)
		return m, nil
	}
	a := is.Attachments[n]
	open := m.opts.OpenAttachment
	return m, func() tea.Msg { return openedMsg{key: a.Filename, err: open(a)} }
}

// issueByKey finds a loaded issue.
func (m Model) issueByKey(issueKey string) (domain.Issue, bool) {
	for _, is := range m.board.Issues {
		if is.Key == issueKey {
			return is, true
		}
	}
	return domain.Issue{}, false
}

// selected returns the issue under the cursor.
func (m Model) selected() (domain.Issue, bool) {
	return m.list.selectedIssue()
}
