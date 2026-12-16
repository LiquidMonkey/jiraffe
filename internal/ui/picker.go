package ui

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// picker is the start screen: recent boards, a search in Jira, or a board
// id typed in. Forgetting a board only changes jiraffe's own history. A scrum
// board with more than one open sprint asks which sprint to show.
type picker struct {
	launch Launcher
	now    func() time.Time

	recent []BoardRef
	// results holds the last search; query is what it searched for. With
	// an empty query the recent list shows.
	results []BoardRef
	query   string
	// seq numbers searches, so a slow answer to an older one is dropped.
	seq     int
	loading bool

	input  textinput.Model
	typing bool

	cursor int

	// pick is the board whose sprints are loading or listed; zero when
	// none. sprintSeq drops the answer for a board the user left.
	pick          BoardRef
	sprints       []SprintRef
	sprintSeq     int
	sprintCursor  int
	loadingSprint bool

	// forget is the board waiting for its y/n; zero when none.
	forget BoardRef
	status string

	width, height int
}

type (
	recentMsg struct {
		list []BoardRef
		err  error
	}
	searchMsg struct {
		seq  int
		list []BoardRef
		err  error
	}
	sprintsMsg struct {
		seq  int
		list []SprintRef
		err  error
	}
)

func newPicker(l Launcher) picker {
	in := textinput.New()
	in.Prompt = "/"
	in.Placeholder = "board name, project key or board id"
	return picker{launch: l, now: time.Now, input: in}
}

// reset clears a search and popup, for coming back from a board.
func (p picker) reset() picker {
	p.results, p.query, p.typing, p.forget, p.status = nil, "", false, BoardRef{}, ""
	p.cursor = 0
	p = p.leaveSprints()
	p.input.Blur()
	p.input.SetValue("")
	return p
}

func (p picker) resize(w, h int) picker {
	p.width, p.height = w, h
	p.input.SetWidth(max(10, w-2))
	return p
}

// Init loads the recent list.
func (p picker) Init() tea.Cmd {
	list := p.launch.Recent
	if list == nil {
		return func() tea.Msg { return recentMsg{} }
	}
	return func() tea.Msg {
		l, err := list()
		return recentMsg{list: l, err: err}
	}
}

// shown is the list on screen: search results, or the recent boards.
func (p picker) shown() []BoardRef {
	if p.query != "" {
		return p.results
	}
	return p.recent
}

func (p picker) update(msg tea.Msg) (picker, tea.Cmd) {
	switch msg := msg.(type) {
	case recentMsg:
		p.recent = msg.list
		if msg.err != nil {
			p.status = "history: " + msg.err.Error()
		}
		p.cursor = min(p.cursor, max(0, len(p.shown())-1))
		// Nothing to pick: start typing straight away.
		if len(p.recent) == 0 && p.query == "" {
			p.typing = true
			return p, p.input.Focus()
		}
		return p, nil

	case searchMsg:
		if msg.seq != p.seq {
			return p, nil
		}
		p.loading = false
		if msg.err != nil {
			p.status = "could not search boards: " + msg.err.Error()
			return p, nil
		}
		p.results, p.cursor = msg.list, 0
		if len(msg.list) == 0 {
			p.status = fmt.Sprintf("no boards match %q", p.query)
		}
		return p, nil

	case sprintsMsg:
		if msg.seq != p.sprintSeq || p.pick.ID == 0 {
			return p, nil
		}
		p.loadingSprint = false
		// One sprint or none leaves nothing to choose. A failed lookup
		// opens the board too: its own load reports a real problem.
		if msg.err != nil || len(msg.list) < 2 {
			return p, openCmd(p.pick.ID, 0)
		}
		p.sprints, p.sprintCursor = msg.list, 0
		return p, nil

	case tea.KeyPressMsg:
		return p.handleKey(msg)
	}
	if p.typing {
		var cmd tea.Cmd
		p.input, cmd = p.input.Update(msg)
		return p, cmd
	}
	return p, nil
}

func (p picker) handleKey(msg tea.KeyPressMsg) (picker, tea.Cmd) {
	k := msg.String()
	if k == "ctrl+c" {
		return p, tea.Quit
	}
	p.status = ""
	if p.forget.ID != 0 {
		// q quits here too: esc or n keeps the board.
		if k == "q" {
			return p, tea.Quit
		}
		return p.answerForget(k)
	}
	if p.typing {
		return p.handleTyping(msg)
	}
	if p.pick.ID != 0 {
		return p.handleSprintKey(k)
	}
	list := p.shown()
	switch {
	case k == "q":
		return p, tea.Quit
	case k == "up" || k == "k":
		p.cursor = max(0, p.cursor-1)
	case k == "down" || k == "j":
		p.cursor = min(max(0, len(list)-1), p.cursor+1)
	case k == "enter" && len(list) > 0:
		return p.choose(list[p.cursor])
	case k == "/":
		p.typing = true
		p.input.SetValue(p.query)
		return p, p.input.Focus()
	case len(k) == 1 && k[0] >= '0' && k[0] <= '9':
		// A digit starts typing a board id.
		p.typing = true
		p.input.SetValue(k)
		p.input.CursorEnd()
		return p, p.input.Focus()
	case k == "esc" && p.query != "":
		p.query, p.results, p.cursor = "", nil, 0
	case k == "d" && p.query == "" && len(list) > 0 && p.launch.Forget != nil:
		p.forget = list[p.cursor]
	}
	return p, nil
}

