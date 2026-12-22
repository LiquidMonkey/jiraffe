package domain

import (
	"testing"
	"time"
)

func TestClassify(t *testing.T) {
	r := RoleRules{MyAccountID: "me-1", POGroups: []string{"flink-product-owner"}, InternalPrefixes: []string{"flink-"}}
	tests := []struct {
		name, id, typ string
		groups        []string
		want          Role
	}{
		{"me", "me-1", "atlassian", []string{"flink-backend"}, RoleMe},
		{"bot", "bot-1", "app", nil, RoleBot},
		{"colleague", "c-1", "atlassian", []string{"jira-software-users", "flink-frontend"}, RoleInternal},
		{"flink PO group wins over prefix", "po-1", "atlassian", []string{"flink-product-owner", "confluence-users"}, RolePO},
		{"client without flink group", "x-1", "atlassian", []string{"jira-software-users"}, RolePO},
		{"customer, no groups", "x-2", "customer", nil, RolePO},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := r.Classify(tt.id, tt.typ, tt.groups); got != tt.want {
				t.Errorf("Classify = %v, want %v", got.Label(), tt.want.Label())
			}
		})
	}
}

func TestAssess(t *testing.T) {
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	ago := func(d time.Duration) time.Time { return now.Add(-d) }
	day := 24 * time.Hour
	c := func(role Role, at time.Duration) Comment { return Comment{Role: role, Created: ago(at)} }

	tests := []struct {
		name       string
		is         Issue
		wantLast   Role
		wantStale  bool
		wantNeeded bool
	}{
		{"PO replied on my issue", Issue{AssigneeID: "me", StatusCategory: CategoryInProgress,
			Comments: []Comment{c(RoleMe, 3*day), c(RolePO, day)}}, RolePO, false, true},
		{"unassigned: nobody in particular is asked", Issue{StatusCategory: CategoryToDo,
			Comments: []Comment{c(RoleInternal, day)}}, RoleInternal, false, false},
		{"I replied last", Issue{AssigneeID: "me", StatusCategory: CategoryInProgress,
			Comments: []Comment{c(RolePO, 3*day), c(RoleMe, day)}}, RoleMe, false, false},
		{"bot comment skipped", Issue{AssigneeID: "me", StatusCategory: CategoryInProgress,
			Comments: []Comment{c(RolePO, 3*day), c(RoleBot, day)}}, RolePO, false, true},
		{"someone else's issue is not mine to answer", Issue{AssigneeID: "other", StatusCategory: CategoryInProgress,
			Comments: []Comment{c(RolePO, day)}}, RolePO, false, false},
		{"my stale issue: nobody waits", Issue{AssigneeID: "me", StatusCategory: CategoryInProgress,
			StatusChanged: ago(6 * day)}, RoleUnknown, true, false},
		{"someone else's stale issue is not mine", Issue{AssigneeID: "other", StatusCategory: CategoryInProgress,
			StatusChanged: ago(9 * day)}, RoleUnknown, true, false},
		{"unassigned stale issue is not mine", Issue{StatusCategory: CategoryInProgress,
			StatusChanged: ago(9 * day)}, RoleUnknown, true, false},
		{"just under the stale threshold", Issue{AssigneeID: "me", StatusCategory: CategoryInProgress,
			StatusChanged: ago(5*day - time.Hour)}, RoleUnknown, false, false},
		{"to-do issues never stale", Issue{AssigneeID: "me", StatusCategory: CategoryToDo,
			StatusChanged: ago(30 * day)}, RoleUnknown, false, false},
		{"done issues never needed", Issue{AssigneeID: "me", StatusCategory: CategoryDone,
			Comments: []Comment{c(RolePO, day)}}, RolePO, false, false},
		{"no comments, no status date", Issue{AssigneeID: "me", StatusCategory: CategoryInProgress}, RoleUnknown, false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := Assess(tt.is, "me", 5, time.Time{}, now)
			if a.LastBy != tt.wantLast || a.Stale != tt.wantStale || a.Needed != tt.wantNeeded {
				t.Errorf("got last=%s stale=%v needed=%v, want last=%s stale=%v needed=%v",
					a.LastBy.Label(), a.Stale, a.Needed, tt.wantLast.Label(), tt.wantStale, tt.wantNeeded)
			}
		})
	}
}

