package domain

import (
	"slices"
	"strings"
)

// Column is one board column and the statuses mapped onto it.
type Column struct {
	Name      string
	StatusIDs []string
}

// GroupBy selects how issues are grouped.
type GroupBy int

const (
	ByColumn GroupBy = iota
	ByParent
	ByAssignee
)

// String names the grouping for display.
func (g GroupBy) String() string {
	switch g {
	case ByParent:
		return "parent"
	case ByAssignee:
		return "assignee"
	}
	return "column"
}

// ParseGroupBy reads a grouping by its String name; ok is false for an
// unknown name.
func ParseGroupBy(s string) (GroupBy, bool) {
	for _, g := range []GroupBy{ByColumn, ByParent, ByAssignee} {
		if g.String() == s {
			return g, true
		}
	}
	return ByColumn, false
}

// Next cycles column → parent → assignee → column.
func (g GroupBy) Next() GroupBy {
	return (g + 1) % 3
}

// Fallback group names for issues without a value.
const (
	GroupOther      = "Other"
	GroupNoParent   = "No parent"
	GroupUnassigned = "Unassigned"
)

// Group is a named run of issues.
type Group struct {
	Name   string
	Issues []Issue
}

// Digest drops finished issues; the digest view only shows open work.
func Digest(issues []Issue) []Issue {
	return slices.DeleteFunc(slices.Clone(issues), func(i Issue) bool {
		return i.StatusCategory == CategoryDone
	})
}

// GroupIssues groups issues, keeping their input (board rank) order inside
// each group and leaving out empty groups.
//
//   - ByColumn follows the board's column order; issues whose status is on
//     no column go to a trailing "Other" group.
//   - ByParent follows board rank: a parent that is itself in issues ranks
//     where it stands, any other parent where its first child stands.
//   - ByAssignee sorts groups by name.
//   - "No parent" and "Unassigned" come last.
func GroupIssues(issues []Issue, by GroupBy, columns []Column) []Group {
	switch by {
	case ByParent:
		return groupByParent(issues)
	case ByAssignee:
		groups := collectByName(issues, GroupUnassigned, func(i Issue) string { return i.Assignee })
		sortFallbackLast(groups, GroupUnassigned, func(a, b Group) int {
			return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
		})
		return groups
	}
	return groupByColumn(issues, columns)
}

func groupByColumn(issues []Issue, columns []Column) []Group {
	colOf := map[string]int{}
	for ci, c := range columns {
		for _, id := range c.StatusIDs {
			colOf[id] = ci
		}
	}

	buckets := make([][]Issue, len(columns)+1) // last bucket = Other
	for _, is := range issues {
		ci, ok := colOf[is.StatusID]
		if !ok {
			ci = len(columns)
		}
		buckets[ci] = append(buckets[ci], is)
	}

	var groups []Group
	for ci, b := range buckets {
		if len(b) == 0 {
			continue
		}
		name := GroupOther
		if ci < len(columns) {
			name = columns[ci].Name
		}
		groups = append(groups, Group{Name: name, Issues: b})
	}
	return groups
}

func groupByParent(issues []Issue) []Group {
	pos := make(map[string]int, len(issues))
	for i, is := range issues {
		pos[is.Key] = i
	}
	// rank is the parent's own position when it is on the board, else the
	// position of its first child (groups are collected in that order).
	rank := func(g Group) int {
		key, _, _ := strings.Cut(g.Name, " ")
		if p, ok := pos[key]; ok {
			return p
		}
		return pos[g.Issues[0].Key]
	}

	groups := collectByName(issues, GroupNoParent, func(i Issue) string { return i.Parent })
	sortFallbackLast(groups, GroupNoParent, func(a, b Group) int { return rank(a) - rank(b) })
	return groups
}

// collectByName buckets issues by nameOf, in order of first appearance;
// issues with an empty name go to fallback.
func collectByName(issues []Issue, fallback string, nameOf func(Issue) string) []Group {
	index := map[string]int{}
	var groups []Group
	for _, is := range issues {
		name := nameOf(is)
		if name == "" {
			name = fallback
		}
		gi, ok := index[name]
		if !ok {
			gi = len(groups)
			index[name] = gi
			groups = append(groups, Group{Name: name})
		}
		groups[gi].Issues = append(groups[gi].Issues, is)
	}
	return groups
}

// sortFallbackLast sorts groups by cmp, with the fallback group last.
func sortFallbackLast(groups []Group, fallback string, cmp func(a, b Group) int) {
	slices.SortStableFunc(groups, func(a, b Group) int {
		if (a.Name == fallback) != (b.Name == fallback) {
			if a.Name == fallback {
				return 1
			}
			return -1
		}
		return cmp(a, b)
	})
}
