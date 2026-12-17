package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"time"
)

// Snapshot is what jiraffe remembers of an issue as I last saw it, to tell
// what changed since. Summary and description are kept as hashes: a change
// shows, the old text is not stored.
type Snapshot struct {
	StatusID string `json:"status_id"`
	Status   string `json:"status"`
	// StatusCategory tells which way a status change went; empty in
	// snapshots taken before it was kept.
	StatusCategory StatusCategory `json:"status_category,omitempty"`
	AssigneeID     string         `json:"assignee_id,omitempty"`
	Assignee       string         `json:"assignee,omitempty"`
	Summary        string         `json:"summary"`
	Description    string         `json:"description"`
	Attachments    []string       `json:"attachments,omitempty"` // ids
	// ChecklistDone and ChecklistTotal count the checklist's items.
	ChecklistDone  int `json:"checklist_done,omitempty"`
	ChecklistTotal int `json:"checklist_total,omitempty"`
}

// Snap takes an issue's snapshot.
func Snap(is Issue) Snapshot {
	s := Snapshot{
		StatusID:       is.StatusID,
		Status:         is.Status,
		StatusCategory: is.StatusCategory,
		AssigneeID:     is.AssigneeID,
		Assignee:       is.Assignee,
		Summary:        textHash(is.Summary),
		Description:    textHash(is.Description),
		ChecklistDone:  is.Checklist.Done(),
		ChecklistTotal: is.Checklist.Total,
	}
	for _, a := range is.Attachments {
		s.Attachments = append(s.Attachments, a.ID)
	}
	return s
}

// textHash is a short hash of a text; empty for an empty text.
func textHash(s string) string {
	if s == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:8])
}

// Seen is an issue as I last saw it: Jira's updated time then, and the
// snapshot; Snap is nil for entries kept before snapshots existed.
type Seen struct {
	At   time.Time
	Snap *Snapshot
}

// Change is what changed on an issue since I last saw it. The zero Change
// means nothing I can see changed.
type Change struct {
	// Unknown: Jira updated the issue, but there is no snapshot to say what
	// changed.
	Unknown bool
	// Since is when I last saw the issue (Jira's updated time then).
	Since time.Time
	// StatusMoved is set when the status changed; FromStatus is the old
	// status name. FromCategory and ToCategory are the old and new status
	// categories; FromCategory is empty when the snapshot did not keep it.
	StatusMoved  bool
	FromStatus   string
	FromCategory StatusCategory
	ToCategory   StatusCategory
	// Assignee is set when the assignee changed; FromAssignee is the old
	// name, empty when it was unassigned.
	Assignee     bool
	FromAssignee string
	Summary      bool
	Description  bool
	// NewComments counts comments by others since I last saw the issue.
	NewComments    int
	NewAttachments []Attachment
	// Checklist is set when the checklist counts changed; FromDone and
	// FromTotal are the old counts.
	Checklist           bool
	FromDone, FromTotal int
}

// Diff works out what changed on is since seen. me is my accountId: my own
// comments do not count as new. Fields jiraffe does not show (rank, sprint,
// labels) are not compared, so a change to only those is no change.
func Diff(seen Seen, is Issue, me string) Change {
	c := Change{Since: seen.At}
	if seen.Snap == nil {
		c.Unknown = is.Updated.After(seen.At)
		return c
	}
	old, now := *seen.Snap, Snap(is)
	if old.StatusID != now.StatusID {
		c.StatusMoved, c.FromStatus = true, old.Status
		c.FromCategory, c.ToCategory = old.StatusCategory, is.StatusCategory
	}
	if old.AssigneeID != now.AssigneeID {
		c.Assignee, c.FromAssignee = true, old.Assignee
	}
	c.Summary = old.Summary != now.Summary
	c.Description = old.Description != now.Description
	for _, cm := range is.Comments {
		if c.IsNew(cm, me) {
			c.NewComments++
		}
	}
	for _, a := range is.Attachments {
		if !slices.Contains(old.Attachments, a.ID) {
			c.NewAttachments = append(c.NewAttachments, a)
		}
	}
	// A checklist that disappeared is more likely a failed lookup than a
	// removed checklist, so only a present one is compared.
	if now.ChecklistTotal > 0 && (old.ChecklistDone != now.ChecklistDone || old.ChecklistTotal != now.ChecklistTotal) {
		c.Checklist, c.FromDone, c.FromTotal = true, old.ChecklistDone, old.ChecklistTotal
	}
	return c
}

// Content reports a change other than the status: these get the changed
// marker.
func (c Change) Content() bool {
	return c.Unknown || c.Assignee || c.Summary || c.Description ||
		c.NewComments > 0 || len(c.NewAttachments) > 0 || c.Checklist
}

// Any reports whether anything changed.
func (c Change) Any() bool { return c.StatusMoved || c.Content() }

// categoryStep orders the status categories along the workflow: to do,
// in progress, done. -1 for an unknown category.
func categoryStep(c StatusCategory) int {
	switch c {
	case CategoryToDo:
		return 0
	case CategoryInProgress:
		return 1
	case CategoryDone:
		return 2
	}
	return -1
}

// Direction says which way the status moved by category: -1 back (done
// to in progress, in progress to to do), 1 forward, 0 within one category,
// without a status change, or when a category is unknown.
func (c Change) Direction() int {
	from, to := categoryStep(c.FromCategory), categoryStep(c.ToCategory)
	if !c.StatusMoved || from < 0 || to < 0 || from == to {
		return 0
	}
	if to < from {
		return -1
	}
	return 1
}

// Reopened reports a status that left done: finished work came back,
// the status move most worth seeing.
func (c Change) Reopened() bool {
	return c.StatusMoved && c.FromCategory == CategoryDone && c.ToCategory != CategoryDone
}

// Interest ranks an issue for the digest, lowest first: reopened, then
// waiting on me, then a content change, then a status moved back (in
// progress to to do), then any other status move. needed is the issue's !
// marker.
func Interest(c Change, needed bool) int {
	switch {
	case c.Reopened():
		return 0
	case needed:
		return 1
	case c.Content():
		return 2
	case c.Direction() < 0:
		return 3
	case c.StatusMoved:
		return 4
	}
	return 5
}

// StatusOnly reports a status change and nothing else.
func (c Change) StatusOnly() bool { return c.StatusMoved && !c.Content() }

// IsNew reports whether a comment arrived since I last saw the issue.
func (c Change) IsNew(cm Comment, me string) bool {
	return !c.Since.IsZero() && cm.Created.After(c.Since) && (me == "" || cm.AuthorID != me)
}
