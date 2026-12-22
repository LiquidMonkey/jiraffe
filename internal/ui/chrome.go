package ui

import (
	"cmp"
	"fmt"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Chrome (title, footer, keys overlay, too-small message) gives way by
// priority on narrow terminals (ADR 0006).

const (
	// Below this, jiraffe says what size it needs instead.
	minWidth  = 40
	minHeight = 8
	// Shorter terminals drop the blank line under the title.
	compactChromeHeight = 20
)

// A fresher board needs no note.
const showAgeAfter = 10 * time.Minute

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

// pinned always shows, cut only when even it does not fit.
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

func (m Model) footer() string {
	if m.searching {
		return m.search.View()
	}
	return keyLine(m.width, hintsOf(m.keys.footerKeys(m.detailOpen)), hintsOf(m.keys.pinnedKeys()))
}

// Error texts from Jira or a proxy can hold line breaks, which would push the
// screen past the terminal's height.
func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

func (m Model) titleHead() string {
	return st.Badge.Render(" jiraffe ") + " " + st.Title.Render(m.boardName())
}

// In calendar days, in the user's time zone. A sprint stays active past its
// end until someone closes it.
func daysLeft(now, end time.Time) string {
	date := func(t time.Time) time.Time {
		y, m, d := t.In(now.Location()).Date()
		return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	}
	n := int(date(end).Sub(date(now)).Hours() / 24)
	switch {
	case n == 0:
		return "ends today"
	case n == 1:
		return "1 day left"
	case n == -1:
		return "1 day over"
	case n < 0:
		return fmt.Sprintf("%d days over", -n)
	}
	return fmt.Sprintf("%d days left", n)
}

// When it does not fit, grouping and view go first, then the sprint's days left,
// then counts shorten, then the sprint goes; counts stay.
func (m Model) title() string {
	var sprint, sprintLong, issue, filter, status string
	if m.board.Sprint != "" {
		sprint = st.TitleAccent.Render(m.board.Sprint)
		if !m.board.SprintStarted {
			sprint += st.Faint.Render(" (not started)")
		}
		sprintLong = sprint
		if m.board.SprintStarted && !m.board.SprintEnd.IsZero() {
			sprintLong += st.Faint.Render(" (" + daysLeft(m.now(), m.board.SprintEnd) + ")")
		}
	}
	view := m.view.String()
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
		status = st.Status.Render(oneLine(m.status))
	}
	if m.state == stateLoading {
		status = strings.TrimSpace(strings.TrimSpace(m.spinner.View()) + " " + cmp.Or(status, st.Status.Render("loading…")))
	}
	age := ""
	if m.now().Sub(m.loadedAt) >= showAgeAfter {
		age = st.Faint.Render("loaded " + relTime(m.now(), m.loadedAt))
	}

	n := len(m.visibleIssues())
	count, short := fmt.Sprintf("%d issues", n), fmt.Sprint(n)
	if m.board.More {
		loaded := len(m.board.Issues)
		count, short = fmt.Sprintf("%d of %d+ issues", n, loaded), fmt.Sprintf("%d/%d+", n, loaded)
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
		join(head, sprintLong, issue, views, by, filter, st.Faint.Render(count), changed, age, status),
		join(head, sprintLong, issue, views, filter, st.Faint.Render(count), changed, age, status),
		join(head, sprintLong, issue, filter, st.Faint.Render(count), changed, age, status),
		join(head, sprint, issue, filter, st.Faint.Render(count), changed, age, status),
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

// Groups flow down the columns like a newspaper, so a narrow box gets longer
// rather than cut off.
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

func tooSmall(width, height int) string {
	msg := []string{
		fmt.Sprintf("jiraffe needs at least %d×%d", minWidth, minHeight),
		st.Faint.Render(fmt.Sprintf("now %d×%d · q to quit", width, height)),
	}
	box := lipgloss.NewStyle().Width(width).Align(lipgloss.Center).Render(strings.Join(msg, "\n"))
	return lipgloss.PlaceVertical(height, lipgloss.Center, box)
}

// Backdrop of a popup.
func fade(screen string) string {
	lines := strings.Split(screen, "\n")
	for i, l := range lines {
		lines[i] = st.Faint.Render(ansi.Strip(l))
	}
	return strings.Join(lines, "\n")
}
