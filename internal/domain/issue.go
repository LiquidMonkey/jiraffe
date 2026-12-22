// Package domain holds jiraffe's core types and rules. It has no HTTP or UI
// dependencies, so everything in it can be unit-tested in isolation.
package domain

import "time"

// Jira's fixed, board-independent status grouping. Boards name columns freely;
// only the category tells to do / in progress / done.
type StatusCategory string

const (
	CategoryToDo       StatusCategory = "new"
	CategoryInProgress StatusCategory = "indeterminate"
	CategoryDone       StatusCategory = "done"
)

// Jira has no "set status": the allowed transitions depend on the workflow
// and the current status, and a status changes by running one.
type Transition struct {
	ID         string // numeric transition id, sent back to run it
	Name       string // the transition's own name, often the target status
	ToID       string
	To         string
	ToCategory StatusCategory
}

type Issue struct {
	ID             string // Jira's numeric id; empty when it was not a number
	Key            string
	Summary        string
	Status         string
	StatusID       string
	StatusCategory StatusCategory
	// Parent: a subtask's story ("KEY Summary"); empty for other issues.
	Parent string
	// Epic is "KEY Summary" or empty. A subtask's epic is its story's; GroupIssues looks that up.
	Epic string
	// Assignee is the display name.
	Assignee   string
	AssigneeID string // Jira accountId, empty when unassigned
	Updated    time.Time
	// StatusChanged: when the status category last changed; zero when unknown.
	StatusChanged time.Time
	// Raw Jira wiki markup; render with PlainText.
	Description string
	// Comments embedded in the board payload, oldest first. CommentTotal can be
	// larger when Jira truncated the list.
	Comments     []Comment
	CommentTotal int
	Attachments  []Attachment
	// Zero when the issue has no checklist items.
	Checklist Checklist
}

// From a Jira app's "checklist" issue property. It holds counts and item
// texts, but not which items are ticked.
type Checklist struct {
	Total     int
	Unchecked int
	// A workflow rule can block a transition until mandatory items are ticked.
	// The UI calls them "required".
	UncheckedMandatory int
	// Every item's text joined by spaces, as the app stores it.
	Items string
}

func (c Checklist) Done() int {
	return c.Total - c.Unchecked
}

type Attachment struct {
	// The Jira client drops attachments whose id is not all digits, so ID is
	// safe in a URL path.
	ID       string
	Filename string
	MimeType string
	Size     int64 // bytes
}

type Comment struct {
	AuthorID   string // Jira accountId
	AuthorName string
	// Jira accountType: "atlassian" people, "app" bots/automation, "customer" service-desk.
	AuthorType string
	// RoleUnknown until filled in after lookup.
	Role    Role
	Body    string // raw Jira wiki markup
	Created time.Time
}

func (i Issue) CommentsTruncated() bool {
	return i.CommentTotal > len(i.Comments)
}
