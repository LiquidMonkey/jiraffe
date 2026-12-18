package domain

import (
	"slices"
	"strings"
)

type Column struct {
	Name      string
	StatusIDs []string
}

type GroupBy int

const (
	ByColumn GroupBy = iota
	ByParent
	ByAssignee
	ByEpic
)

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

var groupings = []GroupBy{ByColumn, ByParent, ByEpic, ByAssignee}

func GroupByNames() []string {
	out := make([]string, len(groupings))
	for i, g := range groupings {
		out[i] = g.String()
	}
	return out
}

func ParseGroupBy(s string) (GroupBy, bool) {
	for _, g := range groupings {
		if g.String() == s {
			return g, true
		}
	}
	return ByColumn, false
}

const (
	GroupOther      = "Other"
	GroupNoParent   = "No subtasks"
	GroupNoEpic     = "No epic"
	GroupUnassigned = "Unassigned"
)

type Group struct {
	Name   string
	Issues []Issue
}

func Open(issues []Issue) []Issue {
	return slices.DeleteFunc(slices.Clone(issues), func(i Issue) bool {
		return i.StatusCategory == CategoryDone
	})
}

// Keeps input (board rank) order inside each group; leaves out empty groups.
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

// A subtask gets its story's epic when the story is in issues.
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

// name is "KEY Summary".
func headKey(name string) string {
	key, _, _ := strings.Cut(name, " ")
	return key
}

// An issue whose key heads a group leads that group instead of joining its own head's.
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
	rank := func(g Group) int {
		if p, ok := pos[headKey(g.Name)]; ok {
			return p
		}
		return pos[g.Issues[0].Key]
	}
	sortFallbackLast(groups, fallback, func(a, b Group) int { return rank(a) - rank(b) })
	return groups
}

// Groups in order of first appearance; an empty name goes to fallback.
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
