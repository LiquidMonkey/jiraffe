package ui

import (
	"fmt"
	"slices"
	"strings"
	"unicode"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/table"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/LiquidMonkey/jiraffe/internal/domain"
	"github.com/LiquidMonkey/jiraffe/internal/keymap"
)

// rowIndent indents issue rows under their group header; it holds the two
// markers (! waits on me, then changed).
const rowIndent = 2

// tier is how much the list shows per issue. It is picked from the list's
// own width, so a narrow pane beside the details gets the narrow layout
// too (see docs/adr/0006-layout-for-small-terminals.md).
type tier int

const (
	// tierWide: key, status, signal, full assignee, summary.
	tierWide tier = iota
	// tierMedium: shorter status and signal, assignee's first name.
	tierMedium
	// tierCompact: status as a glyph, assignee as initials.
	tierCompact
	// tierStacked: two lines per issue, summary on the second.
	tierStacked
	// tierMini: key, status glyph and signal only; for the narrow strip
	// beside zoomed details.
	tierMini
)

// Smallest list width of each tier.
const (
	wideMinWidth    = 100
	mediumMinWidth  = 72
	compactMinWidth = 52
)

// tierFor picks the tier for a list width.
func tierFor(width int) tier {
	switch {
	case width >= wideMinWidth:
		return tierWide
	case width >= mediumMinWidth:
		return tierMedium
	case width >= compactMinWidth:
		return tierCompact
	}
	return tierStacked
}

// row is one entry of the list: a group header or an issue.
type row struct {
	header    bool
	group     string // group name, set on headers and issues
	count     int    // headers: issues in the group
	collapsed bool   // headers: group folded
	issue     domain.Issue
	styled    string // issues: attention summary in colour, e.g. "PO 2d ⧖6d"
	needed    bool   // issues: waiting on me
}

// listModel is a scrolling list of grouped issues with a cursor.
type listModel struct {
	rows          []row
	me            string // my accountId, to highlight my issues
	cursor        int
	offset        int // first visible row
	width, height int // height includes the column header line, if any
	focused       bool
	keys          table.KeyMap
	// changed holds what changed on issues since I last saw them, shared
	// with the model so clearing one shows at once. mark is the glyph for
	// a content change, moved the one for a status change.
	changed     map[string]domain.Change
	mark, moved string
	// nerd picks Nerd Font status glyphs.
	nerd bool
	// mini forces tierMini (details zoomed beside the list); noAssignee
	// drops the assignee column, as when grouped by assignee.
	mini       bool
	noAssignee bool
	// keyWidth fits the longest issue key in rows.
	keyWidth int
	// empty is what an empty list says.
	empty string
}

func newList(km keymap.Map) listModel {
	return listModel{keys: navKeyMap(km), focused: true}
}

// tier is the list's current layout.
func (l listModel) tier() tier {
	if l.mini {
		return tierMini
	}
	return tierFor(l.width)
}

// setRows replaces the rows, keeping the cursor on the same issue or group
// header when it is still present.
func (l *listModel) setRows(rows []row) {
	var prev row
	hadPrev := l.cursor >= 0 && l.cursor < len(l.rows)
	if hadPrev {
		prev = l.rows[l.cursor]
	}
	l.rows = rows
	l.keyWidth = 3
	for _, r := range rows {
		if !r.header {
			l.keyWidth = max(l.keyWidth, ansi.StringWidth(r.issue.Key))
		}
	}
	l.cursor = 0
	if hadPrev {
		for i, r := range rows {
			// Issues match by key alone: regrouping moves them between groups.
			if r.header == prev.header && (r.header && r.group == prev.group || !r.header && r.issue.Key == prev.issue.Key) {
				l.cursor = i
				break
			}
		}
	}
	l.clamp()
}

func (l *listModel) setSize(width, height int) {
	l.width, l.height = width, height
	l.clamp()
}

// hasHeader reports whether the list draws a column header line.
func (l listModel) hasHeader() bool {
	t := l.tier()
	return t != tierStacked && t != tierMini
}

// bodyLines is how many lines the rows get.
func (l listModel) bodyLines() int {
	if l.hasHeader() {
		return max(1, l.height-1)
	}
	return max(1, l.height)
}

// rowLines is how many lines row i takes.
func (l listModel) rowLines(i int) int {
	if l.tier() == tierStacked && !l.rows[i].header {
		return 2
	}
	return 1
}

// visibleRows is about how many rows fit, for paging.
func (l listModel) visibleRows() int {
	if l.tier() == tierStacked {
		return max(1, l.bodyLines()/2)
	}
	return l.bodyLines()
}

