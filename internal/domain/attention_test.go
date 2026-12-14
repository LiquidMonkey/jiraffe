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
		{"internal replied on unassigned issue", Issue{StatusCategory: CategoryToDo,
			Comments: []Comment{c(RoleInternal, day)}}, RoleInternal, false, true},
		{"I replied last", Issue{AssigneeID: "me", StatusCategory: CategoryInProgress,
			Comments: []Comment{c(RolePO, 3*day), c(RoleMe, day)}}, RoleMe, false, false},
		{"bot comment skipped", Issue{AssigneeID: "me", StatusCategory: CategoryInProgress,
			Comments: []Comment{c(RolePO, 3*day), c(RoleBot, day)}}, RolePO, false, true},
		{"someone else's issue is not mine to answer", Issue{AssigneeID: "other", StatusCategory: CategoryInProgress,
			Comments: []Comment{c(RolePO, day)}}, RolePO, false, false},
		{"my active issue stale", Issue{AssigneeID: "me", StatusCategory: CategoryInProgress,
			StatusChanged: ago(6 * day)}, RoleUnknown, true, true},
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
			a := Assess(tt.is, "me", 5, now)
			if a.LastBy != tt.wantLast || a.Stale != tt.wantStale || a.Needed != tt.wantNeeded {
				t.Errorf("got last=%s stale=%v needed=%v, want last=%s stale=%v needed=%v",
					a.LastBy.Label(), a.Stale, a.Needed, tt.wantLast.Label(), tt.wantStale, tt.wantNeeded)
			}
		})
	}
}

func TestAssessInStatus(t *testing.T) {
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	a := Assess(Issue{StatusChanged: now.Add(-50 * time.Hour)}, "me", 5, now)
	if a.InStatus != 50*time.Hour {
		t.Errorf("InStatus = %v", a.InStatus)
	}
}

func TestAssessFutureStatusDateClampsToZero(t *testing.T) {
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	// Clock skew between Jira and this machine must not give negative ages.
	a := Assess(Issue{StatusChanged: now.Add(time.Hour)}, "me", 5, now)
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
		a := Assess(tt.is, "me", 5, now)
		if a.ChecklistOpen != tt.want {
			t.Errorf("%s: ChecklistOpen = %v, want %v", tt.name, a.ChecklistOpen, tt.want)
		}
		if a.Needed {
			t.Errorf("%s: a checklist alone must not mark the issue as waiting on me", tt.name)
		}
	}
}
