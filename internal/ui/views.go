package ui

import (
	"cmp"
	"fmt"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/LiquidMonkey/jiraffe/internal/domain"
)

// The three views v cycles through, most issues first: all cards, open
// issues, and the digest of what needs me or changed since I last looked
// (docs/adr/0012-views-and-refresh-summary.md).

type viewMode int

const (
	viewAll viewMode = iota
	viewOpen
	viewDigest
)

// viewModes lists the views in v's order.
var viewModes = []viewMode{viewAll, viewOpen, viewDigest}

func (v viewMode) String() string {
	switch v {
	case viewAll:
		return "all"
	case viewDigest:
		return "digest"
	}
	return "open"
}

// parseViewMode reads a view by its String name; unknown names give open.
func parseViewMode(s string) viewMode {
	for _, v := range viewModes {
		if v.String() == s {
			return v
		}
	}
	return viewOpen
}

// next is the view v switches to.
func (v viewMode) next() viewMode {
	return viewModes[(int(v)+1)%len(viewModes)]
}

// includeDone reports whether the view needs finished issues fetched. The
// digest does: a finished issue can get a comment, and an issue that just
// moved to done is a change.
func (v viewMode) includeDone() bool { return v != viewOpen }

// switchView moves to the next view. It fetches again only when the next
// view needs finished issues the loaded board lacks.
func (m Model) switchView() (tea.Model, tea.Cmd) {
	m.view = m.view.next()
	m.saveView()
	if m.view.includeDone() && !m.loadedAll {
		return m.reload()
	}
	m.captureDigest()
	m.rebuild()
	m.syncDetail()
	return m, nil
}

// captureDigest fixes which issues the digest shows and in what order:
// those waiting on me or changed since I last looked, ranked by
// domain.Interest. An issue stays until the next load or view switch, so
// opening it (which marks it read) does not pull it from under the cursor.
func (m *Model) captureDigest() {
	m.digest = map[string]int{}
	if m.view != viewDigest {
		return
	}
	for _, is := range m.board.Issues {
		a, c := m.attn[is.Key], m.changed[is.Key]
		if a.Needed || c.Any() {
			m.digest[is.Key] = domain.Interest(c, a.Needed)
		}
	}
}

// digestIssues keeps the captured digest issues, most interesting first;
// equal ones keep board rank.
func (m Model) digestIssues(issues []domain.Issue) []domain.Issue {
	var out []domain.Issue
	for _, is := range issues {
		if _, ok := m.digest[is.Key]; ok {
			out = append(out, is)
		}
	}
	slices.SortStableFunc(out, func(a, b domain.Issue) int {
		return cmp.Compare(m.digest[a.Key], m.digest[b.Key])
	})
	return out
}

// refreshItem is one entry of the refresh summary: an issue that changed,
// appeared or left between two loads.
type refreshItem struct {
	issue   domain.Issue
	change  domain.Change
	added   bool
	removed bool
}

// rank orders the summary: like the digest, then new issues, then gone.
func (r refreshItem) rank() int {
	switch {
	case r.removed:
		return 7
	case r.added:
		return 6
	}
	return domain.Interest(r.change, false)
}

// refreshChanges compares the board before and after a refresh. Each old
// issue serves as the snapshot, so the summary covers only what happened
// between the two loads, whatever was marked read. me is my accountId: my
// own comments are no news.
func refreshChanges(before, after []domain.Issue, me string) []refreshItem {
	old := make(map[string]domain.Issue, len(before))
	for _, is := range before {
		old[is.Key] = is
	}
	var out []refreshItem
	for _, is := range after {
		o, ok := old[is.Key]
		delete(old, is.Key)
		if !ok {
			out = append(out, refreshItem{issue: is, added: true})
			continue
		}
		snap := domain.Snap(o)
		if c := domain.Diff(domain.Seen{At: o.Updated, Snap: &snap}, is, me); c.Any() {
			out = append(out, refreshItem{issue: is, change: c})
		}
	}
	for _, is := range before {
		if _, gone := old[is.Key]; gone {
			out = append(out, refreshItem{issue: is, removed: true})
		}
	}
	slices.SortStableFunc(out, func(a, b refreshItem) int { return cmp.Compare(a.rank(), b.rank()) })
	return out
}

// showRefreshSummary opens the summary after a refresh, or says nothing
// changed.
func (m *Model) showRefreshSummary(before []domain.Issue) {
	items := refreshChanges(before, m.board.Issues, m.board.Me)
	if len(items) == 0 {
		m.status = "refreshed: nothing changed"
		return
	}
	m.dialog = dialog{kind: dialogRefresh, refresh: items}
}

