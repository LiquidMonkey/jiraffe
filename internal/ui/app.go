// Package ui is jiraffe's Bubble Tea interface.
package ui

import (
	"context"
	"fmt"
	"time"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/spinner"
	"charm.land/bubbles/v2/table"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/LiquidMonkey/jiraffe/internal/domain"
)

// Board is what the UI needs from a fetch.
type Board struct {
	Issues []domain.Issue
	// Total is the board's issue count; larger than len(Issues) when not
	// every page was fetched.
	Total int
}

// Source supplies Jira data. Injected so the UI never imports the Jira
// client and tests can supply canned data.
type Source interface {
	Board(ctx context.Context) (Board, error)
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
	loadedMsg     struct{ board Board }
	loadFailedMsg struct{ err error }
	commentsMsg   struct {
		key      string
		comments []domain.Comment
		err      error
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
	listShare = 45
)

var (
	titleStyle  = lipgloss.NewStyle().Bold(true)
	borderStyle = lipgloss.NewStyle().Border(lipgloss.NormalBorder(), false, false, false, true).PaddingLeft(1)
)

// Model is the root Bubble Tea model.
type Model struct {
	boardID int
	source  Source
	now     func() time.Time

	state state
	err   error
	board Board

	width, height int

	detailOpen bool
	focus      pane
	shownKey   string // issue currently rendered in the detail pane
	comments   map[string]commentState

	keys    keyMap
	spinner spinner.Model
	table   table.Model
	detail  viewport.Model
	help    help.Model
}

// New returns the root model for one board.
func New(boardID int, source Source) Model {
	return Model{
		boardID:  boardID,
		source:   source,
		now:      time.Now,
		comments: map[string]commentState{},
		keys:     newKeyMap(),
		spinner:  spinner.New(spinner.WithSpinner(spinner.Dot)),
		table:    table.New(table.WithFocused(true)),
		detail:   viewport.New(),
		help:     help.New(),
	}
}

// Init starts the spinner and the board fetch in parallel.
func (m Model) Init() tea.Cmd {
	return tea.Batch(m.spinner.Tick, m.fetchBoard())
}

func (m Model) fetchBoard() tea.Cmd {
	return func() tea.Msg {
		b, err := m.source.Board(context.Background())
		if err != nil {
			return loadFailedMsg{err: err}
		}
		return loadedMsg{board: b}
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
		m.table.SetRows(rows(msg.board.Issues))
		return m, nil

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
	switch {
	case key.Matches(msg, m.keys.Quit):
		return m, tea.Quit
	case key.Matches(msg, m.keys.Help):
		m.help.ShowAll = !m.help.ShowAll
		m.layout() // full help is taller, so the panes must shrink
		return m, nil
	}
	if m.state != stateReady || len(m.board.Issues) == 0 {
		return m, nil
	}

	switch {
	case key.Matches(msg, m.keys.Open) && m.focus == paneList:
		m.detailOpen = true
		m.focus = paneDetail
		// Sync before layout: layout re-renders the shown issue, which would
		// make syncDetail think nothing changed and skip the comment fetch.
		cmd := m.syncDetail()
		m.layout()
		return m, cmd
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

	var cmd tea.Cmd
	if m.focus == paneDetail {
		m.detail, cmd = m.detail.Update(msg)
		return m, cmd
	}
	m.table, cmd = m.table.Update(msg)
	return m, tea.Batch(cmd, m.syncDetail())
}

// selected returns the issue under the cursor.
func (m Model) selected() (domain.Issue, bool) {
	i := m.table.Cursor()
	if i < 0 || i >= len(m.board.Issues) {
		return domain.Issue{}, false
	}
	return m.board.Issues[i], true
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
	m.detail.SetContent(renderDetail(is, m.comments[is.Key], m.detail.Width(), m.now()))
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

	helpLines := lipgloss.Height(m.help.View(m.keys))
	bodyHeight := max(1, m.height-chromeHeight-helpLines+1)

	listWidth := m.width
	detailWidth := m.width
	if m.split() {
		listWidth = m.width * listShare / 100
		// The border and its padding take two columns.
		detailWidth = m.width - listWidth - 2
	}

	m.table.SetColumns(columns(listWidth))
	m.table.SetWidth(listWidth)
	m.table.SetHeight(bodyHeight)
	if m.focus == paneList {
		m.table.Focus()
	} else {
		m.table.Blur()
	}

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
	v.WindowTitle = fmt.Sprintf("jiraffe · board %d", m.boardID)
	return v
}

func (m Model) content() string {
	title := titleStyle.Render(fmt.Sprintf("jiraffe · board %d", m.boardID))

	switch m.state {
	case stateLoading:
		return fmt.Sprintf("%s\n\n%s loading issues…\n", title, m.spinner.View())
	case stateFailed:
		return fmt.Sprintf("%s\n\nCould not load the board:\n%v\n\nPress q to quit.\n", title, m.err)
	}

	count := fmt.Sprintf("%d issues", len(m.board.Issues))
	if m.board.Total > len(m.board.Issues) {
		count = fmt.Sprintf("%d of %d issues", len(m.board.Issues), m.board.Total)
	}
	return fmt.Sprintf("%s · %s\n\n%s\n%s", title, count, m.body(), m.help.View(m.keys))
}

func (m Model) body() string {
	switch {
	case m.split():
		return lipgloss.JoinHorizontal(lipgloss.Top, m.table.View(), borderStyle.Render(m.detail.View()))
	case m.detailOpen:
		return m.detail.View()
	}
	return m.table.View()
}