// handleTyping edits the search line: enter opens a board id or searches,
// esc stops typing.
func (p picker) handleTyping(msg tea.KeyPressMsg) (picker, tea.Cmd) {
	switch msg.String() {
	case "esc":
		p.typing = false
		p.input.Blur()
		return p, nil
	case "enter":
		text := strings.TrimSpace(p.input.Value())
		p.typing = false
		p.input.Blur()
		if text == "" {
			p.query, p.results, p.cursor = "", nil, 0
			return p, nil
		}
		if id, err := strconv.Atoi(text); err == nil {
			if id <= 0 {
				p.status = "a board id is a positive number"
				return p, nil
			}
			return p.choose(BoardRef{ID: id})
		}
		return p.search(text)
	}
	var cmd tea.Cmd
	p.input, cmd = p.input.Update(msg)
	return p, cmd
}

func (p picker) search(text string) (picker, tea.Cmd) {
	if p.launch.Search == nil {
		p.status = "board search is not available"
		return p, nil
	}
	p.seq++
	p.query, p.results, p.cursor, p.loading = text, nil, 0, true
	seq, search := p.seq, p.launch.Search
	return p, func() tea.Msg {
		l, err := search(text)
		return searchMsg{seq: seq, list: l, err: err}
	}
}

// choose opens board b, or first loads its open sprints so the user can
// pick one.
func (p picker) choose(b BoardRef) (picker, tea.Cmd) {
	if p.launch.Sprints == nil {
		return p, openCmd(b.ID, 0)
	}
	p.sprintSeq++
	p.pick, p.sprints, p.sprintCursor, p.loadingSprint = b, nil, 0, true
	seq, list := p.sprintSeq, p.launch.Sprints
	return p, func() tea.Msg {
		l, err := list(b.ID)
		return sprintsMsg{seq: seq, list: l, err: err}
	}
}

func openCmd(id, sprint int) tea.Cmd {
	return func() tea.Msg { return openBoardMsg{id: id, sprint: sprint} }
}

// leaveSprints goes back from the sprint list to the boards; a sprint
// lookup still running is dropped.
func (p picker) leaveSprints() picker {
	p.sprintSeq++
	p.pick, p.sprints, p.sprintCursor, p.loadingSprint = BoardRef{}, nil, 0, false
	return p
}

// handleSprintKey moves through the sprints of the chosen board: enter
// opens one, esc goes back to the boards.
func (p picker) handleSprintKey(k string) (picker, tea.Cmd) {
	switch {
	case k == "q":
		return p, tea.Quit
	case k == "esc":
		return p.leaveSprints(), nil
	case k == "up" || k == "k":
		p.sprintCursor = max(0, p.sprintCursor-1)
	case k == "down" || k == "j":
		p.sprintCursor = min(max(0, len(p.sprints)-1), p.sprintCursor+1)
	case k == "enter" && len(p.sprints) > 0:
		return p, openCmd(p.pick.ID, p.sprints[p.sprintCursor].ID)
	}
	return p, nil
}

// answerForget takes the y/n for forgetting a board in jiraffe: n or esc
// keeps it, other keys do nothing.
func (p picker) answerForget(k string) (picker, tea.Cmd) {
	yes, decided := answer(k)
	if !decided {
		return p, nil
	}
	b := p.forget
	p.forget = BoardRef{}
	if !yes {
		p.status = "kept " + boardLabel(b)
		return p, nil
	}
	if err := p.launch.Forget(b.ID); err != nil {
		p.status = "could not forget " + boardLabel(b) + ": " + err.Error()
		return p, nil
	}
	p.status = "forgot " + boardLabel(b) + " in jiraffe"
	return p, p.Init()
}

func boardLabel(b BoardRef) string {
	if b.Name == "" {
		return fmt.Sprintf("board %d", b.ID)
	}
	return b.Name
}

// View draws the start screen.
func (p picker) View() tea.View {
	v := tea.NewView(p.content())
	v.AltScreen = true
	v.WindowTitle = "jiraffe · boards"
	return v
}

