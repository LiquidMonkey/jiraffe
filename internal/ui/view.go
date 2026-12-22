package ui

import (
	"fmt"
	"image/color"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

type arrangement int

const (
	arrList     arrangement = iota // details closed: list only
	arrSplit                       // details beside the list
	arrPortrait                    // details below the list
	arrFull                        // details only
)

// Values of the layout setting (config.Layouts).
const (
	LayoutAuto     = "auto"
	LayoutSplit    = "split"
	LayoutPortrait = "portrait"
	LayoutSingle   = "single"
)

// Default first.
var LayoutNames = []string{LayoutAuto, LayoutSplit, LayoutPortrait, LayoutSingle}

// Details zoom, stepped with + and _.
const (
	zoomNormal = iota // list and details share the screen
	zoomWide          // the list shrinks to a narrow strip or a few rows
	zoomFull          // details only
)

func (m Model) arrangement() arrangement {
	if !m.detailOpen {
		return arrList
	}
	if m.zoom >= zoomFull {
		return arrFull
	}
	canSplit := m.width >= splitMinWidth
	canPortrait := m.height >= portraitMinHeight
	switch m.opts.Layout {
	case LayoutSingle:
		return arrFull
	case LayoutSplit:
		canPortrait = false
	case LayoutPortrait:
		if canPortrait {
			return arrPortrait
		}
	}
	switch {
	case canSplit:
		return arrSplit
	case canPortrait:
		return arrPortrait
	}
	return arrFull
}

func (m Model) compactChrome() bool {
	return m.height < compactChromeHeight
}

func (m *Model) layout() {
	arr := m.arrangement()
	if arr == arrFull {
		m.focus = paneDetail // the list is not on screen
	}
	both := arr == arrSplit || arr == arrPortrait
	m.keys.Close.SetEnabled(m.detailOpen)
	m.keys.Switch.SetEnabled(both)
	m.keys.Open.SetEnabled(!m.detailOpen || m.focus == paneList)
	m.keys.Zoom.SetEnabled(m.detailOpen && arr != arrFull)
	m.keys.Unzoom.SetEnabled(m.detailOpen && m.zoom > zoomNormal)
	m.keys.Next.SetEnabled(m.detailOpen)
	m.keys.Prev.SetEnabled(m.detailOpen)
	m.keys.ScrollDown.SetEnabled(m.detailOpen)
	m.keys.ScrollUp.SetEnabled(m.detailOpen)
	m.search.SetWidth(max(10, m.width-2))

	chrome := 3 // title, blank line, footer
	if m.compactChrome() {
		chrome = 2
	}
	bodyHeight := max(1, m.height-chrome)

	listWidth, listHeight := m.width, bodyHeight
	detailWidth, detailHeight := m.width, bodyHeight
	m.list.mini = false
	switch arr {
	case arrSplit:
		listWidth = m.width * listShare / 100
		if m.zoom == zoomWide {
			m.list.mini = true
			listWidth = rowIndent + m.list.keyWidth + 4 + 11 // key, glyph, signal
		}
		// The border and its padding take two columns.
		detailWidth = m.width - listWidth - 2
	case arrPortrait:
		listHeight = max(3, bodyHeight*2/5)
		if m.zoom == zoomWide {
			listHeight = max(3, bodyHeight/5)
		}
		// One line divides list and details.
		detailHeight = max(1, bodyHeight-listHeight-1)
	}

	m.list.setSize(listWidth, listHeight)
	m.list.focused = m.focus == paneList

	m.detail.SetWidth(detailWidth)
	m.detail.SetHeight(detailHeight)
	if m.detailOpen {
		// Width changed, so the text must be re-wrapped.
		m.showDetail(false)
	}
}

func (m Model) View() tea.View {
	v := tea.NewView(m.content())
	v.AltScreen = true
	v.WindowTitle = "jiraffe · " + m.boardName()
	v.ReportFocus = true // see tea.FocusMsg in handle
	return v
}

func (m Model) boardName() string {
	if m.board.Name != "" {
		return m.board.Name
	}
	return fmt.Sprintf("board %d", m.boardID)
}

func (m Model) content() string {
	if m.width > 0 && (m.width < minWidth || m.height < minHeight) {
		return tooSmall(m.width, m.height)
	}
	switch {
	case m.state == stateLoading && m.loadedAt.IsZero():
		return fmt.Sprintf("%s\n\n%s loading issues…\n", m.titleHead(), m.spinner.View())
	case m.state == stateFailed:
		retry := m.keys.Refresh.Help().Key
		hint := "Press " + retry + " to try again, or q to quit."
		if m.opts.Back {
			hint = "Press " + retry + " to try again, b for the board list, or q to quit."
		}
		advice := ""
		if m.opts.LoadHint != nil {
			if h := m.opts.LoadHint(m.err); h != "" {
				advice = lipgloss.NewStyle().Width(max(20, m.width-2)).Render(h) + "\n\n"
			}
		}
		return fmt.Sprintf("%s\n\nCould not load the board:\n%v\n\n%s%s\n", m.titleHead(), m.err, advice, hint)
	}
	gap := "\n\n"
	if m.compactChrome() {
		gap = "\n"
	}
	screen := m.title() + gap + m.body() + "\n" + m.footer()
	box := m.dialogView()
	if m.showKeys {
		box = keysBox(m.width, m.height, m.keys.groups())
	}
	if box == "" || m.width == 0 || m.height == 0 {
		return screen
	}
	return overlay(fade(screen), box, m.width, m.height)
}

// The line background comes from panelLine, so a styled piece never resets it.
type span struct {
	text  string
	style lipgloss.Style
}

func plain(text string) span { return span{text, st.PopupText} }

// Truncates the last span when the text is too long.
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

// "" when no popup is open.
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
	issue := issueLines(is.Key, is.Summary, popupWidth(m.width))
	card := func(more ...[]span) [][]span { return append(slices.Clone(issue), more...) }
	status := span{is.Status, st.statusStyle(is.StatusCategory)}

	switch d.kind {
	case dialogGroup:
		var items [][]span
		for _, g := range m.groupMenu() {
			label := "  " + g.by.String()
			if g.by == m.groupBy {
				label += "  (now)"
			}
			items = append(items, []span{{g.key.Help().Key, keyStyle}, plain(label)})
		}
		return m.popup(" Group by ", nil, items, closeKeys())

	case dialogRead:
		if m.widePopups() {
			return m.wideReadView()
		}
		items := [][]span{
			{{"s", keyStyle}, plain(fmt.Sprintf("  status changes only (%d)", m.movedCount()))},
			{{"a", keyStyle}, plain(fmt.Sprintf("  everything (%d)", m.anyCount()))},
		}
		return m.popup(" Mark read ", nil, items, closeKeys())

	case dialogRefresh:
		if m.widePopups() {
			return m.wideRefreshView()
		}
		return m.refreshSummaryView()

	case dialogCopy:
		var items [][]span
		for _, c := range m.copyItems(is) {
			items = append(items, []span{{c.key, keyStyle}, plain("  " + fit(c.name, 8)), {c.text, muted}})
		}
		return m.popup(" Copy ", nil, items, closeKeys())

	case dialogEdit:
		var items [][]span
		if m.opts.canAssign() {
			items = append(items, []span{{"a", keyStyle}, plain("  assign to me")})
		}
		if m.opts.canTransition() {
			items = append(items, []span{{"s", keyStyle}, plain("  change status")})
		}
		return m.popup(" Edit ",
			card([]span{{"status: ", muted}, status, span{"   assignee: " + assignee, muted}}),
			items,
			closeKeys())

	case dialogAssign:
		return m.popup(" Assign to you ",
			card([]span{{"now: " + assignee, muted}}),
			confirmButtons("Assign", d.confirm),
			confirmKeys())

	case dialogStatus:
		if d.loading {
			return m.popup(" Change status ",
				card([]span{{"now: ", muted}, status}),
				[][]span{{{"loading statuses…", muted}}},
				[]span{{"esc", keyStyle}, {" cancel", muted}})
		}
		next := []span{{"new: ", muted}, {"choose a status", muted}}
		numStyle := keyStyle
		t, chosen := d.chosen()
		if chosen {
			name, to := transitionLabel(t)
			next = []span{{"new: ", muted}, {to, st.statusStyle(t.ToCategory)}}
			if name != "" {
				next = append(next, span{"  (" + name + ")", muted})
			}
		}
		if !chosen && d.needChoice {
			next = []span{{"! choose a status first: j/k or 1-9", st.Needed}}
			numStyle = st.Needed
		}
		items := make([][]span, 0, len(d.transitions))
		for i, t := range d.transitions {
			cursor := "  "
			if i == d.cursor {
				cursor = "> "
			}
			line := []span{{cursor, keyStyle}}
			if i < 9 {
				line = append(line, span{string(rune('1'+i)) + " ", numStyle})
			}
			name, to := transitionLabel(t)
			if name != "" {
				line = append(line, plain(name), span{" to ", muted})
			}
			line = append(line, span{to, st.statusStyle(t.ToCategory)})
			items = append(items, line)
		}
		items = append(items, nil)
		items = append(items, confirmButtons("Move", d.confirm)...)
		return m.popup(" Change status ",
			card([]span{{"now: ", muted}, status}, next),
			items,
			append([]span{{"j/k", keyStyle}, {"/", muted}, {"1-9", keyStyle}, {" choose  ", muted}}, confirmKeys()...))
	}
	return ""
}

