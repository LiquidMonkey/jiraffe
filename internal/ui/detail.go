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

// commentState is what the detail pane knows about an issue's comments
// beyond the board payload.
type commentState struct {
	comments []domain.Comment // full list once fetched, oldest first
	loading  bool
	err      error
}

// renderDetail renders one issue for a pane of the given width.
func renderDetail(is domain.Issue, a domain.Attention, cs commentState, width int, now time.Time) string {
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
	desc := domain.PlainText(is.Description)
	if desc == "" {
		desc = detailMetaStyle.Render("No description.")
	}
	b.WriteString(wrap.Render(desc))
	b.WriteString("\n\n")

	comments := is.Comments
	total := is.CommentTotal
	if cs.comments != nil {
		comments = cs.comments
		total = max(total, len(cs.comments))
	}
	b.WriteString(detailSectionStyle.Render(fmt.Sprintf("Latest comments (%d)", total)))
	b.WriteString("\n")
	switch {
	case cs.loading:
		b.WriteString(detailMetaStyle.Render("loading comments…") + "\n")
	case cs.err != nil:
		b.WriteString(wrap.Render(detailMetaStyle.Render("could not load all comments: "+cs.err.Error())) + "\n")
	}
	if len(comments) == 0 && !cs.loading {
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