// clamp keeps the cursor in range and on screen, and keeps the end of the
// list from leaving blank lines when it could show more rows.
func (l *listModel) clamp() {
	l.cursor = min(max(l.cursor, 0), max(len(l.rows)-1, 0))
	if len(l.rows) == 0 {
		l.offset = 0
		return
	}
	avail := l.bodyLines()
	l.offset = min(max(l.offset, 0), len(l.rows)-1)
	if l.cursor < l.offset {
		l.offset = l.cursor
	}
	// Scroll down until the cursor row fits.
	for l.offset < l.cursor && l.span(l.offset, l.cursor) > avail {
		l.offset++
	}
	// Pull earlier rows back while everything from offset to the end fits.
	for l.offset > 0 && l.span(l.offset-1, len(l.rows)-1) <= avail {
		l.offset--
	}
}

// span counts the lines of rows from through to, inclusive.
func (l listModel) span(from, to int) int {
	n := 0
	for i := from; i <= to; i++ {
		n += l.rowLines(i)
	}
	return n
}

func (l *listModel) move(n int) {
	l.cursor += n
	l.clamp()
}

// moveIssue moves the cursor to the next (dir 1) or previous (dir -1)
// issue, skipping group headers; it reports whether it moved.
func (l *listModel) moveIssue(dir int) bool {
	for i := l.cursor + dir; i >= 0 && i < len(l.rows); i += dir {
		if !l.rows[i].header {
			l.cursor = i
			l.clamp()
			return true
		}
	}
	return false
}

// position returns the cursor's issue number among the issue rows, from 1,
// and the number of issue rows; 0 when the cursor is on a header.
func (l listModel) position() (n, total int) {
	for i, r := range l.rows {
		if r.header {
			continue
		}
		total++
		if i == l.cursor {
			n = total
		}
	}
	return n, total
}

// update handles navigation keys; it reports whether the key was used.
func (l *listModel) update(msg tea.KeyPressMsg) bool {
	vis := l.visibleRows()
	switch {
	case key.Matches(msg, l.keys.LineUp):
		l.move(-1)
	case key.Matches(msg, l.keys.LineDown):
		l.move(1)
	case key.Matches(msg, l.keys.PageUp):
		l.move(-vis)
	case key.Matches(msg, l.keys.PageDown):
		l.move(vis)
	case key.Matches(msg, l.keys.HalfPageUp):
		l.move(-vis / 2)
	case key.Matches(msg, l.keys.HalfPageDown):
		l.move(vis / 2)
	case key.Matches(msg, l.keys.GotoTop):
		l.move(-len(l.rows))
	case key.Matches(msg, l.keys.GotoBottom):
		l.move(len(l.rows))
	default:
		return false
	}
	return true
}

// current returns the row under the cursor.
func (l listModel) current() (row, bool) {
	if l.cursor < 0 || l.cursor >= len(l.rows) {
		return row{}, false
	}
	return l.rows[l.cursor], true
}

// selectedIssue returns the issue under the cursor, if the cursor is on one.
func (l listModel) selectedIssue() (domain.Issue, bool) {
	r, ok := l.current()
	if !ok || r.header {
		return domain.Issue{}, false
	}
	return r.issue, true
}

// cursorToGroup moves the cursor to the header of the named group.
func (l *listModel) cursorToGroup(group string) {
	for i, r := range l.rows {
		if r.header && r.group == group {
			l.cursor = i
			l.clamp()
			return
		}
	}
}

// cursorToIssue moves the cursor to an issue's row; false when no row
// shows it.
func (l *listModel) cursorToIssue(issueKey string) bool {
	for i, r := range l.rows {
		if !r.header && r.issue.Key == issueKey {
			l.cursor = i
			l.clamp()
			return true
		}
	}
	return false
}

// column is one fixed-width column; the summary takes what is left.
type column struct {
	head  string
	width int
	cell  func(r row) string
	// assignee marks the assignee column, which noAssignee drops.
	assignee bool
}

