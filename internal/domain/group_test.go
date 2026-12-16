package domain

import (
	"reflect"
	"testing"
)

// summary is "<group>: <keys>" per group, for compact assertions.
func summary(groups []Group) []string {
	var out []string
	for _, g := range groups {
		s := g.Name + ":"
		for _, is := range g.Issues {
			s += " " + is.Key
		}
		out = append(out, s)
	}
	return out
}

var columns = []Column{
	{Name: "Backlog"},
	{Name: "Nog doen", StatusIDs: []string{"10000"}},
	{Name: "Actief", StatusIDs: []string{"3", "10204"}},
	{Name: "Gereed", StatusIDs: []string{"10001"}},
}

var issues = []Issue{
	{Key: "A-1", StatusID: "10001", StatusCategory: CategoryDone, Assignee: "sam", Parent: "S-1 Search"},
	{Key: "A-2", StatusID: "3", StatusCategory: CategoryInProgress, Assignee: "Alex"},
	{Key: "A-3", StatusID: "10000", StatusCategory: CategoryToDo, Parent: "S-1 Search"},
	{Key: "A-4", StatusID: "999", StatusCategory: CategoryToDo, Assignee: "Alex", Parent: "S-2 accessibility"},
	{Key: "A-5", StatusID: "10204", StatusCategory: CategoryInProgress, Assignee: "sam"},
}

// rankedByParent is in board rank order. A parent on the board heads its
// group and ranks by its own position (S-5 above S-9, although S-9's
// subtasks come first); a parent that is not (S-2) ranks by its first
// subtask.
var rankedByParent = []Issue{
	{Key: "A-1", Parent: "S-9 Story nine"},
	{Key: "S-5"},
	{Key: "A-2", Parent: "S-9 Story nine"},
	{Key: "A-3", Parent: "S-2 Story two"},
	{Key: "S-9"},
	{Key: "A-4", Parent: "S-5 Story five"},
}

// byEpic: T-1's story S-1 is in epic E-1, which is on the board; T-2's
// story is in no epic; T-3's story S-9 is not on the board.
var byEpic = []Issue{
	{Key: "S-1", Epic: "E-1 Search"},
	{Key: "S-4"},
	{Key: "T-1", Parent: "S-1 Story one"},
	{Key: "E-1"},
	{Key: "S-3", Epic: "E-2 Menus"},
	{Key: "T-2", Parent: "S-4 Story four"},
	{Key: "S-2", Epic: "E-1 Search"},
	{Key: "T-3", Parent: "S-9 Story nine"},
}

func TestGroupIssues(t *testing.T) {
	tests := []struct {
		name string
		by   GroupBy
		in   []Issue
		want []string
	}{
		{"column order, empty Backlog skipped, unknown status last", ByColumn, issues,
			[]string{"Nog doen: A-3", "Actief: A-2 A-5", "Gereed: A-1", "Other: A-4"}},
		{"parent in order of first issue, No subtasks last", ByParent, issues,
			[]string{"S-1 Search: A-1 A-3", "S-2 accessibility: A-4", "No subtasks: A-2 A-5"}},
		{"parent on the board heads its group, in board rank order", ByParent, rankedByParent,
			[]string{"S-5 Story five: S-5 A-4", "S-2 Story two: A-3", "S-9 Story nine: S-9 A-1 A-2"}},
		{"epic: subtask follows its story, epic heads its group, No epic last", ByEpic, byEpic,
			[]string{"E-1 Search: E-1 S-1 T-1 S-2", "E-2 Menus: S-3", "No epic: S-4 T-2 T-3"}},
		{"assignee sorted, Unassigned last", ByAssignee, issues,
			[]string{"Alex: A-2 A-4", "sam: A-1 A-5", "Unassigned: A-3"}},
		{"digest drops done", ByColumn, Digest(issues),
			[]string{"Nog doen: A-3", "Actief: A-2 A-5", "Other: A-4"}},
		{"no issues", ByColumn, nil, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := summary(GroupIssues(tt.in, tt.by, columns))
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got  %q\nwant %q", got, tt.want)
			}
		})
	}
}

func TestDigestDoesNotModifyInput(t *testing.T) {
	in := []Issue{{Key: "A-1", StatusCategory: CategoryDone}, {Key: "A-2"}}
	Digest(in)
	if in[0].Key != "A-1" || in[1].Key != "A-2" {
		t.Errorf("input modified: %+v", in)
	}
}
