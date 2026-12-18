package domain

import (
	"slices"
	"strings"
	"time"
)

type Role int

const (
	RoleUnknown Role = iota
	RoleMe
	RoleInternal
	RolePO
	RoleBot
)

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

// Jira Cloud hides other users' emails, so roles come from group membership.
type RoleRules struct {
	MyAccountID string
	// Checked before InternalPrefixes: POs may sit in a group with the internal prefix.
	POGroups         []string
	InternalPrefixes []string
}

// Anyone not me, not a bot and in no PO or internal group counts as PO: an outside party.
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

type Attention struct {
	// LastBy/LastAt: newest comment by a person, bots skipped. HasComment is false when none.
	HasComment bool
	LastBy     Role
	LastAt     time.Time
	// InStatus: time in the current status category; zero when unknown.
	InStatus time.Duration
	// Stale: in progress and unmoved for staleDays.
	Stale bool
	// ChecklistOpen: unfinished issue with unticked checklist items.
	ChecklistOpen bool
	// Needed (waiting on me): someone else commented last on an issue that is
	// mine or unassigned, or my own in-progress issue went stale.
	Needed bool
}

// Comment roles must be filled in already.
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
