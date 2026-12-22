package ui

import (
	"cmp"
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

type Board struct {
	Name string
	// Empty on kanban boards.
	Sprint string
	// 0 when the whole board is shown.
	SprintID int
	// False for a future sprint, which Jira lists under the backlog.
	SprintStarted bool
	// Planned end; zero when Jira gave none.
	SprintEnd time.Time
	Columns   []domain.Column
	Issues    []domain.Issue
	// Jira has more issues than were fetched.
	More bool
	// Me is my Jira accountId. Me and StaleDays feed the attention signals.
	Me        string
	StaleDays int
}

type Options struct {
	// nil disables the o key.
	Open func(issueKey string) error
	// nil disables the 1-9 keys.
	OpenAttachment func(a domain.Attachment) error
	NerdFont       bool
	// nil hides "assign to me" in the edit menu.
	Assign func(issueKey, accountID string) error
	// Transitions and Transition must both be set for "change status" in the edit
	// menu.
	Transitions func(issueKey string) ([]domain.Transition, error)
	Transition  func(issueKey, transitionID string) error
	// Browser URL of an issue; nil hides it from the copy menu.
	IssueURL func(issueKey string) string
	// nil keeps no local state.
	History History
	// Enables the b key (back to the board list). Set by Root.
	Back bool
	// "" means LayoutAuto.
	Layout string
	// Start grouping, unless the board's History remembers another.
	GroupBy domain.GroupBy
	// Resolved by keymap.Resolve; nil means the default keys.
	Keys keymap.Map
	// Popup after a refresh that lists what changed since the previous load.
	RefreshSummary bool
	// Says how to fix a failed board load (rejected token, failing
	// token_command); "" adds nothing.
	LoadHint func(error) string
}

// Handled by Root: shows the board list again.
type backMsg struct{}

// Implemented by internal/store.
type History interface {
	Opened(boardName string) error
	// Whether change markers are on.
	Tracking() bool
	// Returns when I last saw each issue and its snapshot then (see domain.Diff).
	// Records new issues as seen; returns only those new since an earlier look,
	// with Snapshot.New. sprintID is Board.SprintID.
	Seen(sprintID int, issues []domain.Issue) (map[string]domain.Seen, error)
	MarkSeen(issues ...domain.Issue) error
	// was is what Seen returned before the issue was marked read.
	MarkUnread(issueKey string, was domain.Seen) error
	// Issue key to the comment time I marked handled, for domain.Assess. Works
	// without Tracking.
	Handled() (map[string]time.Time, error)
	// comment is Attention.AskAt; zero removes the mark.
	SetHandled(issueKey string, comment time.Time) error
	// Records only the current status as seen.
	MarkStatusSeen(issues ...domain.Issue) error
	// groupBy is a domain.GroupBy name, view is all, open or digest; ok is false
	// when none is remembered.
	LastView() (groupBy, view string, ok bool)
	SaveView(groupBy, view string) error
}

// Injected so the UI never imports the Jira client and tests can supply canned
// data.
type Source interface {
	// Open issues only unless includeDone.
	Board(ctx context.Context, includeDone bool) (Board, error)
	// The next Board call renews what a source keeps between loads (sprint,
	// columns).
	Refetch()
	// The issue was changed just now, so later loads must not show it from a
	// search index that lags behind.
	Wrote(issueID string)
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
		seq  int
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
	splitMinWidth = 110
	// Shorter, narrow terminals show the details full-screen.
	portraitMinHeight = 34
	// Percent of the width in split mode.
	listShare = 50
)

type Model struct {
	boardID int
	source  Source
	opts    Options
	now     func() time.Time

	// One-off message for the title line, e.g. "opened X".
	status string
	// changed holds only issues with a change since I last saw them. read has
	// the changes marked read since the last load: the details still show them,
	// and with seen they can be marked unread again.
	changed map[string]domain.Change
	read    map[string]domain.Change
	seen    map[string]domain.Seen
	// The unread issue the details show, marked read when dwellMsg arrives with
	// the current dwellSeq. "" when nothing is waiting.
	dwellKey string
	dwellSeq int
	// Marked unread while its details are open: not marked read again until the
	// details show another issue.
	keepUnread string
	// Issues I just changed through e; marked seen after the reload so my own
	// change is not flagged.
	wrote map[string]bool
	// Set once the board is in the recent list.
	opened bool

	// Zero value means no popup.
	dialog dialog
	// Tells the current status picker's answer from an earlier one.
	transitionSeq int

	state state
	err   error
	board Board
	// Zero until the first load succeeds: no board to show yet.
	loadedAt time.Time
	// accountId to display name, for mentions.
	names map[string]string

	// loadedAll: the loaded board includes finished issues.
	view      viewMode
	loadedAll bool
	// Digest issues and their rank, fixed on view entry or load (captureDigest).
	digest map[string]int
	// Set while a refresh fetch runs, so its result opens the refresh summary.
	refreshing bool
	neededOnly bool
	groupBy    domain.GroupBy
	attn       map[string]domain.Attention
	handled    map[string]time.Time // as History.Handled returns it
	// Explicit fold toggles per "<grouping>:<group>"; groups without one fold
	// when all their issues are done.
	folded map[string]bool

	// query is the active filter, kept after the input closes.
	searching bool
	search    textinput.Model
	query     string

	width, height int

	detailOpen bool
	focus      pane
	shownKey   string // issue currently rendered in the detail pane
	// zoom (zoomNormal, zoomWide, zoomFull) is kept for the session.
	zoom     int
	showKeys bool

	keys    keyMap
	spinner spinner.Model
	list    listModel
	detail  viewport.Model
}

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
	keys.Handled.SetEnabled(opts.History != nil)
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

func (m Model) Init() tea.Cmd {
	return tea.Batch(m.spinner.Tick, m.fetchBoard())
}

func (m Model) fetchBoard() tea.Cmd {
	includeDone, refetch := m.view.includeDone(), m.refreshing
	// Collected here, told in the command: the source blocks during a load.
	var wrote []string
	for k := range m.wrote {
		if is, ok := m.issueByKey(k); ok {
			wrote = append(wrote, is.ID)
		}
	}
	return func() tea.Msg {
		for _, id := range wrote {
			m.source.Wrote(id)
		}
		if refetch {
			m.source.Refetch()
		}
		b, err := m.source.Board(context.Background(), includeDone)
		if err != nil {
			return loadFailedMsg{err: err}
		}
		return loadedMsg{board: b, includeDone: includeDone}
	}
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	next, cmd := m.handle(msg)
	nm := next.(Model)
	return nm, tea.Batch(cmd, nm.dwell())
}

func (m Model) handle(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.layout()
		return m, nil

	case loadedMsg:
		before, oldSprint := m.board.Issues, m.board.Sprint
		sameScope := m.state == stateLoading && m.loadedAll == msg.includeDone && oldSprint == msg.board.Sprint
		summarize := m.refreshing && sameScope && m.opts.RefreshSummary
		if m.refreshing && oldSprint != msg.board.Sprint && !m.loadedAt.IsZero() {
			m.status = "the board moved on to " + cmp.Or(msg.board.Sprint, "all issues")
		}
		m.refreshing = false
		m.state = stateReady
		m.board = msg.board
		m.loadedAt = m.now()
		m.names = mentionNames(msg.board)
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
		m.refreshing = false
		if !m.loadedAt.IsZero() {
			return m.keepBoard(msg.err), nil
		}
		m.state = stateFailed
		m.err = msg.err
		return m, nil

	case dwellMsg:
		if msg.seq == m.dwellSeq && m.dwellKey != "" {
			m.markShownRead()
		}
		return m, nil

	case tea.FocusMsg:
		// Back in this terminal, maybe hours later: renew the ages.
		if m.loadedAt.IsZero() {
			return m, nil
		}
		m.assess()
		m.rebuild()
		m.layout()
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
		// Other keys do nothing, so a stray key does not close it.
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
	if m.loadedAt.IsZero() {
		return m, nil
	}
	// The board stays usable during a reload, except for what would start a
	// second one or act on a status that may be out of date.
	if m.state == stateLoading && (key.Matches(msg, m.keys.View) || key.Matches(msg, m.keys.Refresh) || key.Matches(msg, m.keys.Edit)) {
		m.status = "wait for the reload"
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
	case key.Matches(msg, m.keys.Copy):
		return m.openCopy()
	case key.Matches(msg, m.keys.Read):
		m.toggleRead()
		return m, nil
	case key.Matches(msg, m.keys.ReadAll):
		return m.openReadMenu()
	case key.Matches(msg, m.keys.Needed):
		m.neededOnly = !m.neededOnly
		m.rebuild()
		m.syncDetail()
		return m, nil
	case key.Matches(msg, m.keys.Handled):
		m.toggleHandled()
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

// J/K: with the list focused it scrolls the details; with the details focused
// it moves the list one issue. Without the list on screen the details scroll.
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
		m.markShownRead() // opened on purpose: no need to wait
		return m, nil
	}

	if m.list.update(msg) {
		m.syncDetail()
	}
	return m, nil
}

// The issue is noted before the reload, so my own change is not flagged.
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

// A failed reload leaves the loaded board on screen; the title says why and,
// from its age, how old it is.
func (m Model) keepBoard(err error) Model {
	m.state = stateReady
	msg := "could not reload: " + err.Error()
	if m.status != "" {
		msg = m.status + ", but " + msg // e.g. an edit that did succeed
	}
	m.status = msg
	// The view that needed finished issues never got them.
	if m.view.includeDone() && !m.loadedAll {
		m.view = viewOpen
		m.saveView()
		m.captureDigest()
		m.rebuild()
		m.syncDetail()
	}
	return m
}

func (m Model) reload() (tea.Model, tea.Cmd) {
	m.state = stateLoading
	return m, tea.Batch(m.spinner.Tick, m.fetchBoard())
}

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

func (m *Model) assess() {
	now := m.now()
	m.attn = make(map[string]domain.Attention, len(m.board.Issues))
	for _, is := range m.board.Issues {
		m.attn[is.Key] = domain.Assess(is, m.board.Me, m.board.StaleDays, m.handled[is.Key], now)
	}
}

func (m *Model) rebuild() {
	groups := domain.GroupIssues(m.visibleIssues(), m.groupBy, m.board.Columns)
	now := m.now()
	m.list.me = m.board.Me
	m.list.changed = m.changed
	m.list.noAssignee = m.groupBy == domain.ByAssignee
	m.list.statusInHeader = m.groupBy == domain.ByColumn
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

// An explicit toggle wins; otherwise groups holding only finished issues start
// folded.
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

// The cursor stays on current's header.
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

// n is 0-based.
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

func (m Model) issueByKey(issueKey string) (domain.Issue, bool) {
	for _, is := range m.board.Issues {
		if is.Key == issueKey {
			return is, true
		}
	}
	return domain.Issue{}, false
}

func (m Model) selected() (domain.Issue, bool) {
	return m.list.selectedIssue()
}
