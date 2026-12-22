package ui

import (
	"fmt"
	"slices"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/LiquidMonkey/jiraffe/internal/domain"
)

// Wide popups (ADR 0014) need at least splitMinWidth × widePopupMinHeight;
// smaller screens keep the one-column popup.

// Below this the list and preview get too short to be of use.
const widePopupMinHeight = 24

func (m Model) widePopups() bool {
	return m.width >= splitMinWidth && m.height >= widePopupMinHeight
}

type widePopupLayout struct {
	width, height int
	// Outer widths, borders included.
	left, right int
	// Content lines per pane.
	rows int
}

// widePopupSize: 90% of the screen, at most 160 × 50. The left pane takes
// two fifths, or left columns (borders included) when left > 0 and fits.
func widePopupSize(width, height, left int) widePopupLayout {
	l := widePopupLayout{width: min(160, width*9/10), height: min(50, height*9/10)}
	l.left = l.width * 2 / 5
	if left > 0 {
		l.left = min(l.left, left)
	}
	l.right = l.width - l.left - 1 // one column between the panes
	// The key line sits below the panes; each pane has a top and bottom border.
	l.rows = max(1, l.height-3)
	return l
}

func paneRoom(w int) int { return max(1, w-4) }

// preview is pre-rendered. Lines above or below the pane are counted in its
// first or last line.
func widePopup(l widePopupLayout, title string, left [][]span, rightTitle, preview string, scroll int, keys []span) string {
	leftLines := make([]string, 0, len(left))
	for _, it := range left {
		leftLines = append(leftLines, spanLine(paneRoom(l.left), it...))
	}
	rightLines := previewLines(preview)
	scroll = min(scroll, maxScroll(preview, l.rows))
	above := scroll
	rightLines = rightLines[scroll:]
	if len(rightLines) > l.rows {
		rest := len(rightLines) - l.rows + 1
		rightLines = append(rightLines[:l.rows-1], st.Faint.Render(fmt.Sprintf("↓ %d more line(s)", rest)))
	}
	if above > 0 && l.rows > 1 {
		rightLines[0] = st.Faint.Render(fmt.Sprintf("↑ %d more line(s)", above+1))
	}
	lp := borderedPane(l.left, l.rows, title, leftLines, st.DividerFocus)
	rp := borderedPane(l.right, l.rows, rightTitle, rightLines, st.Divider)
	gap := strings.TrimSuffix(strings.Repeat(" \n", l.rows+2), "\n")
	body := lipgloss.JoinHorizontal(lipgloss.Top, lp, gap, rp)
	return body + "\n" + spanLine(l.width, keys...)
}

// Lines are cut or padded to fit.
func borderedPane(w, rows int, title string, lines []string, border lipgloss.Style) string {
	b := lipgloss.RoundedBorder()
	room := paneRoom(w)
	badge := st.Badge.Render(ansi.Truncate(title, max(1, w-6), "…"))
	top := border.Render(b.TopLeft+b.Top) + badge +
		border.Render(strings.Repeat(b.Top, max(0, w-3-ansi.StringWidth(badge)))+b.TopRight)
	out := []string{top}
	for i := range rows {
		line := ""
		if i < len(lines) {
			line = ansi.Truncate(lines[i], room, "…")
		}
		pad := strings.Repeat(" ", max(0, room-ansi.StringWidth(line)))
		out = append(out, border.Render(b.Left)+" "+line+pad+" "+border.Render(b.Right))
	}
	out = append(out, border.Render(b.BottomLeft+strings.Repeat(b.Bottom, max(0, w-2))+b.BottomRight))
	return strings.Join(out, "\n")
}

// On the terminal background, cut and padded to w.
func spanLine(w int, spans ...span) string {
	room := w
	var b strings.Builder
	for _, sp := range spans {
		if room <= 0 {
			break
		}
		text := ansi.Truncate(sp.text, room, "…")
		room -= ansi.StringWidth(text)
		b.WriteString(sp.style.Render(text))
	}
	b.WriteString(strings.Repeat(" ", max(0, room)))
	return b.String()
}

