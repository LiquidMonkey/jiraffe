package domain

import (
	"testing"
	"time"
)

func TestDiff(t *testing.T) {
	t0 := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	base := Issue{
		Key: "D-1", Summary: "Fix menu", Description: "h2. Goal", Updated: t0,
		StatusID: "1", Status: "To do", AssigneeID: "acc-a", Assignee: "Alex",
		Attachments: []Attachment{{ID: "10"}},
		Checklist:   Checklist{Total: 4, Unchecked: 2},
		Comments:    []Comment{{AuthorID: "acc-a", Created: t0.Add(-time.Hour)}},
	}
	snap := Snap(base)
	seen := Seen{At: t0, Snap: &snap}

	tests := []struct {
		name   string
		edit   func(*Issue)
		check  func(Change) bool
		status bool // want a status-only change
	}{
		{"nothing visible changed", func(is *Issue) { is.Updated = t0.Add(time.Hour) },
			func(c Change) bool { return !c.Any() }, false},
		{"status only", func(is *Issue) { is.StatusID, is.Status = "3", "Doing" },
			func(c Change) bool { return c.StatusMoved && c.FromStatus == "To do" && !c.Content() }, true},
		{"assignee", func(is *Issue) { is.AssigneeID, is.Assignee = "", "" },
			func(c Change) bool { return c.Assignee && c.FromAssignee == "Alex" }, false},
		{"summary and description", func(is *Issue) { is.Summary, is.Description = "Fix menus", "" },
			func(c Change) bool { return c.Summary && c.Description }, false},
		{"new comment by someone else counts, mine not", func(is *Issue) {
			is.Comments = append(is.Comments,
				Comment{AuthorID: "acc-a", Created: t0.Add(time.Minute)},
				Comment{AuthorID: "acc-me", Created: t0.Add(time.Minute)})
		}, func(c Change) bool { return c.NewComments == 1 }, false},
		{"attachment added", func(is *Issue) { is.Attachments = append(is.Attachments, Attachment{ID: "11", Filename: "x.png"}) },
			func(c Change) bool { return len(c.NewAttachments) == 1 && c.NewAttachments[0].ID == "11" }, false},
		{"checklist ticked", func(is *Issue) { is.Checklist.Unchecked = 1 },
			func(c Change) bool { return c.Checklist && c.FromDone == 2 && c.FromTotal == 4 }, false},
		{"checklist gone is no change (failed lookup)", func(is *Issue) { is.Checklist = Checklist{} },
			func(c Change) bool { return !c.Any() }, false},
		{"status and summary is not status only", func(is *Issue) { is.StatusID, is.Summary = "3", "x" },
			func(c Change) bool { return c.StatusMoved && c.Summary }, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			is := base
			is.Comments = append([]Comment(nil), base.Comments...)
			is.Attachments = append([]Attachment(nil), base.Attachments...)
			tt.edit(&is)
			c := Diff(seen, is, "acc-me")
			if !tt.check(c) || c.StatusOnly() != tt.status {
				t.Errorf("change = %+v", c)
			}
		})
	}
}

func TestDiffWithoutSnapshot(t *testing.T) {
	t0 := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	if c := Diff(Seen{At: t0}, Issue{Updated: t0.Add(time.Second)}, ""); !c.Unknown || !c.Content() {
		t.Errorf("updated without snapshot = %+v, want unknown", c)
	}
	if c := Diff(Seen{At: t0}, Issue{Updated: t0}, ""); c.Any() {
		t.Errorf("not updated without snapshot = %+v, want none", c)
	}
}

// The snapshot keeps hashes, not the text.
func TestSnapStoresNoText(t *testing.T) {
	s := Snap(Issue{Summary: "secret plan", Description: "secret details"})
	if s.Summary == "secret plan" || s.Description == "secret details" || s.Summary == "" {
		t.Errorf("snapshot = %+v", s)
	}
}

func TestStatusDirection(t *testing.T) {
	snapIn := func(cat StatusCategory) *Snapshot {
		s := Snap(Issue{StatusID: "old", Status: "Old", StatusCategory: cat})
		return &s
	}
	tests := []struct {
		name     string
		from, to StatusCategory
		dir      int
		reopened bool
		interest int
	}{
		{"done back to to do", CategoryDone, CategoryToDo, -1, true, 0},
		{"done back to in progress", CategoryDone, CategoryInProgress, -1, true, 0},
		{"in progress back to to do", CategoryInProgress, CategoryToDo, -1, false, 4},
		{"to do forward to done", CategoryToDo, CategoryDone, 1, false, 5},
		{"within one category", CategoryInProgress, CategoryInProgress, 0, false, 5},
		{"old snapshot without category", "", CategoryToDo, 0, false, 5},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			is := Issue{StatusID: "new", Status: "New", StatusCategory: tt.to}
			c := Diff(Seen{Snap: snapIn(tt.from)}, is, "")
			if c.Direction() != tt.dir || c.Reopened() != tt.reopened || Interest(c, false) != tt.interest {
				t.Errorf("direction=%d reopened=%v interest=%d, want %d %v %d",
					c.Direction(), c.Reopened(), Interest(c, false), tt.dir, tt.reopened, tt.interest)
			}
		})
	}
}

func TestInterestOrder(t *testing.T) {
	reopened := Change{StatusMoved: true, FromCategory: CategoryDone, ToCategory: CategoryToDo}
	content := Change{NewComments: 1}
	if !(Interest(reopened, false) < Interest(Change{}, true) &&
		Interest(Change{}, true) < Interest(Change{ForMe: true, Assignee: true}, false) &&
		Interest(Change{ForMe: true, Assignee: true}, false) < Interest(content, false) &&
		Interest(content, false) < Interest(Change{}, false)) {
		t.Error("want reopened, then waiting on me, then new for me, then content, then nothing")
	}
}

func TestDiffForMe(t *testing.T) {
	mine := Issue{Key: "D-1", AssigneeID: "me", StatusCategory: CategoryToDo}
	theirs := Issue{Key: "D-1", AssigneeID: "other", StatusCategory: CategoryToDo}
	done := mine
	done.StatusCategory = CategoryDone
	tests := []struct {
		name    string
		before  Issue
		isNew   bool
		now     Issue
		me      string
		wantNew bool
		wantFor bool
	}{
		{"assigned to me", theirs, false, mine, "me", false, true},
		{"was mine already", mine, false, mine, "me", false, false},
		{"taken from me", mine, false, theirs, "me", false, false},
		{"new on the board and mine", mine, true, mine, "me", true, true},
		{"new on the board, someone else's", theirs, true, theirs, "me", false, false},
		{"new, then assigned to me", theirs, true, mine, "me", true, true},
		{"assigned to me when done", theirs, false, done, "me", false, false},
		{"no account id", Issue{}, true, Issue{}, "", false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			snap := Snap(tt.before)
			snap.New = tt.isNew
			c := Diff(Seen{Snap: &snap}, tt.now, tt.me)
			if c.New != tt.wantNew || c.ForMe != tt.wantFor || (c.ForMe && !c.Content()) {
				t.Errorf("change = %+v", c)
			}
		})
	}
}
