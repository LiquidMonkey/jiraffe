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

// rankedByParent is in board rank order. A parent on the board ranks by its
// own position (S-5 above S-9, although S-9's subtasks come first); a parent
// that is not (S-2) ranks by its first subtask.
var rankedByParent = []Issue{
	{Key: "A-1", Parent: "S-9 Story nine"},
	{Key: "S-5"},
	{Key: "A-2", Parent: "S-9 Story nine"},
	{Key: "A-3", Parent: "S-2 Story two"},
	{Key: "S-9"},
	{Key: "A-4", Parent: "S-5 Story five"},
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
		{"parent in order of first issue, No parent last", ByParent, issues,
			[]string{"S-1 Search: A-1 A-3", "S-2 accessibility: A-4", "No parent: A-2 A-5"}},
		{"parent in board rank order, not by name", ByParent, rankedByParent,
			[]string{"S-5 Story five: A-4", "S-2 Story two: A-3", "S-9 Story nine: A-1 A-2", "No parent: S-5 S-9"}},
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

func TestGroupByNextCycles(t *testing.T) {
	g := ByColumn
	var seen []string
	for range 4 {
		seen = append(seen, g.String())
		g = g.Next()
	}
	if want := []string{"column", "parent", "assignee", "column"}; !reflect.DeepEqual(seen, want) {
		t.Errorf("cycle = %v, want %v", seen, want)
	}
}