// columns lists the fixed columns of the current tier, and the summary's
// minimum width (0: no summary column).
func (l listModel) columns() ([]column, int) {
	keyCol := column{head: "Key", width: l.keyWidth, cell: func(r row) string { return st.Key.Render(r.issue.Key) }}
	status := func(w int) column {
		return column{head: "Status", width: l.statusWidth(w), cell: func(r row) string { return l.statusCell(r.issue) }}
	}
	glyph := column{width: l.glyphWidth(), cell: func(r row) string { return l.glyphCell(r.issue) }}
	signal := func(w int) column {
		return column{head: "Signal", width: w, cell: func(r row) string { return r.styled }}
	}
	assignee := func(head string, w int, short func(string) string) column {
		return column{head, w, func(r row) string { return l.assignee(r.issue, short) }, true}
	}

	var cols []column
	summary := 0
	switch l.tier() {
	case tierWide:
		cols = []column{{"Key", max(10, l.keyWidth), keyCol.cell, false}, status(14), signal(12), assignee("Assignee", 18, nil)}
		summary = 10
	case tierMedium:
		cols = []column{keyCol, status(12), signal(11), assignee("Assignee", 10, firstName)}
		summary = 10
	case tierCompact:
		cols = []column{keyCol, glyph, signal(11), assignee("Who", 3, initials)}
		summary = 10
	case tierMini:
		cols = []column{keyCol, glyph, signal(11)}
	}
	if l.noAssignee {
		cols = slices.DeleteFunc(cols, func(c column) bool { return c.assignee })
	}
	return cols, summary
}

// summaryWidth is what the fixed columns leave for the summary.
func (l listModel) summaryWidth(cols []column, minWidth int) int {
	used := rowIndent
	for _, c := range cols {
		used += c.width + 1
	}
	return max(minWidth, l.width-used)
}

// view renders the column header line and the visible rows, padded to the
// list's height so panes beside it line up.
func (l listModel) view() string {
	lines := make([]string, 0, l.height)
	cols, minSummary := l.columns()
	if l.hasHeader() {
		head := strings.Repeat(" ", rowIndent)
		for _, c := range cols {
			head += fit(c.head, c.width) + " "
		}
		if minSummary > 0 {
			head += "Summary"
		}
		lines = append(lines, st.ColumnHead.Render(fit(head, l.width)))
	}
	if len(l.rows) == 0 {
		empty := l.empty
		if empty == "" {
			empty = "nothing to show"
		}
		lines = append(lines, st.ColumnHead.Render("  "+empty))
	}

	for i := l.offset; i < len(l.rows) && len(lines)+l.rowLines(i) <= l.height; i++ {
		lines = append(lines, l.renderRow(l.rows[i], i == l.cursor, cols, minSummary)...)
	}
	for len(lines) < l.height {
		lines = append(lines, "")
	}
	return strings.Join(lines[:max(l.height, 0)], "\n")
}

// renderRow returns the lines of one row: one, or two when stacked.
func (l listModel) renderRow(r row, selected bool, cols []column, minSummary int) []string {
	var lines []string
	switch {
	case r.header:
		arrow := "▾"
		if r.collapsed {
			arrow = "▸"
		}
		lines = []string{st.Group.Render(fit(fmt.Sprintf("%s %s (%d)", arrow, r.group, r.count), l.width))}
	case l.tier() == tierStacked:
		lines = l.stackedRow(r)
	default:
		line := l.markers(r)
		for _, c := range cols {
			line += fit(c.cell(r), c.width) + " "
		}
		if minSummary > 0 {
			line += fit(r.issue.Summary, l.summaryWidth(cols, minSummary))
		}
		lines = []string{fit(line, l.width)}
	}
	if !selected {
		return lines
	}
	cursor := st.BlurCursor
	if l.focused {
		cursor = st.Cursor
	}
	for i, line := range lines {
		lines[i] = cursor.Render(ansi.Strip(line))
	}
	return lines
}

// stackedRow is an issue on two lines: markers, key, status glyph and
// status, with signal and initials on the right; then the summary.
func (l listModel) stackedRow(r row) []string {
	is := r.issue
	left := l.markers(r) + st.Key.Render(is.Key) + " " + l.statusGlyph(is) + " " + l.statusCell(is)
	right := r.styled
	if !l.noAssignee {
		if right != "" {
			right += " "
		}
		right += l.assignee(is, initials)
	}
	gap := l.width - ansi.StringWidth(left) - ansi.StringWidth(right)
	first := left + strings.Repeat(" ", max(1, gap)) + right
	if gap < 1 {
		first = left
	}
	return []string{fit(first, l.width), fit("    "+is.Summary, l.width)}
}

// markers is the two-column indent: ! waits on me, then changed. A status
// change shows next to the status (statusCell, glyphCell).
func (l listModel) markers(r row) string {
	needed, changed := " ", " "
	if r.needed {
		needed = st.Needed.Render("!")
	}
	if l.changed[r.issue.Key].Content() {
		changed = st.Changed.Render(l.mark)
	}
	return needed + changed
}

// movedStyle colours a status move by how interesting it is: reopened
// (left done) stands out, a move forward is faint.
func movedStyle(c domain.Change) lipgloss.Style {
	switch {
	case c.Reopened():
		return st.Reopened
	case c.Direction() > 0:
		return st.MovedOn
	}
	return st.Moved
}

