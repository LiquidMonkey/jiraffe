package ui

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// The chrome is everything around the panes: the title line, the footer,
// the keys overlay and the too-small message. Each gives way by priority
// when the terminal is narrow (docs/adr/0006-layout-for-small-terminals.md).

const (
	// minWidth and minHeight are the smallest terminal jiraffe draws in;
	// below it shows what it needs instead.
	minWidth  = 40
	minHeight = 8
	// compactChromeHeight: shorter terminals drop the blank line under the
	// title.
	compactChromeHeight = 20
)

// hint is one key and what it does, for a footer line.
type hint struct{ key, desc string }

func hintsOf(bindings []key.Binding) []hint {
	var out []hint
	for _, b := range bindings {
		if b.Enabled() {
			out = append(out, hint{b.Help().Key, b.Help().Desc})
		}
	}
	return out
}

func (h hint) render() string {
	return st.HelpKey.Render(h.key) + " " + st.HelpDesc.Render(h.desc)
}

// keyLine renders hints from the left, as many as fit, and pinned at the
// right end; pinned always shows, cut only when even it does not fit.
func keyLine(width int, hints, pinned []hint) string {
	const gap = "  "
	right := make([]string, len(pinned))
	for i, h := range pinned {
		right[i] = h.render()
	}
	pin := strings.Join(right, gap)
	room := width - ansi.StringWidth(pin) - len(gap)
	if room < 0 {
		return fit(pin, width)
	}
	var left []string
	used := 0
	for _, h := range hints {
		w := ansi.StringWidth(h.key) + 1 + ansi.StringWidth(h.desc)
		if len(left) > 0 {
			w += len(gap)
		}
		if used+w > room {
			break
		}
		left = append(left, h.render())
		used += w
	}
	line := strings.Join(left, gap)
	return line + strings.Repeat(" ", max(len(gap), width-used-ansi.StringWidth(pin))) + pin
}

// footer is the search input while searching, else one line of keys.
func (m Model) footer() string {
	if m.searching {
		return m.search.View()
	}
	return keyLine(m.width, hintsOf(m.keys.footerKeys(m.detailOpen)), hintsOf(m.keys.pinnedKeys()))
}

// titleHead is the jiraffe badge and the board name.
func (m Model) titleHead() string {
	return st.Badge.Render(" jiraffe ") + " " + st.Title.Render(m.boardName())
}

// title is the top line: board, sprint, view, grouping and counts. When it
// does not fit, the grouping and the view go first, then the counts get
// shorter, then the sprint goes; the counts stay.
func (m Model) title() string {
	var sprint, issue, filter, status string
	if m.board.Sprint != "" {
		sprint = st.TitleAccent.Render(m.board.Sprint)
		if !m.board.SprintStarted {
			sprint += st.Faint.Render(" (not started)")
		}
	}
	view := "digest"
	if m.showAll {
		view = "all cards"
	}
	if m.neededOnly {
		view += " (needs me)"
	}
	if m.arrangement() == arrFull {
		if n, total := m.list.position(); n > 0 {
			issue = st.Faint.Render("issue ") + st.Title.Render(fmt.Sprint(n)) + st.Faint.Render(fmt.Sprintf("/%d", total))
		}
	}
	if m.query != "" {
		filter = st.TitleAccent.Render(fmt.Sprintf("filter %q", m.query))
	}
	if m.status != "" {
		status = st.Status.Render(m.status)
	}

	n := len(m.visibleIssues())
	count, short := fmt.Sprintf("%d issues", n), fmt.Sprint(n)
	if m.board.Total > len(m.board.Issues) {
		count, short = fmt.Sprintf("%d of %d issues", n, m.board.Total), fmt.Sprintf("%d/%d", n, m.board.Total)
	}
	changed, changedShort := "", ""
	if c := m.changedCount(); c > 0 {
		changed = st.Changed.Render(fmt.Sprintf("%d changed", c))
		changedShort = st.Changed.Render(fmt.Sprintf("%s%d", m.list.mark, c))
	}
	if c := m.movedCount(); c > 0 {
		moved := st.Moved.Render(fmt.Sprintf("%s%d", m.list.moved, c))
		changed = strings.TrimSpace(changed + " " + st.Moved.Render(fmt.Sprintf("%d moved", c)))
		changedShort = strings.TrimSpace(changedShort + " " + moved)
	}

	join := func(parts ...string) string {
		var keep []string
		for _, p := range parts {
			if p != "" {
				keep = append(keep, p)
			}
		}
		return strings.Join(keep, st.Faint.Render(" · "))
	}
	head := m.titleHead()
	by := st.Faint.Render("by " + m.groupBy.String())
	views := st.Faint.Render(view)
	candidates := []string{
		join(head, sprint, issue, views, by, filter, st.Faint.Render(count), changed, status),
		join(head, sprint, issue, views, filter, st.Faint.Render(count), changed, status),
		join(head, sprint, issue, filter, st.Faint.Render(count), changed, status),
		join(head, sprint, issue, filter, st.Faint.Render(short), changedShort, status),
		join(head, issue, filter, st.Faint.Render(short), changedShort, status),
	}
	for _, c := range candidates {
		if ansi.StringWidth(c) <= m.width {
			return c
		}
	}
	return fit(candidates[len(candidates)-1], m.width)
}

