// Package ui is jiraffe's Bubble Tea interface.
package ui

import (
	"context"
	"fmt"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/spinner"
	"charm.land/bubbles/v2/table"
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

// LoadFunc fetches a board. Injected so the UI never imports the Jira client
// and tests can supply canned data.
type LoadFunc func(ctx context.Context) (Board, error)

type state int

const (
	stateLoading state = iota
	stateReady
	stateFailed
)

// Messages produced by the load command.
type (
	loadedMsg     struct{ board Board }
	loadFailedMsg struct{ err error }
)

// chromeHeight is the number of lines used outside the table: title line,
// blank line, and help footer.
const chromeHeight = 3

var titleStyle = lipgloss.NewStyle().Bold(true)

// Model is the root Bubble Tea model.
type Model struct {
	boardID int
	load    LoadFunc

	state state
	err   error
	board Board

	width, height int

	keys    keyMap
	spinner spinner.Model
	table   table.Model
	help    help.Model
}

// New returns the root model for one board.
func New(boardID int, load LoadFunc) Model {
	return Model{
		boardID: boardID,
		load:    load,
		keys:    newKeyMap(),
		spinner: spinner.New(spinner.WithSpinner(spinner.Dot)),
		table:   table.New(table.WithFocused(true)),
		help:    help.New(),
	}
}

// Init starts the spinner and the board fetch in parallel.
func (m Model) Init() tea.Cmd {
	return tea.Batch(m.spinner.Tick, m.fetch())
}

func (m Model) fetch() tea.Cmd {
	return func() tea.Msg {
		b, err := m.load(context.Background())
		if err != nil {
			return loadFailedMsg{err: err}
		}
		return loadedMsg{board: b}
	}
}

// Update handles one message.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.resize()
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
	if key.Matches(msg, m.keys.Quit) {
		return m, tea.Quit
	}
	if key.Matches(msg, m.keys.Help) {
		m.help.ShowAll = !m.help.ShowAll
		m.resize() // full help is taller, so the table must shrink
		return m, nil
	}
	if m.state != stateReady {
		return m, nil
	}
	var cmd tea.Cmd
	m.table, cmd = m.table.Update(msg)
	return m, cmd
}

// resize fits the table and help to the terminal.
func (m *Model) resize() {
	m.help.SetWidth(m.width)
	m.table.SetColumns(columns(m.width))
	m.table.SetWidth(m.width)
	helpLines := lipgloss.Height(m.help.View(m.keys))
	m.table.SetHeight(max(1, m.height-chromeHeight-helpLines+1))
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
	return fmt.Sprintf("%s · %s\n\n%s\n%s", title, count, m.table.View(), m.help.View(m.keys))
}
