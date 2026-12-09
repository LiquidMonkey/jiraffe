package ui

import (
	"charm.land/bubbles/v2/table"

	"github.com/LiquidMonkey/jiraffe/internal/domain"
)

// Fixed column widths; the summary column takes whatever is left.
const (
	keyWidth      = 10
	statusWidth   = 14
	assigneeWidth = 18
	minSummary    = 10
	// cellPadding is the horizontal padding the default table style puts
	// around every cell (1 left + 1 right).
	cellPadding = 2
)

// columns returns the table columns sized for a terminal of the given width.
func columns(width int) []table.Column {
	fixed := keyWidth + statusWidth + assigneeWidth + 4*cellPadding
	return []table.Column{
		{Title: "Key", Width: keyWidth},
		{Title: "Status", Width: statusWidth},
		{Title: "Assignee", Width: assigneeWidth},
		{Title: "Summary", Width: max(minSummary, width-fixed)},
	}
}

// rows converts issues to table rows. The table truncates long cells itself.
func rows(issues []domain.Issue) []table.Row {
	out := make([]table.Row, 0, len(issues))
	for _, is := range issues {
		assignee := is.Assignee
		if assignee == "" {
			assignee = "–"
		}
		out = append(out, table.Row{is.Key, is.Status, assignee, is.Summary})
	}
	return out
}
