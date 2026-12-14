package ui

import (
	"fmt"
	"image/color"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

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
		return fmt.Sprintf("%s\n\n%s loading issues…\n", m.titleHead(), m.spinner.View())
	case stateFailed:
		hint := "Press q to quit."
		if m.opts.Back {
			hint = "Press b for the board list, or q to quit."
		}
		return fmt.Sprintf("%s\n\nCould not load the board:\n%v\n\n%s\n", m.titleHead(), m.err, hint)
	}
	screen := fmt.Sprintf("%s\n\n%s\n%s", m.title(), m.body(), m.footer())
	box := m.dialogView()
	if box == "" || m.width == 0 || m.height == 0 {
		return screen
	}
	return overlay(screen, box, m.width, m.height)
}

// span is a piece of dialog text with its own style; the line background
// is added by panelLine, so a styled piece never resets it.
type span struct {
	text  string
	style lipgloss.Style
}

func plain(text string) span { return span{text, st.PopupText} }

// panelLine renders spans on background bg, indented by pad and filled to
// width w, truncating the last span when the text is too long.
func panelLine(w, pad int, bg color.Color, spans ...span) string {
	room := w - 2*pad
	var b strings.Builder
	fill := lipgloss.NewStyle().Background(bg)
	b.WriteString(fill.Render(strings.Repeat(" ", pad)))
	for _, sp := range spans {
		if room <= 0 {
			break
		}
		text := ansi.Truncate(sp.text, room, "…")
		room -= ansi.StringWidth(text)
		b.WriteString(sp.style.Background(bg).Render(text))
	}
	b.WriteString(fill.Render(strings.Repeat(" ", max(0, room)+pad)))
	return b.String()
}

// dialogView renders the open popup, or "" when none is open.
func (m Model) dialogView() string {
	d := m.dialog
	if d.kind == dialogNone {
		return ""
	}
	is, _ := m.issueByKey(d.key)
	assignee := is.Assignee
	if assignee == "" {
		assignee = "unassigned"
	}
	keyStyle, muted := st.TitleAccent, st.PopupMuted
	issue := []span{{is.Key, keyStyle}, plain("  " + is.Summary)}
	status := span{is.Status, st.statusStyle(is.StatusCategory)}

	switch d.kind {
	case dialogEdit:
		var items [][]span
		if m.opts.canAssign() {
			items = append(items, []span{{"a", keyStyle}, plain("  assign to me")})
		}
		if m.opts.canTransition() {
			items = append(items, []span{{"s", keyStyle}, plain("  change status")})
		}
		return m.popup(" Edit ",
			[][]span{issue, {{"status: ", muted}, status, span{"   assignee: " + assignee, muted}}},
			items,
			[]span{{"any other key", st.PopupText}, {" close", muted}})

	case dialogAssign:
		return m.popup(" Assign to you ",
			[][]span{issue, {{"now: " + assignee, muted}}},
			nil,
			[]span{{"y", keyStyle}, {" assign    ", muted}, plain("any other key"), {" cancel", muted}})

	case dialogStatus:
		items := make([][]span, 0, len(d.transitions))
		for i, t := range d.transitions {
			cursor := "  "
			if i == d.cursor {
				cursor = "> "
			}
			line := []span{{cursor, keyStyle}}
			if i < 9 {
				line = append(line, span{string(rune('1'+i)) + " ", keyStyle})
			}
			name, to := transitionLabel(t)
			if name != "" {
				line = append(line, plain(name), span{" to ", muted})
			}
			line = append(line, span{to, st.statusStyle(t.ToCategory)})
			items = append(items, line)
		}
		return m.popup(" Change status ",
			[][]span{issue, {{"now: ", muted}, status}},
			items,
			[]span{{"j/k", keyStyle}, {" choose  ", muted}, {"enter", keyStyle}, {"/", muted}, {"1-9", keyStyle}, {" pick  ", muted}, {"esc", keyStyle}, {" cancel", muted}})

	case dialogTransition:
		name, to := transitionLabel(d.picked)
		next := []span{{"new: ", muted}, {to, st.statusStyle(d.picked.ToCategory)}}
		if name != "" {
			next = append(next, span{"  (" + name + ")", muted})
		}
		return m.popup(" Change status ",
			[][]span{issue, {{"now: ", muted}, status}, next},
			nil,
			[]span{{"y", keyStyle}, {" move    ", muted}, plain("any other key"), {" cancel", muted}})
	}
	return ""
}

