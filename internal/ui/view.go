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
		return fmt.Sprintf("%s\n\n%s loading issues…\n", titleStyle.Render("jiraffe · "+m.boardName()), m.spinner.View())
	case stateFailed:
		return fmt.Sprintf("%s\n\nCould not load the board:\n%v\n\nPress q to quit.\n", titleStyle.Render("jiraffe · "+m.boardName()), m.err)
	}
	screen := fmt.Sprintf("%s\n\n%s\n%s", m.title(), m.body(), m.footer())
	if m.confirmAssign == "" || m.width == 0 || m.height == 0 {
		return screen
	}
	return overlay(screen, m.assignDialog(), m.width, m.height)
}

// theme holds the UI's colours. For now there is one, built from the
// terminal's own 16 ANSI colours so it follows the terminal theme; a
// themes setting can later pick another.
type theme struct {
	Panel  color.Color // popup background
	Card   color.Color // inner block of a popup; NoColor shows the terminal background
	Text   color.Color // text on Panel and Card
	Accent color.Color // badges and key names
	OnAcc  color.Color // text on Accent
	Muted  color.Color // secondary text
}

// ansiTheme uses ANSI colour numbers: 0-7 normal, 8-15 bright.
var ansiTheme = theme{
	Panel:  lipgloss.Color("0"),
	Card:   lipgloss.NoColor{},
	Text:   lipgloss.Color("15"),
	Accent: lipgloss.Color("8"),
	OnAcc:  lipgloss.Color("0"),
	Muted:  lipgloss.Color("7"),
}

// span is a piece of dialog text with its own style; the line background
// is added by panelLine, so a styled piece never resets it.
type span struct {
	text  string
	style lipgloss.Style
}

func plain(text string) span { return span{text, lipgloss.NewStyle().Foreground(ansiTheme.Text)} }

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

// assignDialog is the y/n popup asking to assign an issue to me.
func (m Model) assignDialog() string {
	w := min(72, max(30, m.width-8))
	is, _ := m.issueByKey(m.confirmAssign)
	assignee := is.Assignee
	if assignee == "" {
		assignee = "unassigned"
	}

	th := ansiTheme
	badge := lipgloss.NewStyle().Background(th.Accent).Foreground(th.OnAcc).Render(" Assign to you ")
	left := (w - lipgloss.Width(badge)) / 2
	fill := lipgloss.NewStyle().Background(th.Panel)
	title := fill.Render(strings.Repeat(" ", left)) + badge + fill.Render(strings.Repeat(" ", w-left-lipgloss.Width(badge)))

	keyStyle := lipgloss.NewStyle().Foreground(th.Accent).Bold(true)
	muted := lipgloss.NewStyle().Foreground(th.Muted)
	card := func(spans ...span) string {
		// The card sits inside the panel, two columns in on each side.
		return fill.Render("  ") + panelLine(w-4, 2, th.Card, spans...) + fill.Render("  ")
	}
	blank := panelLine(w, 0, th.Panel)
	lines := []string{
		title,
		blank,
		card(),
		card(span{is.Key, keyStyle}, plain("  "+is.Summary)),
		card(span{"now: " + assignee, muted}),
		card(),
		blank,
		panelLine(w, 2, th.Panel, span{"y", keyStyle}, span{" assign    ", muted}, plain("any other key"), span{" cancel", muted}),
		blank,
	}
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
