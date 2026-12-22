package ui

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"charm.land/lipgloss/v2"

	"github.com/LiquidMonkey/jiraffe/internal/domain"
)

// Narrower detail panes stack the key, summary and meta.
const narrowDetailWidth = 60

// detailChange: my accountId keeps my own comments from counting as new;
// an empty heading means "Since you last looked".
type detailChange struct {
	change          domain.Change
	me, mark, moved string
	heading         string
}

// A nil ch leaves out the "Since you last looked" section and new-comment marks.
func renderDetail(is domain.Issue, a domain.Attention, ch *detailChange, names map[string]string, width int, now time.Time) string {
	wrap := lipgloss.NewStyle().Width(max(10, width))
	var b strings.Builder

	// Narrow panes: summary under the key, status and assignee first (ADR 0006).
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
	if !a.NudgeAt.IsZero() {
		b.WriteString(wrap.Render(st.Stale.Render("you wait on "+nudgeNames(a.NudgeWho, names)+": no comment for "+shortAge(now.Sub(a.NudgeAt)))) + "\n")
	}
	if a.Handled {
		b.WriteString(wrap.Render(st.Faint.Render("marked handled")) + "\n")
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
	desc := numberImages(domain.PlainText(is.Description, names), is.Attachments)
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
	b.WriteString(st.Section.Render(fmt.Sprintf("Comments (%d)", total)))
	b.WriteString("\n")
	if len(comments) == 0 {
		b.WriteString(st.Faint.Render("No comments.") + "\n")
	}

	for i := len(comments) - 1; i >= 0; i-- {
		c := comments[i]
		b.WriteString("\n")
		head := st.CommentHead.Render(c.AuthorName) + " " + st.roleStyle(c.Role).Render("("+c.Role.Label()+")") + st.Faint.Render(" · "+relTime(now, c.Created))
		if ch != nil && ch.change.IsNew(c, ch.me) {
			head = st.Changed.Render(ch.mark+" new") + " " + head
		}
		b.WriteString(wrap.Render(head))
		b.WriteString("\n")
		b.WriteString(wrap.Render(domain.PlainText(c.Body, names)))
		b.WriteString("\n")
	}
	if older := total - len(comments); older > 0 && len(comments) > 0 {
		b.WriteString("\n" + wrap.Render(st.Faint.Render(fmt.Sprintf("%d older comment(s) not loaded; press o to read them in Jira.", older))) + "\n")
	}
	return b.String()
}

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
	if c.New {
		lines = append(lines, mark+"new on this board, assigned to you")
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

// Everyone the loaded board names, so mentions need no extra requests.
func mentionNames(b Board) map[string]string {
	names := map[string]string{}
	for _, is := range b.Issues {
		if is.AssigneeID != "" {
			names[is.AssigneeID] = is.Assignee
		}
		for _, c := range is.Comments {
			if c.AuthorID != "" {
				names[c.AuthorID] = c.AuthorName
			}
		}
	}
	if b.Me != "" {
		names[b.Me] = "you"
	}
	return names
}

func orUnassigned(name string) string {
	if name == "" {
		return "unassigned"
	}
	return name
}

const maxAttachmentKeys = 9

// numberImages numbers "[image: name]" placeholders that match an attachment,
// so the description shows which key opens the image.
func numberImages(text string, atts []domain.Attachment) string {
	for i, a := range atts {
		if i >= maxAttachmentKeys {
			break
		}
		text = strings.ReplaceAll(text, "[image: "+a.Filename+"]", fmt.Sprintf("[image %d: %s]", i+1, a.Filename))
	}
	return text
}

func humanSize(n int64) string {
	switch {
	case n < 1024:
		return fmt.Sprintf("%d B", n)
	case n < 1024*1024:
		return fmt.Sprintf("%d KB", n/1024)
	}
	return fmt.Sprintf("%.1f MB", float64(n)/(1024*1024))
}

// relTime: "just now", "5m ago", "3h ago", "2d ago", or a date beyond 30 days.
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

func nudgeNames(ids []string, names map[string]string) string {
	var out []string
	for _, id := range ids {
		if name := cmp.Or(names[id], "someone"); !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	return strings.Join(out, ", ")
}

func neededReason(a domain.Attention) string {
	if !a.MentionAt.IsZero() {
		return a.MentionBy.Label() + " mentioned you"
	}
	return a.LastBy.Label() + " commented last"
}

// detailKey is the issue key, or "group:<name>" on a group header.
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

func (m *Model) syncDetail() {
	if m.detailOpen && m.detailKey() != m.shownKey {
		m.showDetail(true)
	}
}

func (m *Model) showDetail(toTop bool) {
	r, ok := m.list.current()
	if !ok {
		m.shownKey = ""
		m.detail.SetContent(st.Faint.Render("Nothing selected."))
		return
	}
	m.shownKey = m.detailKey()
	if m.shownKey != m.keepUnread {
		m.keepUnread = ""
	}
	if r.header {
		m.detail.SetContent(renderGroupDetail(r, m.detail.Width()))
	} else {
		// What was marked read since the last load still shows here.
		c, ok := m.read[r.issue.Key]
		if !ok {
			c, ok = m.changed[r.issue.Key]
		}
		var ch *detailChange
		if ok {
			ch = &detailChange{change: c, me: m.board.Me, mark: m.list.mark, moved: m.list.moved}
		}
		m.detail.SetContent(renderDetail(r.issue, m.attn[r.issue.Key], ch, m.names, m.detail.Width(), m.now()))
	}
	if toTop {
		m.detail.GotoTop()
	}
}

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
