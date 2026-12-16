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
	ByEpic
)

// String names the grouping for display.
func (g GroupBy) String() string {
	switch g {
	case ByParent:
		return "parent"
	case ByAssignee:
		return "assignee"
	case ByEpic:
		return "epic"
	}
	return "column"
}

// groupings lists every GroupBy.
var groupings = []GroupBy{ByColumn, ByParent, ByEpic, ByAssignee}

// GroupByNames returns the String names of every grouping.
func GroupByNames() []string {
	out := make([]string, len(groupings))
	for i, g := range groupings {
		out[i] = g.String()
	}
	return out
}

// ParseGroupBy reads a grouping by its String name; ok is false for an
// unknown name.
func ParseGroupBy(s string) (GroupBy, bool) {
	for _, g := range groupings {
		if g.String() == s {
			return g, true
		}
	}
	return ByColumn, false
}

// Fallback group names for issues without a value.
const (
	GroupOther      = "Other"
	GroupNoParent   = "No subtasks"
	GroupNoEpic     = "No epic"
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
//   - ByParent groups subtasks by story, ByEpic issues by epic (a subtask
//     by its story's epic). A story or epic that is itself in issues heads
//     its own group as the first row. Groups follow board rank: a head on
//     the board ranks where it stands, any other where its first issue
//     stands.
//   - ByAssignee sorts groups by name.
//   - "No subtasks", "No epic" and "Unassigned" come last.
func GroupIssues(issues []Issue, by GroupBy, columns []Column) []Group {
	switch by {
	case ByParent:
		return groupByHead(issues, GroupNoParent, func(i Issue) string { return i.Parent })
	case ByEpic:
		return groupByHead(issues, GroupNoEpic, epicOf(issues))
	case ByAssignee:
		return groupByAssignee(issues)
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

func groupByAssignee(issues []Issue) []Group {
	groups := collectByName(issues, GroupUnassigned, func(i Issue) string { return i.Assignee })
	sortFallbackLast(groups, GroupUnassigned, func(a, b Group) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return groups
}

// epicOf returns an issue's epic, for a subtask its story's when the story
// is in issues.
func epicOf(issues []Issue) func(Issue) string {
	epics := make(map[string]string, len(issues))
	for _, is := range issues {
		epics[is.Key] = is.Epic
	}
	return func(i Issue) string {
		if i.Epic != "" || i.Parent == "" {
			return i.Epic
		}
		return epics[headKey(i.Parent)]
	}
}

// headKey is the issue key of a "KEY Summary" head name.
func headKey(name string) string {
	key, _, _ := strings.Cut(name, " ")
	return key
}

// groupByHead groups issues by headOf, a "KEY Summary" name. An issue whose
// key heads a group leads that group instead of joining its own head's.
func groupByHead(issues []Issue, fallback string, headOf func(Issue) string) []Group {
	pos := make(map[string]int, len(issues))
	for i, is := range issues {
		pos[is.Key] = i
	}
	heads := map[string]string{}
	for _, is := range issues {
		if h := headOf(is); h != "" {
			heads[headKey(h)] = h
		}
	}

	groups := collectByName(issues, fallback, func(i Issue) string {
		if h, ok := heads[i.Key]; ok {
			return h
		}
		return headOf(i)
	})
	for gi, g := range groups {
		k := headKey(g.Name)
		if hi := slices.IndexFunc(g.Issues, func(i Issue) bool { return i.Key == k }); hi > 0 {
			head := g.Issues[hi]
			copy(g.Issues[1:hi+1], g.Issues[:hi])
			groups[gi].Issues[0] = head
		}
	}
	// rank is the head's own position when it is on the board, else the
	// position of the group's first issue.
	rank := func(g Group) int {
		if p, ok := pos[headKey(g.Name)]; ok {
			return p
		}
		return pos[g.Issues[0].Key]
	}
	sortFallbackLast(groups, fallback, func(a, b Group) int { return rank(a) - rank(b) })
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
		aLast, bLast := a.Name == fallback, b.Name == fallback
		if aLast == bLast {
			return cmp(a, b)
		}
		if aLast {
			return 1
		}
		return -1
	})
}
