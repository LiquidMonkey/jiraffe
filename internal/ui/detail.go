package ui

import (
	"fmt"
	"strings"
	"time"

	"charm.land/lipgloss/v2"

	"github.com/LiquidMonkey/jiraffe/internal/domain"
)

// latestComments is how many comments the detail pane shows, newest first.
const latestComments = 3

// narrowDetailWidth: narrower detail panes stack the key, summary and meta.
const narrowDetailWidth = 60

// detailChange is what changed on the shown issue since I last saw it, with
// what renderDetail needs to draw it: my accountId (my comments are not
// new) and the changed and status-changed glyphs. heading titles the
// section; empty means "Since you last looked".
type detailChange struct {
	change          domain.Change
	me, mark, moved string
	heading         string
}

// renderDetail renders one issue for a pane of the given width. ch, when
// set, adds the "Since you last looked" section and marks new comments.
func renderDetail(is domain.Issue, a domain.Attention, ch *detailChange, width int, now time.Time) string {
	wrap := lipgloss.NewStyle().Width(max(10, width))
	var b strings.Builder

	// Narrow panes put the summary under the key and split the meta line,
	// status and assignee first (docs/adr/0006-layout-for-small-terminals.md).
	narrow := width < narrowDetailWidth
	head := st.Key.Bold(true).Render(is.Key) + "  " + st.Title.Render(is.Summary)
	if narrow {
		head = st.Key.Bold(true).Render(is.Key) + "\n" + st.Title.Render(is.Summary)
	}
	b.WriteString(wrap.Render(head))
	b.WriteString("\n")
	if a.Needed {
		b.WriteString(wrap.Render(st.Needed.Render("! waiting on you: "+neededReason(a))) + "\n")
	}
	assignee := orUnassigned(is.Assignee)
	when := "updated " + relTime(now, is.Updated)
	if !is.StatusChanged.IsZero() {
		when += fmt.Sprintf(" · in this status %s", shortAge(a.InStatus))
	}
	meta := st.Faint.Render(fmt.Sprintf("%s · %s · %s", is.Status, assignee, when))
	if narrow {
		meta = st.statusStyle(is.StatusCategory).Render(is.Status) + st.Faint.Render(" · ") + assignee + "\n" + st.Faint.Render(when)
	}
	b.WriteString(wrap.Render(meta))
	b.WriteString("\n\n")
	if ch != nil {
		heading := ch.heading
		if heading == "" {
			heading = "Since you last looked"
		}
		b.WriteString(st.Section.Render(heading))
		b.WriteString("\n")
		for _, line := range changeLines(ch, is) {
			b.WriteString(wrap.Render(line) + "\n")
		}
		b.WriteString("\n")
	}

	b.WriteString(st.Section.Render("Description"))
	b.WriteString("\n")
	desc := numberImages(domain.PlainText(is.Description), is.Attachments)
	if desc == "" {
		desc = st.Faint.Render("No description.")
	}
	b.WriteString(wrap.Render(desc))
	b.WriteString("\n\n")

	if cl := is.Checklist; cl.Total > 0 {
		b.WriteString(st.Section.Render(fmt.Sprintf("Checklist (%d/%d done)", cl.Done(), cl.Total)))
		b.WriteString("\n")
		if cl.UncheckedMandatory > 0 {
			b.WriteString(wrap.Render(st.Needed.Render(fmt.Sprintf("%d required item(s) open", cl.UncheckedMandatory))) + "\n")
		}
		if cl.Items != "" {
			b.WriteString(wrap.Render(cl.Items) + "\n")
		}
		b.WriteString(wrap.Render(st.Faint.Render("Jira does not say which items are ticked; press o to see them.")) + "\n\n")
	}

	if len(is.Attachments) > 0 {
		b.WriteString(st.Section.Render(fmt.Sprintf("Attachments (%d)", len(is.Attachments))))
		b.WriteString("\n")
		for i, a := range is.Attachments {
			num := "  "
			if i < maxAttachmentKeys {
				num = fmt.Sprintf("%d ", i+1)
			}
			b.WriteString(wrap.Render(st.HelpKey.Bold(true).Render(num) + a.Filename + st.Faint.Render(" · "+humanSize(a.Size))))
			b.WriteString("\n")
		}
		b.WriteString(st.Faint.Render("Press a number to open it in the browser.") + "\n\n")
	}

	// The source completes truncated lists with the newest comments, so
	// is.Comments ends with the latest ones; CommentTotal counts them all.
	comments := is.Comments
	total := max(is.CommentTotal, len(comments))
	b.WriteString(st.Section.Render(fmt.Sprintf("Latest comments (%d)", total)))
	b.WriteString("\n")
	if len(comments) == 0 {
		b.WriteString(st.Faint.Render("No comments.") + "\n")
	}

	shown := 0
	for i := len(comments) - 1; i >= 0 && shown < latestComments; i-- {
		c := comments[i]
		b.WriteString("\n")
		head := st.CommentHead.Render(c.AuthorName) + " " + st.roleStyle(c.Role).Render("("+c.Role.Label()+")") + st.Faint.Render(" · "+relTime(now, c.Created))
		if ch != nil && ch.change.IsNew(c, ch.me) {
			head = st.Changed.Render(ch.mark+" new") + " " + head
		}
		b.WriteString(wrap.Render(head))
		b.WriteString("\n")
		b.WriteString(wrap.Render(domain.PlainText(c.Body)))
		b.WriteString("\n")
		shown++
	}
	if older := total - shown; older > 0 && shown > 0 {
		b.WriteString("\n" + st.Faint.Render(fmt.Sprintf("%d older comment(s) not shown", older)) + "\n")
	}
	return b.String()
}