func (p picker) content() string {
	parts := []string{st.Badge.Render(" jiraffe ") + " " + st.Title.Render("boards")}
	if p.status != "" {
		parts = append(parts, st.Status.Render(p.status))
	}
	lines := []string{fit(strings.Join(parts, st.Faint.Render(" · ")), p.width), ""}
	if p.pick.ID != 0 {
		lines = append(lines, p.sprintLines()...)
	} else {
		lines = append(lines, p.boardLines()...)
	}

	body := strings.Join(lines, "\n")
	footer := p.footer()
	// Pad so the footer sits at the bottom.
	if pad := p.height - lipgloss.Height(body) - lipgloss.Height(footer); pad > 0 {
		body += strings.Repeat("\n", pad)
	}
	screen := body + "\n" + footer
	if p.forget.ID == 0 || p.width == 0 || p.height == 0 {
		return screen
	}
	return overlay(screen, p.forgetDialog(), p.width, p.height)
}

// boardLines lists the recent boards or the search results.
func (p picker) boardLines() []string {
	var lines []string
	list := p.shown()
	switch {
	case p.query != "":
		lines = append(lines, st.Section.Render(fmt.Sprintf("Boards matching %q", p.query)))
	case p.launch.Recent != nil:
		lines = append(lines, st.Section.Render("Recent boards"))
	}
	switch {
	case p.loading:
		lines = append(lines, st.Faint.Render("  searching…"))
	case len(list) == 0 && p.query == "":
		lines = append(lines, st.Faint.Render("  none yet: press / to search Jira, or type a board id"))
	}
	for i, b := range list {
		lines = append(lines, p.row(b, i == p.cursor))
	}
	return lines
}

// sprintLines lists the open sprints of the chosen board.
func (p picker) sprintLines() []string {
	lines := []string{st.Section.Render(fmt.Sprintf("Sprints of %s · %d", boardLabel(p.pick), p.pick.ID))}
	if p.loadingSprint {
		return append(lines, st.Faint.Render("  loading sprints…"))
	}
	// Show only the rows that fit, around the cursor: title, blank line,
	// section line and footer take four.
	from, to := window(len(p.sprints), p.sprintCursor, p.height-4)
	for i := from; i < to; i++ {
		sp := p.sprints[i]
		state := "future"
		if sp.Active {
			state = "active"
		}
		label := fit(sp.Name, max(10, p.width-30)) + " " + st.Faint.Render(state)
		if p.width < 50 {
			label = sp.Name
		}
		line := fit("  "+fit(st.Key.Render(strconv.Itoa(sp.ID)), 7)+" "+label, p.width)
		if i == p.sprintCursor {
			line = st.Cursor.Render(ansi.Strip(line))
		}
		lines = append(lines, line)
	}
	return lines
}

// window returns the rows [from, to) of n to show in room lines, keeping
// cursor in view. room 0 or less (size not known yet) shows them all.
func window(n, cursor, room int) (from, to int) {
	if room <= 0 || n <= room {
		return 0, n
	}
	from = min(max(0, cursor-room+1), n-room)
	return from, from + room
}

func (p picker) row(b BoardRef, selected bool) string {
	kind := "kanban"
	if b.Scrum {
		kind = "scrum"
	}
	meta := kind
	if b.Project != "" {
		meta += " · " + b.Project
	}
	if !b.LastOpened.IsZero() {
		meta = "opened " + relTime(p.now(), b.LastOpened)
	}
	// Narrow screens drop the meta column, so the name keeps its room.
	label := fit(boardLabel(b), max(10, p.width-40)) + " " + st.Faint.Render(meta)
	if p.width < 70 {
		label = boardLabel(b)
	}
	line := fit("  "+fit(st.Key.Render(strconv.Itoa(b.ID)), 7)+" "+label, p.width)
	if selected && !p.typing {
		return st.Cursor.Render(ansi.Strip(line))
	}
	return line
}

func (p picker) footer() string {
	if p.typing {
		return p.input.View()
	}
	if p.pick.ID != 0 {
		return keyLine(p.width, []hint{{"enter", "open sprint"}, {"esc", "boards"}}, []hint{{"q", "quit"}})
	}
	hints := []hint{{"enter", "open"}, {"/", "search Jira"}, {"0-9", "board id"}}
	if p.query != "" {
		hints = append(hints, hint{"esc", "recent boards"})
	} else if p.launch.Forget != nil && len(p.recent) > 0 {
		hints = append(hints, hint{"d", "forget"})
	}
	return keyLine(p.width, hints, []hint{{"q", "quit"}})
}

// forgetDialog asks y/n before forgetting a board; it says Jira is not
// touched, since "remove a board" could read as deleting it.
func (p picker) forgetDialog() string {
	keyStyle, muted := st.TitleAccent, st.PopupMuted
	b := p.forget
	return popupBox(p.width, " Forget board ",
		[][]span{
			{{strconv.Itoa(b.ID), keyStyle}, plain("  " + boardLabel(b))},
			{{"removes it from the recent list, with its read markers", muted}},
			{{"only in jiraffe: Jira is not changed", muted}},
		},
		nil,
		confirmKeys("forget"))
}