// keysBox is the keys overlay: every enabled binding, grouped by purpose,
// in as many columns as fit. Groups flow down the columns like a
// newspaper, so a narrow box gets longer rather than cut off.
func keysBox(width, height int, groups []keyGroup) string {
	box := keysBoxOf(width, groups)
	// Too tall: drop the Move group first, since arrows need no help.
	if lipgloss.Height(box) > height && len(groups) > 1 {
		box = keysBoxOf(width, groups[1:])
	}
	if lines := strings.Split(box, "\n"); len(lines) > height {
		box = strings.Join(lines[:max(height, 1)], "\n")
	}
	return box
}

func keysBoxOf(width int, groups []keyGroup) string {
	// cell is one line of a column: a group title, a key, or a gap.
	type cell struct{ title, key, desc string }
	var blocks [][]cell
	keyW, colW := 0, 0
	for _, g := range groups {
		block := []cell{{title: g.title}}
		for _, b := range g.bindings {
			if !b.Enabled() {
				continue
			}
			h := b.Help()
			block = append(block, cell{key: h.Key, desc: h.Desc})
			keyW = max(keyW, ansi.StringWidth(h.Key))
		}
		if len(block) > 1 {
			blocks = append(blocks, block)
		}
	}
	total := 0
	for _, block := range blocks {
		total += len(block) + 1
		for _, c := range block {
			colW = max(colW, ansi.StringWidth(c.title), keyW+1+ansi.StringWidth(c.desc))
		}
	}
	// Each column is colW plus a two-space gap; the panel pads two a side.
	w := min(width-2, max(24, len(blocks)*(colW+2)+4))
	perRow := min(len(blocks), max(1, (w-4)/(colW+2)))

	// Fill columns in order, each up to about an equal share of the lines.
	target := (total + perRow - 1) / perRow
	cols := [][]cell{nil}
	for _, block := range blocks {
		last := len(cols) - 1
		if len(cols[last]) > 0 && len(cols[last])+len(block) > target && len(cols) < perRow {
			cols = append(cols, nil)
			last++
		}
		if len(cols[last]) > 0 {
			cols[last] = append(cols[last], cell{})
		}
		cols[last] = append(cols[last], block...)
	}
	rows := 0
	for _, c := range cols {
		rows = max(rows, len(c))
	}

	th := st.th
	blank := panelLine(w, 0, th.Panel)
	fill := lipgloss.NewStyle().Background(th.Panel)
	lines := []string{fill.Width(w).Align(lipgloss.Center).Render(st.Badge.Render(" Keys ")), blank}
	for r := range rows {
		var line []span
		for _, col := range cols {
			var c cell
			if r < len(col) {
				c = col[r]
			}
			switch {
			case c.title != "":
				line = append(line, span{fit(c.title, colW+2), st.TitleAccent})
			case c.key != "":
				line = append(line, span{fit(c.key, keyW) + " ", st.HelpKey}, plain(fit(c.desc, colW-keyW-1)+"  "))
			default:
				line = append(line, plain(strings.Repeat(" ", colW+2)))
			}
		}
		lines = append(lines, panelLine(w, 2, th.Panel, line...))
	}
	lines = append(lines, blank, panelLine(w, 2, th.Panel, closeKeys()...), blank)
	return strings.Join(lines, "\n")
}

// tooSmall says what size jiraffe needs, centred in the terminal.
func tooSmall(width, height int) string {
	msg := []string{
		fmt.Sprintf("jiraffe needs at least %d×%d", minWidth, minHeight),
		st.Faint.Render(fmt.Sprintf("now %d×%d · q to quit", width, height)),
	}
	box := lipgloss.NewStyle().Width(width).Align(lipgloss.Center).Render(strings.Join(msg, "\n"))
	return lipgloss.PlaceVertical(height, lipgloss.Center, box)
}

// fade draws a screen faint and without colours, as the backdrop of a
// popup.
func fade(screen string) string {
	lines := strings.Split(screen, "\n")
	for i, l := range lines {
		lines[i] = st.Faint.Render(ansi.Strip(l))
	}
	return strings.Join(lines, "\n")
}
