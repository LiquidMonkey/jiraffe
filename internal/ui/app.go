// Package ui is jiraffe's Bubble Tea interface.
package ui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/spinner"
	"charm.land/bubbles/v2/textinput"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/LiquidMonkey/jiraffe/internal/domain"
)

// Board is what the UI needs from a fetch.
type Board struct {
	Name string
	// Sprint is the active sprint's name on scrum boards, else empty.
	Sprint  string
	Columns []domain.Column
	Issues  []domain.Issue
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
}

// Source supplies Jira data. Injected so the UI never imports the Jira
// client and tests can supply canned data.
type Source interface {
	// Board fetches the board's issues: open ones only unless includeDone.
	Board(ctx context.Context, includeDone bool) (Board, error)
	// Comments returns an issue's newest comments, oldest first.
	Comments(ctx context.Context, issueKey string) ([]domain.Comment, error)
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
	commentsMsg   struct {
		key      string
		comments []domain.Comment
		err      error
	}
	openedMsg struct {
		key string
		err error
	}
)

const (
	// chromeHeight is the number of lines used outside the panes: title
	// line, blank line, and help footer.
	chromeHeight = 3
	// splitMinWidth is the narrowest terminal that shows list and detail
	// side by side; narrower terminals show the detail full-screen.
	splitMinWidth = 110
	// listShare is the list's share of the width in split mode, in percent.
	listShare = 50
)

var (
	titleStyle  = lipgloss.NewStyle().Bold(true)
	statusStyle = lipgloss.NewStyle().Italic(true)
	borderStyle = lipgloss.NewStyle().Border(lipgloss.NormalBorder(), false, false, false, true).PaddingLeft(1)
)

// Model is the root Bubble Tea model.
type Model struct {
	boardID int
	source  Source
	opts    Options
	now     func() time.Time

	// status is a one-off message for the title line, e.g. "opened X".
	status string

	state state
	err   error
	board Board

	// showAll includes finished issues (the "all cards" view); false is the
	// digest. loadedAll records which of the two the current board holds.
	showAll   bool
	loadedAll bool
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
	comments   map[string]commentState

	keys    keyMap
	spinner spinner.Model
	list    listModel
	detail  viewport.Model
	help    help.Model
}

// New returns the root model for one board.
func New(boardID int, source Source, opts Options) Model {
	list := newList()
	search := textinput.New()
	search.Prompt = "/"
	search.Placeholder = "filter by key, summary, assignee, parent"
	keys := newKeyMap(list.keys)
	keys.OpenBrowser.SetEnabled(opts.Open != nil)
	return Model{
		boardID:  boardID,
		source:   source,
		opts:     opts,
		search:   search,
		now:      time.Now,
		folded:   map[string]bool{},
		attn:     map[string]domain.Attention{},
		comments: map[string]commentState{},
		keys:     keys,
		spinner:  spinner.New(spinner.WithSpinner(spinner.Dot)),
		list:     list,
		detail:   viewport.New(),
		help:     help.New(),
	}
}

// Init starts the spinner and the board fetch in parallel.
func (m Model) Init() tea.Cmd {
	return tea.Batch(m.spinner.Tick, m.fetchBoard())
}

func (m Model) fetchBoard() tea.Cmd {
	includeDone := m.showAll
	return func() tea.Msg {
		b, err := m.source.Board(context.Background(), includeDone)
		if err != nil {
			return loadFailedMsg{err: err}
		}
		return loadedMsg{board: b, includeDone: includeDone}
	}
}