// handleRefreshSummary moves through the summary; enter jumps to the
// chosen issue, esc closes. Other keys do nothing.
func (m Model) handleRefreshSummary(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	d := &m.dialog
	if m.scrollPreview(msg) {
		return m, nil
	}
	switch k := msg.String(); {
	case isCancel(k):
		m.dialog = dialog{}
	case k == "up" || k == "k":
		d.cursor, d.scroll = max(0, d.cursor-1), 0
	case k == "down" || k == "j":
		d.cursor, d.scroll = min(len(d.refresh)-1, d.cursor+1), 0
	case k == "enter":
		it := d.refresh[d.cursor]
		m.dialog = dialog{}
		switch {
		case it.removed:
			m.status = it.issue.Key + " is no longer on the board"
		case !m.revealIssue(it.issue.Key):
			m.status = fmt.Sprintf("%s is not shown in the %s view", it.issue.Key, m.view)
		default:
			m.syncDetail()
		}
	}
	return m, nil
}

// revealIssue puts the cursor on an issue, unfolding its group when it is
// folded; false when the issue is not in the current view or filter.
func (m *Model) revealIssue(issueKey string) bool {
	if m.list.cursorToIssue(issueKey) {
		return true
	}
	for _, g := range domain.GroupIssues(m.visibleIssues(), m.groupBy, m.board.Columns) {
		if !slices.ContainsFunc(g.Issues, func(is domain.Issue) bool { return is.Key == issueKey }) {
			continue
		}
		m.folded[m.foldKey(g.Name)] = false
		m.rebuild()
		return m.list.cursorToIssue(issueKey)
	}
	return false
}

// refreshSummaryView draws the refresh summary: per issue its key and what
// changed, the summary below it. It scrolls when the list is taller than
// the screen allows.
func (m Model) refreshSummaryView() string {
	d := m.dialog
	keyStyle, muted := st.TitleAccent, st.PopupMuted
	// Title, blanks and the key line take about 7 lines; an item takes 2.
	fits := max(1, (m.height-8)/2)
	first := min(max(0, d.cursor-fits+1), max(0, len(d.refresh)-fits))
	var items [][]span
	if first > 0 {
		items = append(items, []span{{fmt.Sprintf("  ↑ %d more", first), muted}})
	}
	last := min(len(d.refresh), first+fits)
	for i := first; i < last; i++ {
		it := d.refresh[i]
		cursor := "  "
		if i == d.cursor {
			cursor = "> "
		}
		line := append([]span{{cursor, keyStyle}, {it.issue.Key, keyStyle}, plain("  ")}, refreshBrief(it, m.list.moved)...)
		items = append(items, line, []span{{"    " + it.issue.Summary, muted}})
	}
	if rest := len(d.refresh) - last; rest > 0 {
		items = append(items, []span{{fmt.Sprintf("  ↓ %d more", rest), muted}})
	}
	title := fmt.Sprintf(" Since the last refresh: %d ", len(d.refresh))
	return m.popup(title, nil, items,
		[]span{{"j/k", keyStyle}, {" choose  ", muted}, {"enter", keyStyle}, {" go to  ", muted}, {"esc", keyStyle}, {" close", muted}})
}

// refreshBrief says in a few words what happened to an item: the status
// move first, then the other changes.
func refreshBrief(it refreshItem, moved string) []span {
	muted := st.PopupMuted
	switch {
	case it.added:
		return []span{plain("new on the board")}
	case it.removed:
		return []span{{"no longer on the board", muted}}
	}
	c := it.change
	if c.Unknown {
		return []span{{"updated in Jira", muted}}
	}
	var out []span
	sep := func() {
		if len(out) > 0 {
			out = append(out, span{" · ", muted})
		}
	}
	if c.StatusMoved {
		out = append(out,
			span{moved + " ", movedStyle(c)},
			span{c.FromStatus, st.statusStyle(c.FromCategory)},
			span{" → ", muted},
			span{it.issue.Status, st.statusStyle(it.issue.StatusCategory)})
	}
	var words []string
	if c.Assignee {
		words = append(words, "assignee → "+orUnassigned(it.issue.Assignee))
	}
	if c.Summary {
		words = append(words, "summary")
	}
	if c.Description {
		words = append(words, "description")
	}
	if c.NewComments > 0 {
		words = append(words, fmt.Sprintf("%d new comment(s)", c.NewComments))
	}
	if n := len(c.NewAttachments); n > 0 {
		words = append(words, fmt.Sprintf("%d attachment(s)", n))
	}
	if c.Checklist {
		words = append(words, fmt.Sprintf("checklist %d/%d", it.issue.Checklist.Done(), it.issue.Checklist.Total))
	}
	for _, wd := range words {
		sep()
		out = append(out, plain(wd))
	}
	return out
}