func cursorMark(on bool) span {
	if on {
		return span{"> ", st.TitleAccent}
	}
	return span{"  ", st.TitleAccent}
}

// In cursor order.
var readOptions = []string{"s", "a"}

func (m Model) readMenu() [][]span {
	keyStyle := st.TitleAccent
	statusOnly := m.dialog.cursor == 0
	return [][]span{
		{cursorMark(statusOnly), {"s", keyStyle}, plain(fmt.Sprintf("  status changes only (%d)", m.movedCount()))},
		{cursorMark(!statusOnly), {"a", keyStyle}, plain(fmt.Sprintf("  everything (%d)", m.anyCount()))},
	}
}

// The menu pane fits its widest option, so the issues get the room.
func (m Model) readLayout() widePopupLayout {
	menu := 0
	for _, it := range m.readMenu() {
		menu = max(menu, spansWidth(it))
	}
	return widePopupSize(m.width, m.height, menu+4)
}

func (m Model) wideReadView() string {
	keyStyle, muted := st.TitleAccent, st.PopupMuted
	title := "Status changes to mark read"
	if m.dialog.cursor != 0 {
		title = "Changes to mark read"
	}
	l, preview := m.widePreview()
	return widePopup(l, " Mark read ", m.readMenu(), " "+title+" ", preview, m.dialog.scroll,
		[]span{{"j/k", keyStyle}, {" choose  ", muted}, {"enter", keyStyle}, {"/", muted}, {"s", keyStyle}, {"/", muted}, {"a", keyStyle}, {" mark  ", muted}, m.previewScrollKeys(), {" scroll  ", muted}, {"esc", keyStyle}, {" close", muted}})
}

// refreshPreview draws the issue as the detail pane does, with what changed
// since the last refresh. room is the pane's text width.
func (m Model) refreshPreview(room int) string {
	it := m.dialog.refresh[m.dialog.cursor]
	var note string
	var ch *detailChange
	switch {
	case it.added:
		note = st.Changed.Render("new on the board") + "\n\n"
	case it.removed:
		note = st.Faint.Render("no longer on the board: as it was before the refresh") + "\n\n"
	default:
		ch = &detailChange{change: it.change, me: m.board.Me, mark: m.list.mark, moved: m.list.moved, heading: "Since the last refresh"}
	}
	return note + renderDetail(it.issue, m.attn[it.issue.Key], ch, m.names, room, m.now())
}

// Reads and writes no state: the preview marks nothing read.
func (m Model) wideRefreshView() string {
	d := m.dialog
	keyStyle, muted := st.TitleAccent, st.PopupMuted
	l, preview := m.widePreview()
	first := min(max(0, d.cursor-l.rows+1), max(0, len(d.refresh)-l.rows))
	last := min(len(d.refresh), first+l.rows)
	var left [][]span
	for i := first; i < last; i++ {
		it := d.refresh[i]
		left = append(left, append([]span{cursorMark(i == d.cursor), {it.issue.Key, keyStyle}, plain("  ")}, refreshBrief(it, m.list.moved)...))
	}
	title := fmt.Sprintf(" Since the last refresh: %d ", len(d.refresh))
	return widePopup(l, title, left, " "+d.refresh[d.cursor].issue.Key+" ", preview, d.scroll,
		[]span{{"j/k", keyStyle}, {" choose  ", muted}, {"enter", keyStyle}, {" go to  ", muted}, m.previewScrollKeys(), {" scroll  ", muted}, {"esc", keyStyle}, {" close", muted}})
}

