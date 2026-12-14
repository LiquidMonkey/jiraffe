package ui

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/table"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/LiquidMonkey/jiraffe/internal/domain"
)

// Fixed column widths; the summary column takes whatever is left.
const (
	keyWidth      = 10
	statusWidth   = 14
	signalWidth   = 12
	assigneeWidth = 18
	minSummary    = 10
	// rowIndent indents issue rows under their group header.
	rowIndent = 2
)

// row is one line of the list: a group header or an issue.
type row struct {
	header    bool
	group     string // group name, set on headers and issues
	count     int    // headers: issues in the group
	collapsed bool   // headers: group folded
	issue     domain.Issue
	signal    string // issues: attention summary, e.g. "PO 2d ⧖6d"
	styled    string // issues: signal with colours
	needed    bool   // issues: waiting on me
}

// listModel is a scrolling list of grouped issues with a cursor.
type listModel struct {
	rows          []row
	me            string // my accountId, to highlight my issues
	cursor        int
	offset        int // first visible row
	width, height int // height includes the column header line
	focused       bool
	keys          table.KeyMap
	// changed holds the keys of issues changed since I last saw them,
	// shared with the model so clearing one shows at once; mark is the
	// glyph drawn for them.
	changed map[string]bool
	mark    string
}

func newList() listModel {
	km := table.DefaultKeyMap()
	// space folds groups; keep it out of page-down.
	km.PageDown.SetKeys("f", "pgdown")
	return listModel{keys: km, focused: true}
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

// visibleRows is how many rows fit below the column header line.
func (l listModel) visibleRows() int {
	return max(1, l.height-1)
}

// clamp keeps the cursor in range and on screen.
func (l *listModel) clamp() {
	l.cursor = min(max(l.cursor, 0), max(len(l.rows)-1, 0))
	vis := l.visibleRows()
	if l.cursor < l.offset {
		l.offset = l.cursor
	}
	if l.cursor >= l.offset+vis {
		l.offset = l.cursor - vis + 1
	}
	l.offset = min(max(l.offset, 0), max(len(l.rows)-vis, 0))
}

func (l *listModel) move(n int) {
	l.cursor += n
	l.clamp()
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

func (l listModel) summaryWidth() int {
	fixed := rowIndent + keyWidth + statusWidth + signalWidth + assigneeWidth + 4 // 4 gaps
	return max(minSummary, l.width-fixed)
}

// view renders the column header line and the visible rows, padded to the
// list's height so panes beside it line up.
func (l listModel) view() string {
	lines := make([]string, 0, l.height)
	head := strings.Repeat(" ", rowIndent) + cells("Key", "Status", "Signal", "Assignee", "Summary", l.summaryWidth())
	lines = append(lines, st.ColumnHead.Render(fit(head, l.width)))
	if len(l.rows) == 0 {
		lines = append(lines, st.ColumnHead.Render("  nothing to show"))
	}

	end := min(len(l.rows), l.offset+l.visibleRows())
	for i := l.offset; i < end; i++ {
		lines = append(lines, l.renderRow(l.rows[i], i == l.cursor))
	}
	for len(lines) < l.height {
		lines = append(lines, "")
	}
	return strings.Join(lines, "\n")
}

func (l listModel) renderRow(r row, selected bool) string {
	var line string
	if r.header {
		arrow := "▾"
		if r.collapsed {
			arrow = "▸"
		}
		line = st.Group.Render(fit(fmt.Sprintf("%s %s (%d)", arrow, r.group, r.count), l.width))
	} else {
		is := r.issue
		assignee := is.Assignee
		switch {
		case assignee == "":
			assignee = st.Faint.Render("–")
		case is.AssigneeID != "" && is.AssigneeID == l.me:
			assignee = st.Mine.Render(assignee)
		}
		// The indent holds two markers: ! waits on me, then changed.
		needed, changed := " ", " "
		if r.needed {
			needed = st.Needed.Render("!")
		}
		if l.changed[is.Key] {
			changed = st.Changed.Render(l.mark)
		}
		marker := needed + changed
		line = fit(marker+cells(st.Key.Render(is.Key), st.statusStyle(is.StatusCategory).Render(is.Status), r.styled, assignee, is.Summary, l.summaryWidth()), l.width)
	}
	if !selected {
		return line
	}
	if l.focused {
		return st.Cursor.Render(ansi.Strip(line))
	}
	return st.BlurCursor.Render(ansi.Strip(line))
}

// cells lays out the five columns with single-space gaps.
func cells(k, status, signal, assignee, summary string, summaryWidth int) string {
	return fit(k, keyWidth) + " " + fit(status, statusWidth) + " " + fit(signal, signalWidth) + " " +
		fit(assignee, assigneeWidth) + " " + fit(summary, summaryWidth)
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
// attn gives each issue's signal text and whether it waits on me.
func buildRows(groups []domain.Group, isCollapsed func(domain.Group) bool, attn func(domain.Issue) (signal, styled string, needed bool)) []row {
	var rows []row
	for _, g := range groups {
		folded := isCollapsed(g)
		rows = append(rows, row{header: true, group: g.Name, count: len(g.Issues), collapsed: folded})
		if folded {
			continue
		}
		for _, is := range g.Issues {
			signal, styled, needed := attn(is)
			rows = append(rows, row{group: g.Name, issue: is, signal: signal, styled: styled, needed: needed})
		}
	}
	return rows
}
