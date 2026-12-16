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

// Transition is a workflow step that moves an issue to another status.
// Jira has no "set status": the allowed transitions depend on the workflow
// and the issue's current status, and a status changes by running one.
type Transition struct {
	ID   string // numeric transition id, sent back to run it
	Name string // the transition's own name, often the target status
	// ToID, To and ToCategory describe the status it leads to.
	ToID       string
	To         string
	ToCategory StatusCategory
}

// Issue is the subset of a Jira issue that jiraffe shows.
type Issue struct {
	Key            string
	Summary        string
	Status         string
	StatusID       string
	StatusCategory StatusCategory
	// Parent names the story of a subtask ("KEY Summary"); empty for any
	// other issue.
	Parent string
	// Epic names the issue's epic ("KEY Summary"), empty when it has none.
	// A subtask's epic is its story's; GroupIssues looks that up.
	Epic string
	// Assignee is the display name, empty when unassigned.
	Assignee   string
	AssigneeID string // Jira accountId, empty when unassigned
	Updated    time.Time
	// StatusChanged is when the status category last changed, i.e. since
	// when the issue is to do / in progress / done. Zero when unknown.
	StatusChanged time.Time
	// Description is raw Jira wiki markup; render it with PlainText.
	Description string
	// Comments holds the comments Jira embedded in the board payload, oldest
	// first. CommentTotal can be larger when Jira truncated the list.
	Comments     []Comment
	CommentTotal int
	// Attachments are the issue's files, in the order Jira lists them.
	Attachments []Attachment
	// Checklist is the checklist app's summary; zero when the issue has
	// no checklist items.
	Checklist Checklist
}

// Checklist summarises an issue's checklist, kept by a Jira app in the
// "checklist" issue property. The property holds counts and the item texts,
// but not which items are ticked.
type Checklist struct {
	Total     int
	Unchecked int
	// UncheckedMandatory counts open items the app marks mandatory; a
	// workflow rule can block a transition until they are ticked. The UI
	// calls them "required".
	UncheckedMandatory int
	// Items is every item's text joined by spaces, as the app stores it.
	Items string
}

// Done is how many items are ticked.
func (c Checklist) Done() int {
	return c.Total - c.Unchecked
}

// Attachment is a file attached to an issue.
type Attachment struct {
	// ID is Jira's numeric attachment id; the Jira client drops attachments
	// whose id is not all digits, so it is safe to put in a URL path.
	ID       string
	Filename string
	MimeType string
	Size     int64 // bytes
}

// Comment is one comment on an issue.
type Comment struct {
	AuthorID   string // Jira accountId
	AuthorName string
	// AuthorType is Jira's accountType: "atlassian" for people, "app" for
	// bots and automation, "customer" for service-desk customers.
	AuthorType string
	// Role is filled in after lookup; RoleUnknown until then.
	Role    Role
	Body    string // raw Jira wiki markup
	Created time.Time
}

// CommentsTruncated reports whether Jira left comments out of the payload.
func (i Issue) CommentsTruncated() bool {
	return i.CommentTotal > len(i.Comments)
}
