package ui

import (
	"time"

	tea "charm.land/bubbletea/v2"
)

type BoardRef struct {
	ID         int
	Name       string
	Scrum      bool
	Project    string    // search results only
	LastOpened time.Time // recent list only
}

type SprintRef struct {
	ID     int
	Name   string
	Active bool // false for a future sprint
}

type Launcher struct {
	// sprintID 0 leaves the choice to the source.
	Open func(boardID, sprintID int) (Source, History)
	// Sprints lists a board's open sprints, active first; nil for a kanban board.
	// With more than one the start screen asks. A nil func opens boards straight away.
	Sprints func(boardID int) ([]SprintRef, error)
	// nil hides the recent list.
	Recent func() ([]BoardRef, error)
	// Forget touches jiraffe's own history, never Jira's; nil disables the d key.
	Forget func(boardID int) error
	// Read-only.
	Search func(query string) ([]BoardRef, error)
	// Counts loads a board without opening it; nil shows no counts.
	Counts func(boardID int) (BoardCounts, error)
}

type Root struct {
	launch Launcher
	opts   Options

	picker  picker
	board   Model
	inBoard bool
	// gen counts opened boards. A board's messages carry it, so a slow load of a
	// board the user already left is dropped.
	gen int

	size tea.WindowSizeMsg
}

type boardMsg struct {
	gen int
	msg tea.Msg
}

// sprint 0: the source's default.
type openBoardMsg struct{ id, sprint int }

// boardID 0 shows the start screen. opts is the template for every board's options.
func NewRoot(l Launcher, opts Options, boardID int) Root {
	opts.Back = true
	r := Root{launch: l, opts: opts, picker: newPicker(l)}
	if boardID > 0 {
		r.board, r.inBoard = r.newBoard(boardID, 0)
	}
	return r
}

func (r *Root) newBoard(id, sprint int) (Model, bool) {
	src, hist := r.launch.Open(id, sprint)
	opts := r.opts
	opts.History = hist
	r.gen++
	return New(id, src, opts), true
}

func (r Root) Init() tea.Cmd {
	if r.inBoard {
		return r.tag(r.board.Init())
	}
	return r.picker.Init()
}

func (r Root) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		r.size = msg
		r.picker = r.picker.resize(msg.Width, msg.Height)
		if r.inBoard {
			return r.updateBoard(msg)
		}
		return r, nil

	case boardMsg:
		if !r.inBoard || msg.gen != r.gen {
			return r, nil // from a board the user left
		}
		return r.updateBoard(msg.msg)

	case countsMsg:
		// May arrive after a board was opened.
		r.picker = r.picker.gotCounts(msg)
		return r, nil

	case copyMsg:
		// Not from the board: tag would wrap Bubble Tea's own message.
		return r, tea.SetClipboard(msg.text)

	case backMsg:
		if !r.board.loadedAt.IsZero() {
			r.picker = r.picker.gotCounts(countsMsg{id: r.board.boardID, counts: r.board.counts(), at: r.board.loadedAt})
		}
		r.inBoard = false
		r.board = Model{}
		r.gen++ // drop whatever the old board still sends
		r.picker = r.picker.reset()
		return r, r.picker.Init()

	case openBoardMsg:
		r.board, r.inBoard = r.newBoard(msg.id, msg.sprint)
		cmd := r.board.Init()
		if r.size.Width > 0 {
			next, sizeCmd := r.board.Update(r.size)
			r.board = next.(Model)
			cmd = tea.Batch(cmd, sizeCmd)
		}
		return r, r.tag(cmd)
	}

	if r.inBoard {
		return r.updateBoard(msg)
	}
	var cmd tea.Cmd
	r.picker, cmd = r.picker.update(msg)
	return r, cmd
}

func (r Root) updateBoard(msg tea.Msg) (tea.Model, tea.Cmd) {
	next, cmd := r.board.Update(msg)
	r.board = next.(Model)
	return r, r.tag(cmd)
}

func (r Root) View() tea.View {
	if r.inBoard {
		return r.board.View()
	}
	return r.picker.View()
}

// tag stamps the board's generation on its messages. Batches are unpacked so
// each command is tagged; quitting passes through.
func (r Root) tag(cmd tea.Cmd) tea.Cmd {
	return tagCmd(r.gen, cmd)
}

func tagCmd(gen int, cmd tea.Cmd) tea.Cmd {
	if cmd == nil {
		return nil
	}
	return func() tea.Msg {
		msg := cmd()
		switch m := msg.(type) {
		case nil, tea.QuitMsg, backMsg, copyMsg:
			return msg
		case tea.BatchMsg:
			out := make(tea.BatchMsg, len(m))
			for i, c := range m {
				out[i] = tagCmd(gen, c)
			}
			return out
		}
		return boardMsg{gen: gen, msg: msg}
	}
}
