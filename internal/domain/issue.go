// Package domain holds jiraffe's core types and rules. It has no HTTP or UI
// dependencies, so everything in it can be unit-tested in isolation.
package domain

import "time"

// StatusCategory is Jira's fixed, board-independent grouping of statuses.
// Boards name their columns freely; the category is what tells us whether an
// issue is still to do, being worked on, or finished.
type StatusCategory string

const (
	CategoryToDo       StatusCategory = "new"
	CategoryInProgress StatusCategory = "indeterminate"
	CategoryDone       StatusCategory = "done"
)

// Issue is the subset of a Jira issue that jiraffe shows.
type Issue struct {
	Key            string
	Summary        string
	Status         string
	StatusCategory StatusCategory
	// Assignee is the display name, empty when unassigned.
	Assignee string
	Updated  time.Time
}
