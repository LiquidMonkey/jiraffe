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

// Holds the two markers: ! waits on me, then changed.
const rowIndent = 2

// Picked from the list's own width, so a narrow pane beside the details gets
// the narrow layout too (ADR 0006).
type tier int

const (
	tierWide tier = iota
	tierMedium
	tierCompact
	tierStacked
	// For the narrow strip beside zoomed details.
	tierMini
)

// Minimum list width (not terminal width) per tier.
const (
	wideMinWidth    = 100
	mediumMinWidth  = 72
	compactMinWidth = 52
)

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

type row struct {
	header    bool
	group     string // group name, set on headers and issues
	count     int    // headers: issues in the group
	collapsed bool   // headers: group folded
	issue     domain.Issue
	styled    string // issues: attention summary in colour, e.g. "PO 2d ⧖6d"
	needed    bool   // issues: waiting on me
}

type listModel struct {
	rows          []row
	me            string // my accountId, to highlight my issues
	cursor        int
	offset        int // first visible row
	width, height int // height includes the column header line, if any
	focused       bool
	keys          table.KeyMap
	// changed is shared with the model so clearing an entry shows at once. mark
	// is the content-change glyph, moved the status-change one.
	changed     map[string]domain.Change
	mark, moved string
	nerd        bool
	// mini forces tierMini (details zoomed beside the list); noAssignee drops the
	// assignee column (grouped by assignee).
	mini       bool
	noAssignee bool
	// Grouped by column: a status equal to the group's name is left out, so the
	// others stand out.
	statusInHeader bool
	// keyWidth fits the longest issue key in rows.
	keyWidth int
	empty    string
}

func newList(km keymap.Map) listModel {
	return listModel{keys: navKeyMap(km), focused: true}
}

func (l listModel) tier() tier {
	if l.mini {
		return tierMini
	}
	return tierFor(l.width)
}

// Keeps the cursor on the same issue or group header when still present.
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

func (l listModel) hasHeader() bool {
	t := l.tier()
	return t != tierStacked && t != tierMini
}

func (l listModel) bodyLines() int {
	if l.hasHeader() {
		return max(1, l.height-1)
	}
	return max(1, l.height)
}

func (l listModel) rowLines(i int) int {
	if l.tier() == tierStacked && !l.rows[i].header {
		return 2
	}
	return 1
}

// Approximate: stacked rows take two lines. For paging.
func (l listModel) visibleRows() int {
	if l.tier() == tierStacked {
		return max(1, l.bodyLines()/2)
	}
	return l.bodyLines()
}

// Also keeps the list end from leaving blank lines when more rows could show.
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
	for l.offset < l.cursor && l.span(l.offset, l.cursor) > avail {
		l.offset++
	}
	for l.offset > 0 && l.span(l.offset-1, len(l.rows)-1) <= avail {
		l.offset--
	}
}

// Inclusive of to.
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

// dir is 1 or -1; skips group headers; reports whether it moved.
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

// n is 1-based, 0 when the cursor is on a header.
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

// Reports whether the key was used.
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

func (l listModel) current() (row, bool) {
	if l.cursor < 0 || l.cursor >= len(l.rows) {
		return row{}, false
	}
	return l.rows[l.cursor], true
}

func (l listModel) selectedIssue() (domain.Issue, bool) {
	r, ok := l.current()
	if !ok || r.header {
		return domain.Issue{}, false
	}
	return r.issue, true
}

func (l *listModel) cursorToGroup(group string) {
	for i, r := range l.rows {
		if r.header && r.group == group {
			l.cursor = i
			l.clamp()
			return
		}
	}
}

// false when no row shows it.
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

// "new" is read from changed on every draw, so it goes as soon as the issue is read.
func (l listModel) signalCell(r row) string {
	if !l.changed[r.issue.Key].ForMe {
		return r.styled
	}
	return strings.TrimSpace(st.Changed.Render("new") + " " + r.styled)
}

// The summary takes the width the fixed columns leave.
type column struct {
	head  string
	width int
	cell  func(r row) string
	// Dropped by noAssignee.
	assignee bool
}

// A summary minimum of 0 means no summary column.
func (l listModel) columns() ([]column, int) {
	keyCol := column{head: "Key", width: l.keyWidth, cell: func(r row) string { return st.Key.Render(r.issue.Key) }}
	status := func(w int) column {
		return column{head: "Status", width: l.statusWidth(w), cell: func(r row) string { return l.rowStatus(r) }}
	}
	glyph := column{width: l.glyphWidth(), cell: func(r row) string { return l.glyphCell(r.issue) }}
	signal := func(w int) column {
		return column{head: "Signal", width: w, cell: l.signalCell}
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

func (l listModel) summaryWidth(cols []column, minWidth int) int {
	used := rowIndent
	for _, c := range cols {
		used += c.width + 1
	}
	return max(minWidth, l.width-used)
}

// Padded to the list's height so panes beside it line up.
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

func (l listModel) stackedRow(r row) []string {
	is := r.issue
	left := l.markers(r) + st.Key.Render(is.Key) + " " + l.statusGlyph(is) + " " + l.rowStatus(r)
	gap := func(right string) int { return l.width - ansi.StringWidth(left) - ansi.StringWidth(right) }
	right := l.signalCell(r)
	if !l.noAssignee {
		// The signal matters more than who has the issue.
		if both := strings.TrimSpace(right + " " + l.assignee(is, initials)); gap(both) >= 1 {
			right = both
		}
	}
	first := left
	if n := gap(right); n >= 1 {
		first += strings.Repeat(" ", n) + right
	}
	return []string{fit(first, l.width), fit("    "+is.Summary, l.width)}
}

// A status change shows next to the status instead (statusCell, glyphCell).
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

// Reopened (left done) stands out; a move forward is faint.
func movedStyle(c domain.Change) lipgloss.Style {
	switch {
	case c.Reopened():
		return st.Reopened
	case c.Direction() > 0:
		return st.MovedOn
	}
	return st.Moved
}

// A status move always shows.
func (l listModel) rowStatus(r row) string {
	if l.statusInHeader && !l.changed[r.issue.Key].StatusMoved && strings.EqualFold(r.group, r.issue.Status) {
		return ""
	}
	return l.statusCell(r.issue)
}

// After a status change since I last saw the issue: "⇄ Done→To do".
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

// Cap on how much old statuses widen the status column.
const maxMoveExtra = 16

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

// A status move shows as "○→◐", the arrow coloured by direction. With no old
// category, the move mark goes first.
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

// Wider while a shown issue has a status move.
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

// short nil means in full. Highlighted when it is me, a dash when unassigned.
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

func firstName(name string) string {
	if f := strings.Fields(name); len(f) > 0 {
		return f[0]
	}
	return name
}

// First letters of the first and last word; a one-word name gives its first
// two letters.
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

// Adds "…" when truncating, then pads to w.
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