// changeLines lists what changed, one line per field.
func changeLines(ch *detailChange, is domain.Issue) []string {
	c := ch.change
	mark := st.Changed.Render(ch.mark) + " "
	if c.Unknown {
		return []string{mark + "updated in Jira; what changed shows from your next look on"}
	}
	var lines []string
	if c.StatusMoved {
		lines = append(lines, movedStyle(c).Render(ch.moved)+" status: "+c.FromStatus+" → "+st.statusStyle(is.StatusCategory).Render(is.Status))
	}
	if c.Assignee {
		lines = append(lines, mark+"assignee: "+orUnassigned(c.FromAssignee)+" → "+orUnassigned(is.Assignee))
	}
	if c.Summary {
		lines = append(lines, mark+"summary changed")
	}
	if c.Description {
		lines = append(lines, mark+"description changed")
	}
	if c.NewComments > 0 {
		lines = append(lines, mark+fmt.Sprintf("%d new comment(s)", c.NewComments))
	}
	for _, a := range c.NewAttachments {
		lines = append(lines, mark+"attachment added: "+a.Filename)
	}
	if c.Checklist {
		lines = append(lines, mark+fmt.Sprintf("checklist: %d/%d → %d/%d done", c.FromDone, c.FromTotal, is.Checklist.Done(), is.Checklist.Total))
	}
	if len(lines) == 0 {
		lines = append(lines, st.Faint.Render("nothing left: marked read"))
	}
	return lines
}

func orUnassigned(name string) string {
	if name == "" {
		return "unassigned"
	}
	return name
}

// maxAttachmentKeys is how many attachments the number keys can open.
const maxAttachmentKeys = 9

// numberImages adds the attachment number to "[image: name]" placeholders
// whose name matches an attachment, so the description says which key
// opens the image.
func numberImages(text string, atts []domain.Attachment) string {
	for i, a := range atts {
		if i >= maxAttachmentKeys {
			break
		}
		text = strings.ReplaceAll(text, "[image: "+a.Filename+"]", fmt.Sprintf("[image %d: %s]", i+1, a.Filename))
	}
	return text
}

// humanSize formats a byte count as B, KB or MB.
func humanSize(n int64) string {
	switch {
	case n < 1024:
		return fmt.Sprintf("%d B", n)
	case n < 1024*1024:
		return fmt.Sprintf("%d KB", n/1024)
	}
	return fmt.Sprintf("%.1f MB", float64(n)/(1024*1024))
}

// relTime formats t relative to now: "just now", "5m ago", "3h ago",
// "2d ago", or a date beyond 30 days.
func relTime(now, t time.Time) string {
	if t.IsZero() {
		return "unknown"
	}
	d := now.Sub(t)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	case d < 30*24*time.Hour:
		return fmt.Sprintf("%dd ago", int(d.Hours()/24))
	}
	return t.Format("2006-01-02")
}

// neededReason explains why an issue waits on me.
func neededReason(a domain.Attention) string {
	var why []string
	if a.HasComment && a.LastBy != domain.RoleMe {
		why = append(why, a.LastBy.Label()+" commented last")
	}
	if a.Stale {
		why = append(why, "no status change for "+shortAge(a.InStatus))
	}
	return strings.Join(why, ", ")
}

// detailKey identifies what the detail pane should show for the cursor:
// an issue key, or "group:<name>" on a group header.
func (m Model) detailKey() string {
	r, ok := m.list.current()
	switch {
	case !ok:
		return ""
	case r.header:
		return "group:" + r.group
	}
	return r.issue.Key
}

// syncDetail re-renders the detail pane when the cursor moved to another
// issue or group.
func (m *Model) syncDetail() {
	if m.detailOpen && m.detailKey() != m.shownKey {
		m.showDetail(true)
	}
}

// showDetail redraws the detail pane for the row under the cursor,
// optionally scrolling back to the top.
func (m *Model) showDetail(toTop bool) {
	r, ok := m.list.current()
	if !ok {
		m.shownKey = ""
		m.detail.SetContent(st.Faint.Render("Nothing selected."))
		return
	}
	m.shownKey = m.detailKey()
	if r.header {
		m.detail.SetContent(renderGroupDetail(r, m.detail.Width()))
	} else {
		// Showing an issue marks it seen; the detail keeps saying what
		// changed while it stays on screen.
		if c, ok := m.changed[r.issue.Key]; ok {
			m.justSeen = &seenChange{key: r.issue.Key, change: c}
			m.markSeen(r.issue)
		}
		var ch *detailChange
		if m.justSeen != nil && m.justSeen.key == r.issue.Key {
			ch = &detailChange{change: m.justSeen.change, me: m.board.Me, mark: m.list.mark, moved: m.list.moved}
		}
		m.detail.SetContent(renderDetail(r.issue, m.attn[r.issue.Key], ch, m.detail.Width(), m.now()))
	}
	if toTop {
		m.detail.GotoTop()
	}
}

// renderGroupDetail is shown while the cursor is on a group header.
func renderGroupDetail(r row, width int) string {
	wrap := lipgloss.NewStyle().Width(max(10, width))
	state := "open"
	if r.collapsed {
		state = "folded"
	}
	return wrap.Render(st.Group.Render(r.group)) + "\n" +
		wrap.Render(st.Faint.Render(fmt.Sprintf("%d issue(s) · %s", r.count, state))) + "\n\n" +
		st.Faint.Render("Move to an issue to see its details; enter or space folds the group.") + "\n"
}