// popup draws a dialog: a title badge, a card with the issue lines, the
// menu or list lines, and a line of keys.
func (m Model) popup(title string, card, items [][]span, keys []span) string {
	return popupBox(m.width, title, card, items, keys)
}

// popupBox draws a dialog for a screen width wide.
func popupBox(width int, title string, card, items [][]span, keys []span) string {
	w := min(72, max(20, width-4))
	th := st.th
	fill := lipgloss.NewStyle().Background(th.Panel)
	cardLine := func(spans ...span) string {
		// The card sits inside the panel, two columns in on each side.
		return fill.Render("  ") + panelLine(w-4, 2, th.Card, spans...) + fill.Render("  ")
	}
	blank := panelLine(w, 0, th.Panel)

	lines := []string{fill.Width(w).Align(lipgloss.Center).Render(st.Badge.Render(title)), blank, cardLine()}
	for _, c := range card {
		lines = append(lines, cardLine(c...))
	}
	lines = append(lines, cardLine(), blank)
	for _, it := range items {
		lines = append(lines, panelLine(w, 2, th.Panel, it...))
	}
	if len(items) > 0 {
		lines = append(lines, blank)
	}
	lines = append(lines, panelLine(w, 2, th.Panel, keys...), blank)
	return strings.Join(lines, "\n")
}

// overlay draws box centred on top of screen.
func overlay(screen, box string, width, height int) string {
	x := max(0, (width-lipgloss.Width(box))/2)
	y := max(0, (height-lipgloss.Height(box))/2)
	// A Compositor places layers at their X/Y; a bare Layer ignores them.
	comp := lipgloss.NewCompositor(lipgloss.NewLayer(screen), lipgloss.NewLayer(box).X(x).Y(y).Z(1))
	return lipgloss.NewCanvas(width, height).Compose(comp).Render()
}

// footer is the search input while searching, else the key help.
func (m Model) footer() string {
	if m.searching {
		return m.search.View()
	}
	return m.help.View(m.keys)
}

// titleHead is the jiraffe badge and the board name.
func (m Model) titleHead() string {
	return st.Badge.Render(" jiraffe ") + " " + st.Title.Render(m.boardName())
}

// title is the top line: board, sprint, view, grouping and counts.
func (m Model) title() string {
	parts := []string{m.titleHead()}
	if m.board.Sprint != "" {
		sprint := st.TitleAccent.Render(m.board.Sprint)
		if !m.board.SprintStarted {
			sprint += st.Faint.Render(" (not started)")
		}
		parts = append(parts, sprint)
	}
	view := "digest"
	if m.showAll {
		view = "all cards"
	}
	if m.neededOnly {
		view += " (needs me)"
	}
	parts = append(parts, st.Faint.Render(view), st.Faint.Render("by "+m.groupBy.String()))
	if m.query != "" {
		parts = append(parts, st.TitleAccent.Render(fmt.Sprintf("filter %q", m.query)))
	}

	n := len(m.visibleIssues())
	count := fmt.Sprintf("%d issues", n)
	if m.board.Total > len(m.board.Issues) {
		count = fmt.Sprintf("%d of %d issues", n, m.board.Total)
	}
	parts = append(parts, st.Faint.Render(count))
	if n := m.changedCount(); n > 0 {
		parts = append(parts, st.Changed.Render(fmt.Sprintf("%d changed", n)))
	}
	if m.status != "" {
		parts = append(parts, st.Status.Render(m.status))
	}
	return fit(strings.Join(parts, st.Faint.Render(" · ")), m.width)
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
