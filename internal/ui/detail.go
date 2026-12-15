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

// renderDetail renders one issue for a pane of the given width.
// changed adds a line saying Jira updated it since I last looked.
func renderDetail(is domain.Issue, a domain.Attention, changed bool, width int, now time.Time) string {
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
	if changed {
		b.WriteString(wrap.Render(st.Changed.Render("changed since you last looked")) + "\n")
	}
	assignee := is.Assignee
	if assignee == "" {
		assignee = "unassigned"
	}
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
			b.WriteString(wrap.Render(st.Needed.Render(fmt.Sprintf("%d mandatory item(s) open", cl.UncheckedMandatory))) + "\n")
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
		b.WriteString(wrap.Render(st.CommentHead.Render(c.AuthorName) + " " + st.roleStyle(c.Role).Render("("+c.Role.Label()+")") + st.Faint.Render(" · "+relTime(now, c.Created))))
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
		m.renderDetail(true)
	}
}

// renderDetail redraws the detail pane for the row under the cursor,
// optionally scrolling back to the top.
func (m *Model) renderDetail(toTop bool) {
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
		// Showing an issue marks it seen; the detail keeps saying it
		// changed while it stays on screen.
		if m.changed[r.issue.Key] {
			m.justSeen = r.issue.Key
			m.markSeen(r.issue)
		}
		m.detail.SetContent(renderDetail(r.issue, m.attn[r.issue.Key], m.justSeen == r.issue.Key, m.detail.Width(), m.now()))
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