func (m Model) fetchComments(issueKey string) tea.Cmd {
	return func() tea.Msg {
		c, err := m.source.Comments(context.Background(), issueKey)
		return commentsMsg{key: issueKey, comments: c, err: err}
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
		m.state = stateReady
		m.board = msg.board
		m.loadedAll = msg.includeDone
		m.assess()
		m.rebuild()
		m.layout()
		return m, m.syncDetail()

	case loadFailedMsg:
		m.state = stateFailed
		m.err = msg.err
		return m, nil

	case commentsMsg:
		cs := commentState{comments: msg.comments, err: msg.err}
		if msg.err != nil {
			cs.comments = nil
		}
		m.comments[msg.key] = cs
		m.renderDetail(false)
		return m, nil

	case openedMsg:
		m.status = "opened " + msg.key + " in the browser"
		if msg.err != nil {
			m.status = "could not open the browser: " + msg.err.Error()
		}
		return m, nil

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
	switch {
	case key.Matches(msg, m.keys.Quit):
		return m, tea.Quit
	case key.Matches(msg, m.keys.Help):
		m.help.ShowAll = !m.help.ShowAll
		m.layout() // full help is taller, so the panes must shrink
		return m, nil
	}
	if m.state != stateReady {
		return m, nil
	}

	switch {
	case key.Matches(msg, m.keys.View):
		m.showAll = !m.showAll
		return m.reload()
	case key.Matches(msg, m.keys.Refresh):
		return m.reload()
	case key.Matches(msg, m.keys.Search):
		m.searching = true
		m.search.SetValue(m.query)
		m.layout()
		return m, m.search.Focus()
	case key.Matches(msg, m.keys.ClearSearch) && m.query != "" && !m.detailOpen:
		m.query = ""
		m.rebuild()
		return m, m.syncDetail()
	case key.Matches(msg, m.keys.OpenBrowser):
		is, ok := m.selected()
		if !ok {
			return m, nil
		}
		open := m.opts.Open
		return m, func() tea.Msg { return openedMsg{key: is.Key, err: open(is.Key)} }
	case key.Matches(msg, m.keys.Needed):
		m.neededOnly = !m.neededOnly
		m.rebuild()
		return m, m.syncDetail()
	case key.Matches(msg, m.keys.Group):
		m.groupBy = m.groupBy.Next()
		m.rebuild()
		return m, m.syncDetail()
	case key.Matches(msg, m.keys.Close):
		m.detailOpen = false
		m.focus = paneList
		m.layout()
		return m, nil
	case key.Matches(msg, m.keys.Switch):
		m.focus = 1 - m.focus
		m.layout()
		return m, nil
	}

	if m.focus == paneDetail {
		var cmd tea.Cmd
		m.detail, cmd = m.detail.Update(msg)
		return m, cmd
	}

	r, ok := m.list.current()
	switch {
	case !ok:
		return m, nil
	case key.Matches(msg, m.keys.Fold) || (key.Matches(msg, m.keys.Open) && r.header):
		m.toggleFold(r.group)
		return m, m.syncDetail()
	case key.Matches(msg, m.keys.Open):
		m.detailOpen = true
		m.focus = paneDetail
		// Sync before layout: layout re-renders the shown issue, which would
		// make syncDetail think nothing changed and skip the comment fetch.
		cmd := m.syncDetail()
		m.layout()
		return m, cmd
	}

	if m.list.update(msg) {
		return m, m.syncDetail()
	}
	return m, nil
}

// reload fetches the board again for the current view, dropping cached
// comments so the refresh is complete.
func (m Model) reload() (tea.Model, tea.Cmd) {
	m.state = stateLoading
	m.comments = map[string]commentState{}
	m.shownKey = ""
	return m, tea.Batch(m.spinner.Tick, m.fetchBoard())
}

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
		return m, m.syncDetail()
	}
	var cmd tea.Cmd
	m.search, cmd = m.search.Update(msg)
	m.query = strings.TrimSpace(m.search.Value())
	m.rebuild()
	return m, tea.Batch(cmd, m.syncDetail())
}

// matchesQuery reports whether an issue contains every word of the query in
// its key, summary, status, assignee or parent, ignoring case.
func matchesQuery(is domain.Issue, query string) bool {
	hay := strings.ToLower(strings.Join([]string{is.Key, is.Summary, is.Status, is.Assignee, is.Parent}, " "))
	for _, word := range strings.Fields(strings.ToLower(query)) {
		if !strings.Contains(hay, word) {
			return false
		}
	}
	return true
}

// visibleIssues applies the current view and filter to the loaded board.
func (m Model) visibleIssues() []domain.Issue {
	issues := m.board.Issues
	if !m.showAll {
		// The digest fetch already excludes done issues; filtering again
		// keeps the view right while an all-cards board is still loaded.
		issues = domain.Digest(issues)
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
	m.list.setRows(buildRows(groups, m.isFolded, func(is domain.Issue) (string, bool) {
		a := m.attn[is.Key]
		return SignalText(a, now), a.Needed
	}))
}

// SignalText summarises attention for the list, e.g. "PO 2d ⏳6d": who
// commented last and how long ago, plus the days in status when stale.
func SignalText(a domain.Attention, now time.Time) string {
	var parts []string
	if a.HasComment {
		parts = append(parts, a.LastBy.Label()+" "+shortAge(now.Sub(a.LastAt)))
	}
	if a.Stale {
		parts = append(parts, fmt.Sprintf("⏳%dd", int(a.InStatus.Hours()/24)))
	}
	return strings.Join(parts, " ")
}

// shortAge formats a duration as "5m", "3h" or "2d".
func shortAge(d time.Duration) string {
	switch {
	case d < time.Hour:
		return fmt.Sprintf("%dm", max(int(d.Minutes()), 0))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	}
	return fmt.Sprintf("%dd", int(d.Hours()/24))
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

// selected returns the issue under the cursor.
func (m Model) selected() (domain.Issue, bool) {
	return m.list.selectedIssue()
}

// split reports whether list and detail are shown side by side.
func (m Model) split() bool {
	return m.detailOpen && m.width >= splitMinWidth
}

// syncDetail renders the selected issue into the detail pane when it changed
// and starts fetching its comments when Jira truncated them.
func (m *Model) syncDetail() tea.Cmd {
	if !m.detailOpen {
		return nil
	}
	is, ok := m.selected()
	if !ok || is.Key == m.shownKey {
		return nil
	}
	m.renderDetail(true)

	cs, seen := m.comments[is.Key]
	if !is.CommentsTruncated() || seen {
		return nil
	}
	cs.loading = true
	m.comments[is.Key] = cs
	m.renderDetail(false)
	return m.fetchComments(is.Key)
}

// renderDetail redraws the detail pane for the selected issue, optionally
// scrolling back to the top.
func (m *Model) renderDetail(toTop bool) {
	is, ok := m.selected()
	if !ok {
		return
	}
	m.shownKey = is.Key
	m.detail.SetContent(renderDetail(is, m.attn[is.Key], m.comments[is.Key], m.detail.Width(), m.now()))
	if toTop {
		m.detail.GotoTop()
	}
}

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
