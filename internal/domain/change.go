package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"time"
)

// Snapshot of an issue as I last saw it. Summary and description are hashed:
// a change shows, but the old text is not stored.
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
	ChecklistDone  int            `json:"checklist_done,omitempty"`
	ChecklistTotal int            `json:"checklist_total,omitempty"`
	// New: the issue came on the board after an earlier look at it, and I did
	// not read it yet. Set by the store, never by Snap.
	New bool `json:"new,omitempty"`
}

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

// Empty for an empty text.
func textHash(s string) string {
	if s == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:8])
}

// Updated is Jira's updated time when I last saw the issue. Snap is nil for
// entries kept before snapshots existed.
type Seen struct {
	At   time.Time
	Snap *Snapshot
}

// The zero Change means nothing I can see changed.
type Change struct {
	// Unknown: Jira updated the issue, but no snapshot says what changed.
	Unknown bool
	// ForMe: an open issue that became mine since I last looked (ADR 0023),
	// by assignment or, with New, by coming on the board as mine.
	ForMe bool
	New   bool
	// Since is Jira's updated time when I last saw the issue.
	Since time.Time
	// FromCategory is empty when the snapshot did not keep it.
	StatusMoved  bool
	FromStatus   string
	FromCategory StatusCategory
	ToCategory   StatusCategory
	// FromAssignee is empty when it was unassigned.
	Assignee     bool
	FromAssignee string
	Summary      bool
	Description  bool
	// NewComments counts only comments by others.
	NewComments         int
	NewAttachments      []Attachment
	Checklist           bool
	FromDone, FromTotal int
}

// me is my accountId: my own comments are not new. Fields jiraffe does not
// show (rank, sprint, labels) are not compared, so a change to only those is no change.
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
	if me != "" && is.AssigneeID == me && is.StatusCategory != CategoryDone {
		c.New = old.New
		c.ForMe = c.New || c.Assignee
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

// Content: a change other than the status; these get the changed marker.
func (c Change) Content() bool {
	return c.Unknown || c.ForMe || c.Assignee || c.Summary || c.Description ||
		c.NewComments > 0 || len(c.NewAttachments) > 0 || c.Checklist
}

func (c Change) Any() bool { return c.StatusMoved || c.Content() }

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

// -1 back, 1 forward, 0 within one category, without a status change, or
// when a category is unknown.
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

// Finished work came back: the status move most worth seeing.
func (c Change) Reopened() bool {
	return c.StatusMoved && c.FromCategory == CategoryDone && c.ToCategory != CategoryDone
}

// Digest rank, lowest first. needed is the issue's ! marker.
func Interest(c Change, needed bool) int {
	switch {
	case c.Reopened():
		return 0
	case needed:
		return 1
	case c.ForMe:
		return 2
	case c.Content():
		return 3
	case c.Direction() < 0:
		return 4
	case c.StatusMoved:
		return 5
	}
	return 6
}

func (c Change) StatusOnly() bool { return c.StatusMoved && !c.Content() }

func (c Change) IsNew(cm Comment, me string) bool {
	return !c.Since.IsZero() && cm.Created.After(c.Since) && (me == "" || cm.AuthorID != me)
}