func closeKeys() []span {
	return []span{{"esc", st.TitleAccent}, {" close", st.PopupMuted}}
}

// Reversed, not a background: panelLine sets the background. It also shows
// the focus on a terminal without colours.
func confirmButtons(yes string, c confirm) [][]span {
	button := func(label string, focused bool) span {
		style := st.PopupMuted
		if focused {
			style = st.TitleAccent.Reverse(true)
		}
		return span{"[ " + label + " ]", style}
	}
	return [][]span{{button(yes, !c.onCancel), plain("  "), button("Cancel", c.onCancel)}}
}

func confirmKeys() []span {
	keyStyle, muted := st.TitleAccent, st.PopupMuted
	return []span{{"y", keyStyle}, {"/", muted}, {"n", keyStyle}, {"  ", muted}, {"tab", keyStyle}, {" switch  ", muted},
		{"enter", keyStyle}, {"/", muted}, {"space", keyStyle}, {" press  ", muted}, {"esc", keyStyle}, {" cancel", muted}}
}

func (m Model) popup(title string, card, items [][]span, keys []span) string {
	return popupBox(m.width, title, card, items, keys)
}

func popupWidth(width int) int {
	return min(72, max(20, width-2))
}

const maxSummaryLines = 3

// Later summary lines are indented under the summary's start.
func issueLines(issueKey, summary string, popup int) [][]span {
	keyStyle := st.TitleAccent
	indent := ansi.StringWidth(issueKey) + 2
	// The card sits two columns inside the panel and pads two more.
	room := max(10, popup-8-indent)
	wrapped := strings.Split(ansi.Wrap(summary, room, ""), "\n")
	if len(wrapped) > maxSummaryLines {
		wrapped = wrapped[:maxSummaryLines]
		last := maxSummaryLines - 1
		wrapped[last] = ansi.Truncate(wrapped[last]+" …", room, "…")
	}
	lines := [][]span{{{issueKey, keyStyle}, plain("  " + wrapped[0])}}
	for _, w := range wrapped[1:] {
		lines = append(lines, []span{plain(strings.Repeat(" ", indent) + w)})
	}
	return lines
}

