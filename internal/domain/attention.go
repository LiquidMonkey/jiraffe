package domain

import (
	"slices"
	"strings"
	"time"
)

// Role is how a commenter relates to me.
type Role int

const (
	RoleUnknown Role = iota
	RoleMe
	RoleInternal
	RolePO
	RoleBot
)

// Label is the short form shown in the list.
func (r Role) Label() string {
	switch r {
	case RoleMe:
		return "me"
	case RoleInternal:
		return "INT"
	case RolePO:
		return "PO"
	case RoleBot:
		return "bot"
	}
	return "?"
}

// RoleRules classify Jira users. Jira Cloud hides other users' emails, so
// classification uses group membership.
type RoleRules struct {
	MyAccountID string
	// POGroups mark product owners; checked before InternalPrefixes because
	// POs may sit in a group that also has the internal prefix.
	POGroups         []string
	InternalPrefixes []string
}

// Classify returns the role of a user. Anyone who is not me, not a bot and
// in no PO or internal group is treated as PO: an outside party.
func (r RoleRules) Classify(accountID, accountType string, groups []string) Role {
	switch {
	case accountID != "" && accountID == r.MyAccountID:
		return RoleMe
	case accountType == "app":
		return RoleBot
	}
	for _, g := range groups {
		if slices.Contains(r.POGroups, g) {
			return RolePO
		}
	}
	for _, g := range groups {
		for _, p := range r.InternalPrefixes {
			if strings.HasPrefix(g, p) {
				return RoleInternal
			}
		}
	}
	return RolePO
}

// Attention summarises what an issue needs from me.
type Attention struct {
	// LastBy and LastAt describe the newest comment by a person (bots are
	// skipped); HasComment is false when there is none.
	HasComment bool
	LastBy     Role
	LastAt     time.Time
	// InStatus is how long the issue has been in its current status
	// category; zero when unknown.
	InStatus time.Duration
	// Stale is true for in-progress issues that have not moved for the
	// configured number of days.
	Stale bool
	// ChecklistOpen is true for unfinished issues with unticked checklist
	// items.
	ChecklistOpen bool
	// Needed is true when the issue is waiting on me: someone else
	// commented last on an issue that is mine or unassigned, or my own
	// in-progress issue went stale.
	Needed bool
}

// Assess computes the attention signals for one issue. Comment roles must be
// filled in already.
func Assess(is Issue, me string, staleDays int, now time.Time) Attention {
	var a Attention
	for i := len(is.Comments) - 1; i >= 0; i-- {
		c := is.Comments[i]
		if c.Role == RoleBot {
			continue
		}
		a.HasComment, a.LastBy, a.LastAt = true, c.Role, c.Created
		break
	}

	if !is.StatusChanged.IsZero() {
		a.InStatus = max(now.Sub(is.StatusChanged), 0)
	}
	a.Stale = is.StatusCategory == CategoryInProgress &&
		!is.StatusChanged.IsZero() &&
		a.InStatus >= time.Duration(staleDays)*24*time.Hour

	a.ChecklistOpen = is.StatusCategory != CategoryDone && is.Checklist.Unchecked > 0

	mine := me != "" && is.AssigneeID == me
	unassigned := is.AssigneeID == ""
	waiting := a.HasComment && a.LastBy != RoleMe
	a.Needed = is.StatusCategory != CategoryDone &&
		(waiting && (mine || unassigned) || mine && a.Stale)
	return a
}