// statusCell is the issue's status; when it changed since I last saw the
// issue, the move mark and the old status go first: "⇄ Done→To do".
func (l listModel) statusCell(is domain.Issue) string {
	now := st.statusStyle(is.StatusCategory).Render(is.Status)
	c := l.changed[is.Key]
	if !c.StatusMoved {
		return now
	}
	from := st.Faint.Render(c.FromStatus)
	if c.FromCategory != "" {
		from = st.statusStyle(c.FromCategory).Render(c.FromStatus)
	}
	return movedStyle(c).Render(l.moved) + " " + from + st.Faint.Render("→") + now
}

// maxMoveExtra caps how much wider the status column gets to show old
// statuses.
const maxMoveExtra = 16

// statusWidth is the status column's width: base, widened up to
// maxMoveExtra so a shown status move fits.
func (l listModel) statusWidth(base int) int {
	w := base
	for _, r := range l.rows {
		if r.header || !l.changed[r.issue.Key].StatusMoved {
			continue
		}
		w = max(w, ansi.StringWidth(l.statusCell(r.issue)))
	}
	return min(w, base+maxMoveExtra)
}

// glyphCell is the status glyph of the tiers without a status name. A
// status move shows as the old glyph, an arrow coloured by direction, and
// the new glyph: "○→◐". With no old category, the move mark goes first.
func (l listModel) glyphCell(is domain.Issue) string {
	now := l.statusGlyph(is)
	c := l.changed[is.Key]
	switch {
	case !c.StatusMoved:
		return now
	case c.FromCategory == "":
		return movedStyle(c).Render(l.moved) + " " + now
	}
	from := l.statusGlyph(domain.Issue{StatusCategory: c.FromCategory})
	return from + movedStyle(c).Render("→") + now
}

// glyphWidth is the glyph column's width: one glyph, wider while a shown
// issue has a status move.
func (l listModel) glyphWidth() int {
	w := 1
	for _, r := range l.rows {
		if r.header || !l.changed[r.issue.Key].StatusMoved {
			continue
		}
		w = max(w, ansi.StringWidth(l.glyphCell(r.issue)))
	}
	return w
}

// statusGlyph is the status category as one coloured glyph.
func (l listModel) statusGlyph(is domain.Issue) string {
	g := StatusToDoGlyph
	switch is.StatusCategory {
	case domain.CategoryInProgress:
		g = StatusInProgressGlyph
	case domain.CategoryDone:
		g = StatusDoneGlyph
	}
	return st.statusStyle(is.StatusCategory).Render(g.For(l.nerd))
}

// assignee is the issue's assignee, shortened by short (nil: in full),
// highlighted when it is me and a dash when unassigned.
func (l listModel) assignee(is domain.Issue, short func(string) string) string {
	name := is.Assignee
	switch {
	case name == "":
		return st.Faint.Render("–")
	case short != nil:
		name = short(name)
	}
	if is.AssigneeID != "" && is.AssigneeID == l.me {
		return st.Mine.Render(name)
	}
	return name
}

// firstName is the first word of a display name.
func firstName(name string) string {
	if f := strings.Fields(name); len(f) > 0 {
		return f[0]
	}
	return name
}

// initials is the first letter of the first and last word of a display
// name, or the first two letters of a one-word name.
func initials(name string) string {
	f := strings.Fields(name)
	switch len(f) {
	case 0:
		return ""
	case 1:
		r := []rune(f[0])
		return strings.ToUpper(string(r[:min(2, len(r))]))
	}
	first, last := []rune(f[0]), []rune(f[len(f)-1])
	return string(unicode.ToUpper(first[0])) + string(unicode.ToUpper(last[0]))
}

// fit truncates s to width w (adding "…") and pads it with spaces to w.
func fit(s string, w int) string {
	if w <= 0 {
		return ""
	}
	s = ansi.Truncate(s, w, "…")
	if pad := w - ansi.StringWidth(s); pad > 0 {
		s += strings.Repeat(" ", pad)
	}
	return s
}

// buildRows turns groups into list rows. isCollapsed decides per group;
// attn gives each issue's coloured signal and whether it waits on me.
func buildRows(groups []domain.Group, isCollapsed func(domain.Group) bool, attn func(domain.Issue) (styled string, needed bool)) []row {
	var rows []row
	for _, g := range groups {
		folded := isCollapsed(g)
		rows = append(rows, row{header: true, group: g.Name, count: len(g.Issues), collapsed: folded})
		if folded {
			continue
		}
		for _, is := range g.Issues {
			styled, needed := attn(is)
			rows = append(rows, row{group: g.Name, issue: is, styled: styled, needed: needed})
		}
	}
	return rows
}
