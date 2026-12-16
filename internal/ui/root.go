package ui

import (
	"time"

	tea "charm.land/bubbletea/v2"
)

// BoardRef is a board on the start screen: from the recent list or from a
// search in Jira.
type BoardRef struct {
	ID         int
	Name       string
	Scrum      bool
	Project    string    // search results only
	LastOpened time.Time // recent list only
}

// SprintRef is an open sprint of a scrum board, offered on the start screen
// when a board has more than one.
type SprintRef struct {
	ID     int
	Name   string
	Active bool // false for a future sprint
}

// Launcher is what the start screen needs from the caller.
type Launcher struct {
	// Open returns the source and history of a board. sprintID picks the
	// sprint to show; 0 leaves the choice to the source.
	Open func(boardID, sprintID int) (Source, History)
	// Sprints lists a board's open sprints, active first; nil for a kanban
	// board. With more than one the start screen asks which to show. A nil
	// func opens boards straight away.
	Sprints func(boardID int) ([]SprintRef, error)
	// Recent lists recently opened boards; nil hides the list.
	Recent func() ([]BoardRef, error)
	// Forget removes a board from jiraffe's own history (never Jira's);
	// nil disables the d key.
	Forget func(boardID int) error
	// Search finds boards in Jira by name or project key (read-only).
	Search func(query string) ([]BoardRef, error)
}

// Root switches between the start screen (board picker) and one board.
type Root struct {
	launch Launcher
	opts   Options

	picker  picker
	board   Model
	inBoard bool
	// gen counts opened boards. A board's messages are tagged with it, so
	// a slow load of a board the user already left is dropped.
	gen int

	size tea.WindowSizeMsg
}

// boardMsg is a message from the board opened as generation gen.
type boardMsg struct {
	gen int
	msg tea.Msg
}

// openBoardMsg asks the Root model to open a board, at sprint (0: the
// source's default).
type openBoardMsg struct{ id, sprint int }

// NewRoot returns the app: board boardID, or the start screen when it is 0.
// opts is the template for every board's options.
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

// Init starts the board or the start screen.
func (r Root) Init() tea.Cmd {
	if r.inBoard {
		return r.tag(r.board.Init())
	}
	return r.picker.Init()
}

// Update routes a message to the board or the start screen.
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

	case backMsg:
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

// View shows the active screen.
func (r Root) View() tea.View {
	if r.inBoard {
		return r.board.View()
	}
	return r.picker.View()
}

// tag wraps the board's commands so their messages carry the board's
// generation. Batches are unpacked so each command is tagged; quitting
// passes through.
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
		case nil, tea.QuitMsg, backMsg:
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