func popupBox(width int, title string, card, items [][]span, keys []span) string {
	w := popupWidth(width)
	th := st.th
	fill := lipgloss.NewStyle().Background(th.Panel)
	cardLine := func(spans ...span) string {
		// The card sits inside the panel, two columns in on each side.
		return fill.Render("  ") + panelLine(w-4, 2, th.Card, spans...) + fill.Render("  ")
	}
	blank := panelLine(w, 0, th.Panel)

	lines := []string{fill.Width(w).Align(lipgloss.Center).Render(st.Badge.Render(title)), blank}
	if len(card) > 0 {
		lines = append(lines, cardLine())
		for _, c := range card {
			lines = append(lines, cardLine(c...))
		}
		lines = append(lines, cardLine(), blank)
	}
	for _, it := range items {
		lines = append(lines, panelLine(w, 2, th.Panel, it...))
	}
	if len(items) > 0 {
		lines = append(lines, blank)
	}
	lines = append(lines, panelLine(w, 2, th.Panel, keys...), blank)
	return strings.Join(lines, "\n")
}

func overlay(screen, box string, width, height int) string {
	x := max(0, (width-lipgloss.Width(box))/2)
	y := max(0, (height-lipgloss.Height(box))/2)
	// A Compositor places layers at their X/Y; a bare Layer ignores them.
	comp := lipgloss.NewCompositor(lipgloss.NewLayer(screen), lipgloss.NewLayer(box).X(x).Y(y).Z(1))
	return lipgloss.NewCanvas(width, height).Compose(comp).Render()
}

func (m Model) body() string {
	focused := m.focus == paneDetail
	switch m.arrangement() {
	case arrSplit:
		border := st.Border
		if focused {
			border = st.BorderFocus
		}
		return lipgloss.JoinHorizontal(lipgloss.Top, m.list.view(), border.Render(m.detail.View()))
	case arrPortrait:
		divider := st.Divider
		if focused {
			divider = st.DividerFocus
		}
		return m.list.view() + "\n" + divider.Render(strings.Repeat("─", m.width)) + "\n" + m.detail.View()
	case arrFull:
		return m.detail.View()
	}
	return m.list.view()
}