func (m Model) widePreview() (widePopupLayout, string) {
	if m.dialog.kind == dialogRead {
		l := m.readLayout()
		return l, m.readPreview(m.dialog.cursor == 0, paneRoom(l.right))
	}
	l := widePopupSize(m.width, m.height, 0)
	return l, m.refreshPreview(paneRoom(l.right))
}

// The keys that scroll the details from the list (J/K by default).
func (m Model) previewScrollKeys() span {
	first := func(b key.Binding) string {
		if ks := b.Keys(); len(ks) > 0 {
			return ks[0]
		}
		return "?"
	}
	return span{first(m.keys.ScrollDown) + "/" + first(m.keys.ScrollUp), st.TitleAccent}
}

// Enabled or not: the scroll keys are off on the board while the details
// are closed, but a popup's preview still scrolls with them.
func boundTo(msg tea.KeyPressMsg, b key.Binding) bool {
	return slices.Contains(b.Keys(), msg.String())
}

// Reports whether msg was a scroll key. The scroll stops at the preview's end.
func (m *Model) scrollPreview(msg tea.KeyPressMsg) bool {
	if !m.widePopups() {
		return false
	}
	switch {
	case boundTo(msg, m.keys.ScrollDown):
		l, preview := m.widePreview()
		m.dialog.scroll = min(m.dialog.scroll+1, maxScroll(preview, l.rows))
	case boundTo(msg, m.keys.ScrollUp):
		m.dialog.scroll = max(0, m.dialog.scroll-1)
	default:
		return false
	}
	return true
}

// maxScroll puts the preview's last line at the bottom of a rows-line pane.
func maxScroll(preview string, rows int) int {
	return max(0, len(previewLines(preview))-rows)
}

func previewLines(preview string) []string {
	return strings.Split(strings.TrimRight(preview, "\n"), "\n")
}

func spansWidth(spans []span) int {
	w := 0
	for _, sp := range spans {
		w += ansi.StringWidth(sp.text)
	}
	return w
}

type readSection struct {
	title string
	match func(domain.Change) bool
}

// In digest order (domain.Interest without the waiting-on-me rank).
var readSections = []readSection{
	{"Reopened", domain.Change.Reopened},
	{"New for you", func(c domain.Change) bool { return c.ForMe }},
	{"Changed", domain.Change.Content},
	{"Moved back", func(c domain.Change) bool { return c.Direction() < 0 }},
	{"Moved forward", func(c domain.Change) bool { return c.Direction() > 0 }},
	{"Status moved", func(c domain.Change) bool { return c.StatusMoved }},
}

// Each issue goes under the first section it fits. statusOnly limits it to
// status moves, as the s option does. room is the pane's text width.
func (m Model) readPreview(statusOnly bool, room int) string {
	keyStyle := st.TitleAccent
	sections := make([][]string, len(readSections))
	for _, is := range m.visibleIssues() {
		c, ok := m.changed[is.Key]
		if !ok || (statusOnly && !c.StatusMoved) {
			continue
		}
		if statusOnly {
			c = domain.Change{StatusMoved: true, FromStatus: c.FromStatus, FromCategory: c.FromCategory, ToCategory: c.ToCategory}
		}
		i := slices.IndexFunc(readSections, func(s readSection) bool { return s.match(c) })
		if i < 0 {
			i = 2 // updated in Jira, what changed unknown: a change
		}
		brief := refreshBrief(refreshItem{issue: is, change: c}, m.list.moved)
		sections[i] = append(sections[i],
			spanLine(room, append([]span{{"  " + is.Key, keyStyle}, plain("  ")}, brief...)...),
			st.Faint.Render("      "+is.Summary))
	}
	var out []string
	for i, lines := range sections {
		if len(lines) == 0 {
			continue
		}
		if len(out) > 0 {
			out = append(out, "")
		}
		out = append(out, st.Section.Render(fmt.Sprintf("%s (%d)", readSections[i].title, len(lines)/2)))
		out = append(out, lines...)
	}
	return strings.Join(out, "\n")
}