func TestAssessInStatus(t *testing.T) {
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	a := Assess(Issue{StatusChanged: now.Add(-50 * time.Hour)}, "me", 5, time.Time{}, now)
	if a.InStatus != 50*time.Hour {
		t.Errorf("InStatus = %v", a.InStatus)
	}
}

func TestAssessFutureStatusDateClampsToZero(t *testing.T) {
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	// Clock skew between Jira and this machine must not give negative ages.
	a := Assess(Issue{StatusChanged: now.Add(time.Hour)}, "me", 5, time.Time{}, now)
	if a.InStatus != 0 {
		t.Errorf("InStatus = %v, want 0", a.InStatus)
	}
}

func TestAssessChecklistOpen(t *testing.T) {
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	open := Checklist{Total: 2, Unchecked: 1}
	tests := []struct {
		name string
		is   Issue
		want bool
	}{
		{"open item on active issue", Issue{StatusCategory: CategoryInProgress, Checklist: open}, true},
		{"open item on to-do issue", Issue{StatusCategory: CategoryToDo, Checklist: open}, true},
		{"done issue ignored", Issue{StatusCategory: CategoryDone, Checklist: open}, false},
		{"all items ticked", Issue{StatusCategory: CategoryInProgress, Checklist: Checklist{Total: 2}}, false},
		{"no checklist", Issue{StatusCategory: CategoryInProgress}, false},
	}
	for _, tt := range tests {
		a := Assess(tt.is, "me", 5, time.Time{}, now)
		if a.ChecklistOpen != tt.want {
			t.Errorf("%s: ChecklistOpen = %v, want %v", tt.name, a.ChecklistOpen, tt.want)
		}
		if a.Needed {
			t.Errorf("%s: a checklist alone must not mark the issue as waiting on me", tt.name)
		}
	}
}

