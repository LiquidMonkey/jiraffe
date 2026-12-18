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

// Wide popups (docs/adr/0014-wide-popups-with-a-preview.md): on a screen of
// at least splitMinWidth × widePopupMinHeight, a popup with something to
// preview splits in two: the menu or list on the left, a preview of the
// option or issue under the cursor on the right. Smaller screens keep the
// one-column popup unchanged.

// widePopupMinHeight is the least screen height for a wide popup: below it
// the list and the preview get too short to be of use.
const widePopupMinHeight = 24

// widePopups reports whether popups may split in two on this screen.
func (m Model) widePopups() bool {
	return m.width >= splitMinWidth && m.height >= widePopupMinHeight
}

// widePopupLayout is the size of a wide popup and its panes.
type widePopupLayout struct {
	width, height int
	// left and right are the panes' outer widths, borders included.
	left, right int
	// rows is how many content lines a pane holds.
	rows int
}

// widePopupSize lays out a wide popup on a screen width × height: 90% of
// the screen, at most 160 × 50. The left pane takes two fifths, or left
// columns (borders included) when left is above 0 and fits in that.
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

// paneRoom is the text width inside a pane of outer width w: the borders
// and a column of padding on each side.
func paneRoom(w int) int { return max(1, w-4) }

// widePopup draws a wide popup: the left pane with title over the lines,
// the right pane with rightTitle over the pre-rendered preview, scrolled
// down scroll lines, and keys below. Lines above or below the pane are
// counted in its first or last line.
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

// borderedPane draws a bordered box of outer width w with rows content lines and
// title in its top border. Lines are cut or padded to fit.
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

// spanLine renders spans on the terminal background, cut and padded to w.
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

// cursorMark is a list line's cursor column.
func cursorMark(on bool) span {
	if on {
		return span{"> ", st.TitleAccent}
	}
	return span{"  ", st.TitleAccent}
}

// readOptions are the mark-read menu's items in cursor order.
var readOptions = []string{"s", "a"}

// readMenu is the wide mark-read menu's left pane.
func (m Model) readMenu() [][]span {
	keyStyle := st.TitleAccent
	statusOnly := m.dialog.cursor == 0
	return [][]span{
		{cursorMark(statusOnly), {"s", keyStyle}, plain(fmt.Sprintf("  status changes only (%d)", m.movedCount()))},
		{cursorMark(!statusOnly), {"a", keyStyle}, plain(fmt.Sprintf("  everything (%d)", m.anyCount()))},
	}
}

// readLayout lays out the wide mark-read menu: the menu pane fits its
// widest option, so the issues get the room.
func (m Model) readLayout() widePopupLayout {
	menu := 0
	for _, it := range m.readMenu() {
		menu = max(menu, spansWidth(it))
	}
	return widePopupSize(m.width, m.height, menu+4)
}

// wideReadView draws the mark-read menu with, on the right, the issues the
// option under the cursor would mark read.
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

// refreshPreview is the refresh summary's right pane: the issue under the
// cursor as the detail pane draws it, with what changed since the last
// refresh. room is the pane's text width.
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
	return note + renderDetail(it.issue, m.attn[it.issue.Key], ch, room, m.now())
}

// wideRefreshView draws the refresh summary as a list of issues, one line
// each, with the issue under the cursor and what changed on the right. It
// reads and writes no state: the preview marks nothing read.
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

// widePreview is the open wide popup's layout and preview text.
func (m Model) widePreview() (widePopupLayout, string) {
	if m.dialog.kind == dialogRead {
		l := m.readLayout()
		return l, m.readPreview(m.dialog.cursor == 0, paneRoom(l.right))
	}
	l := widePopupSize(m.width, m.height, 0)
	return l, m.refreshPreview(paneRoom(l.right))
}

// previewScrollKeys names the keys that scroll a wide popup's preview:
// the ones that scroll the details from the list (J/K by default).
func (m Model) previewScrollKeys() span {
	first := func(b key.Binding) string {
		if ks := b.Keys(); len(ks) > 0 {
			return ks[0]
		}
		return "?"
	}
	return span{first(m.keys.ScrollDown) + "/" + first(m.keys.ScrollUp), st.TitleAccent}
}

// boundTo reports whether msg is one of b's keys, enabled or not: the
// scroll keys are off on the board while the details are closed, but a
// popup's preview still scrolls with them.
func boundTo(msg tea.KeyPressMsg, b key.Binding) bool {
	return slices.Contains(b.Keys(), msg.String())
}

// scrollPreview handles the keys that scroll a wide popup's preview, and
// reports whether msg was one. The scroll stops at the preview's end.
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

// maxScroll is the furthest a preview scrolls in a pane of rows lines:
// its last line at the bottom.
func maxScroll(preview string, rows int) int {
	return max(0, len(previewLines(preview))-rows)
}

func previewLines(preview string) []string {
	return strings.Split(strings.TrimRight(preview, "\n"), "\n")
}

// spansWidth is the width of a line of spans.
func spansWidth(spans []span) int {
	w := 0
	for _, sp := range spans {
		w += ansi.StringWidth(sp.text)
	}
	return w
}

// readSection is a heading of the mark-read preview and the changes it
// takes.
type readSection struct {
	title string
	match func(domain.Change) bool
}

// readSections are the mark-read preview's sections, in digest order
// (domain.Interest without the waiting-on-me rank).
var readSections = []readSection{
	{"Reopened", domain.Change.Reopened},
	{"Changed", domain.Change.Content},
	{"Moved back", func(c domain.Change) bool { return c.Direction() < 0 }},
	{"Moved forward", func(c domain.Change) bool { return c.Direction() > 0 }},
	{"Status moved", func(c domain.Change) bool { return c.StatusMoved }},
}

// readPreview lists the shown issues that marking read would clear, under
// a heading per kind of change, each issue in the first section it fits:
// its key and what changed, its summary below. statusOnly limits it to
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
			i = 1 // updated in Jira, what changed unknown: a change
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
