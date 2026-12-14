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

var (
	detailKeyStyle     = lipgloss.NewStyle().Bold(true)
	detailMetaStyle    = lipgloss.NewStyle().Faint(true)
	detailSectionStyle = lipgloss.NewStyle().Bold(true).Underline(true)
	commentHeadStyle   = lipgloss.NewStyle().Bold(true)
)

// renderDetail renders one issue for a pane of the given width.
func renderDetail(is domain.Issue, a domain.Attention, width int, now time.Time) string {
	wrap := lipgloss.NewStyle().Width(max(10, width))
	var b strings.Builder

	b.WriteString(wrap.Render(detailKeyStyle.Render(is.Key) + "  " + is.Summary))
	b.WriteString("\n")
	if a.Needed {
		b.WriteString(wrap.Render(neededStyle.Render("! waiting on you: "+neededReason(a))) + "\n")
	}
	assignee := is.Assignee
	if assignee == "" {
		assignee = "unassigned"
	}
	meta := fmt.Sprintf("%s · %s · updated %s", is.Status, assignee, relTime(now, is.Updated))
	if !is.StatusChanged.IsZero() {
		meta += fmt.Sprintf(" · in this status %s", shortAge(a.InStatus))
	}
	b.WriteString(wrap.Render(detailMetaStyle.Render(meta)))
	b.WriteString("\n\n")

	b.WriteString(detailSectionStyle.Render("Description"))
	b.WriteString("\n")
	desc := numberImages(domain.PlainText(is.Description), is.Attachments)
	if desc == "" {
		desc = detailMetaStyle.Render("No description.")
	}
	b.WriteString(wrap.Render(desc))
	b.WriteString("\n\n")

	if cl := is.Checklist; cl.Total > 0 {
		b.WriteString(detailSectionStyle.Render(fmt.Sprintf("Checklist (%d/%d done)", cl.Done(), cl.Total)))
		b.WriteString("\n")
		if cl.UncheckedMandatory > 0 {
			b.WriteString(wrap.Render(neededStyle.Render(fmt.Sprintf("%d mandatory item(s) open", cl.UncheckedMandatory))) + "\n")
		}
		if cl.Items != "" {
			b.WriteString(wrap.Render(cl.Items) + "\n")
		}
		b.WriteString(wrap.Render(detailMetaStyle.Render("Jira does not say which items are ticked; press o to see them.")) + "\n\n")
	}

	if len(is.Attachments) > 0 {
		b.WriteString(detailSectionStyle.Render(fmt.Sprintf("Attachments (%d)", len(is.Attachments))))
		b.WriteString("\n")
		for i, a := range is.Attachments {
			num := "  "
			if i < maxAttachmentKeys {
				num = fmt.Sprintf("%d ", i+1)
			}
			b.WriteString(wrap.Render(detailKeyStyle.Render(num) + a.Filename + detailMetaStyle.Render(" · "+humanSize(a.Size))))
			b.WriteString("\n")
		}
		b.WriteString(detailMetaStyle.Render("Press a number to open it in the browser.") + "\n\n")
	}

	// The source completes truncated lists with the newest comments, so
	// is.Comments ends with the latest ones; CommentTotal counts them all.
	comments := is.Comments
	total := max(is.CommentTotal, len(comments))
	b.WriteString(detailSectionStyle.Render(fmt.Sprintf("Latest comments (%d)", total)))
	b.WriteString("\n")
	if len(comments) == 0 {
		b.WriteString(detailMetaStyle.Render("No comments.") + "\n")
	}

	shown := 0
	for i := len(comments) - 1; i >= 0 && shown < latestComments; i-- {
		c := comments[i]
		b.WriteString("\n")
		b.WriteString(wrap.Render(commentHeadStyle.Render(c.AuthorName) + detailMetaStyle.Render(" ("+c.Role.Label()+") · "+relTime(now, c.Created))))
		b.WriteString("\n")
		b.WriteString(wrap.Render(domain.PlainText(c.Body)))
		b.WriteString("\n")
		shown++
	}
	if older := total - shown; older > 0 && shown > 0 {
		b.WriteString("\n" + detailMetaStyle.Render(fmt.Sprintf("%d older comment(s) not shown", older)) + "\n")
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
		m.detail.SetContent(detailMetaStyle.Render("Nothing selected."))
		return
	}
	m.shownKey = m.detailKey()
	if r.header {
		m.detail.SetContent(renderGroupDetail(r, m.detail.Width()))
	} else {
		m.detail.SetContent(renderDetail(r.issue, m.attn[r.issue.Key], m.detail.Width(), m.now()))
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
	return wrap.Render(detailKeyStyle.Render(r.group)) + "\n" +
		wrap.Render(detailMetaStyle.Render(fmt.Sprintf("%d issue(s) · %s", r.count, state))) + "\n\n" +
		detailMetaStyle.Render("Move to an issue to see its details; enter or space folds the group.") + "\n"
}