func TestAssessAsk(t *testing.T) {
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	at := func(h int) time.Time { return now.Add(-time.Duration(h) * time.Hour) }
	// h is hours ago.
	c := func(role Role, h int, body string) Comment { return Comment{Role: role, Created: at(h), Body: body} }
	const ask = "[~accountid:me] can you check?"
	tests := []struct {
		name        string
		assignee    string
		comments    []Comment
		handled     time.Time
		needed      bool
		wantHandled bool
		askAt       time.Time
		mentionAt   time.Time
	}{
		{"mention on someone else's issue", "other", []Comment{c(RolePO, 5, ask)}, time.Time{}, true, false, at(5), at(5)},
		{"mention on an unassigned issue", "", []Comment{c(RolePO, 5, ask)}, time.Time{}, true, false, at(5), at(5)},
		{"a mention stays open when others comment after it", "other", []Comment{c(RolePO, 5, ask), c(RoleInternal, 2, "me too")}, time.Time{}, true, false, at(5), at(5)},
		{"my comment answers the mention", "other", []Comment{c(RolePO, 5, ask), c(RoleMe, 2, "yes"), c(RoleInternal, 1, "ok")}, time.Time{}, false, false, time.Time{}, time.Time{}},
		{"my comment answers when my role lookup failed", "other", []Comment{c(RolePO, 5, ask), {AuthorID: "me", Created: at(2)}}, time.Time{}, false, false, time.Time{}, time.Time{}},
		{"mention of someone else", "other", []Comment{c(RolePO, 5, "[~accountid:me-2] hi")}, time.Time{}, false, false, time.Time{}, time.Time{}},
		{"bot mention ignored", "other", []Comment{c(RoleBot, 5, ask)}, time.Time{}, false, false, time.Time{}, time.Time{}},
		{"my issue: newest comment asks, older mention shows", "me", []Comment{c(RolePO, 5, ask), c(RoleInternal, 2, "x")}, time.Time{}, true, false, at(2), at(5)},
		{"handled", "me", []Comment{c(RolePO, 5, "x")}, at(5), false, true, time.Time{}, time.Time{}},
		{"newer comment on my issue after handling", "me", []Comment{c(RolePO, 5, ask), c(RoleInternal, 2, "x")}, at(5), true, false, at(2), time.Time{}},
		{"chatter after handling a mention does not bring it back", "other", []Comment{c(RolePO, 5, ask), c(RoleInternal, 2, "x")}, at(5), false, true, time.Time{}, time.Time{}},
		{"new mention after handling", "other", []Comment{c(RolePO, 5, ask), c(RoleInternal, 2, ask)}, at(5), true, false, at(2), at(2)},
		{"answered after handling is not handled", "me", []Comment{c(RolePO, 5, "x"), c(RoleMe, 1, "done")}, at(5), false, false, time.Time{}, time.Time{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			is := Issue{AssigneeID: tt.assignee, StatusCategory: CategoryInProgress, Comments: tt.comments}
			a := Assess(is, "me", 5, tt.handled, now)
			if a.Needed != tt.needed || a.Handled != tt.wantHandled || !a.AskAt.Equal(tt.askAt) || !a.MentionAt.Equal(tt.mentionAt) {
				t.Errorf("got %+v", a)
			}
			is.StatusCategory = CategoryDone
			if a := Assess(is, "me", 5, tt.handled, now); a.Needed || a.Handled {
				t.Errorf("done issue: got %+v", a)
			}
		})
	}
	// Not logged in as anyone: an empty id must not match unassigned issues.
	if a := Assess(Issue{Comments: []Comment{c(RolePO, 1, ask)}}, "", 5, time.Time{}, now); a.Needed {
		t.Errorf("without an account id: got %+v", a)
	}
}

func TestAssessNudge(t *testing.T) {
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	c := func(author string, days int, body string) Comment {
		role := RoleInternal
		if author == "me" {
			role = RoleMe
		}
		return Comment{AuthorID: author, Role: role, Created: now.Add(-time.Duration(days) * 24 * time.Hour), Body: body}
	}
	const ask = "[~accountid:a] can you check?"
	tests := []struct {
		name     string
		assignee string
		comments []Comment
		want     bool
	}{
		{"no answer for long enough", "me", []Comment{c("me", 5, ask)}, true},
		{"too early", "me", []Comment{c("me", 4, ask)}, false},
		{"answered", "other", []Comment{c("me", 9, ask), c("a", 8, "yes")}, false},
		{"someone else's comment is no answer", "other", []Comment{c("me", 9, ask), c("b", 8, "me too")}, true},
		{"one of two answered", "other", []Comment{c("me", 9, ask+" [~accountid:b]"), c("b", 8, "yes")}, false},
		{"my comment asks nobody", "me", []Comment{c("me", 9, "done")}, false},
		{"my later comment replaces the question", "me", []Comment{c("me", 9, ask), c("me", 8, "never mind")}, false},
		{"I mention only myself", "me", []Comment{c("me", 9, "[~accountid:me] todo")}, false},
		{"my own answer goes first", "me", []Comment{c("me", 9, ask), c("b", 8, "and this?")}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			is := Issue{AssigneeID: tt.assignee, StatusCategory: CategoryInProgress, Comments: tt.comments}
			a := Assess(is, "me", 5, time.Time{}, now)
			if a.NudgeAt.IsZero() == tt.want {
				t.Errorf("got %+v", a)
			}
			is.StatusCategory = CategoryDone
			if a := Assess(is, "me", 5, time.Time{}, now); !a.NudgeAt.IsZero() {
				t.Error("a done issue needs no nudge")
			}
		})
	}
}
