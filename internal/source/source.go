// Package source loads a board for the UI: it scopes the fetch (active
// sprint or whole board), completes truncated comment lists and resolves
// commenter roles.
package source

import (
	"context"
	"sync"

	"github.com/LiquidMonkey/jiraffe/internal/config"
	"github.com/LiquidMonkey/jiraffe/internal/domain"
	"github.com/LiquidMonkey/jiraffe/internal/jira"
	"github.com/LiquidMonkey/jiraffe/internal/ui"
)

// Source adapts the Jira client to ui.Source for one board. Board metadata
// (type, active sprint, columns, my account) and commenter roles are fetched
// once and reused on reloads.
type Source struct {
	client    *jira.Client
	boardID   int
	staleDays int
	rules     domain.RoleRules // MyAccountID filled in by metadata

	mu    sync.Mutex // guards meta and roles; held during lookups
	meta  *boardMeta
	roles map[string]domain.Role
}

type boardMeta struct {
	name    string
	sprint  jira.Sprint // zero when kanban or no active sprint
	columns []domain.Column
}

// New returns a Source for one board.
func New(client *jira.Client, boardID int, cfg config.Config) *Source {
	return &Source{
		client:    client,
		boardID:   boardID,
		staleDays: cfg.StaleDays,
		rules: domain.RoleRules{
			POGroups:         cfg.POGroups,
			InternalPrefixes: cfg.InternalGroupPrefixes,
		},
		roles: map[string]domain.Role{},
	}
}

// Board fetches the issues for the chosen view. Scrum boards are scoped to
// the active sprint, like Jira's own board view; kanban boards show the
// whole board. Comment roles are resolved so attention can be assessed.
func (s *Source) Board(ctx context.Context, includeDone bool) (ui.Board, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	meta, err := s.metadata(ctx)
	if err != nil {
		return ui.Board{}, err
	}
	res, err := s.client.Issues(ctx, jira.Scope{BoardID: s.boardID, SprintID: meta.sprint.ID, IncludeDone: includeDone})
	if err != nil {
		return ui.Board{}, err
	}
	for i := range res.Issues {
		if err := s.completeComments(ctx, &res.Issues[i]); err != nil {
			return ui.Board{}, err
		}
		s.resolveRoles(ctx, res.Issues[i].Comments)
	}
	s.addChecklists(ctx, res.Issues)
	return ui.Board{
		Name:      meta.name,
		Sprint:    meta.sprint.Name,
		Columns:   meta.columns,
		Issues:    res.Issues,
		Total:     res.Total,
		Me:        s.rules.MyAccountID,
		StaleDays: s.staleDays,
	}, nil
}

// completeComments replaces a truncated comment list with the newest
// comments, so "who commented last" is never based on a partial list.
func (s *Source) completeComments(ctx context.Context, is *domain.Issue) error {
	if !is.CommentsTruncated() {
		return nil
	}
	comments, err := s.client.Comments(ctx, is.Key)
	if err != nil {
		return err
	}
	is.Comments = comments
	return nil
}

// addChecklists fills in each issue's checklist. Checklists come from an
// optional Jira app, so a failed fetch leaves them empty instead of failing
// the board.
func (s *Source) addChecklists(ctx context.Context, issues []domain.Issue) {
	keys := make([]string, 0, len(issues))
	for _, is := range issues {
		keys = append(keys, is.Key)
	}
	lists, err := s.client.Checklists(ctx, keys)
	if err != nil {
		return
	}
	for i := range issues {
		issues[i].Checklist = lists[issues[i].Key]
	}
}

// resolveRoles sets each comment's Role, looking up every author once per
// session. A failed lookup (e.g. a deleted user or a network glitch) gives
// RoleUnknown, which still counts as "someone else commented", and is not
// cached, so the next load retries it. The caller holds s.mu.
func (s *Source) resolveRoles(ctx context.Context, comments []domain.Comment) {
	for i := range comments {
		c := &comments[i]
		role, ok := s.roles[c.AuthorID]
		if !ok {
			role, ok = s.lookupRole(ctx, c.AuthorID, c.AuthorType)
			if ok {
				s.roles[c.AuthorID] = role
			}
		}
		c.Role = role
	}
}

// lookupRole classifies one author; ok is false when the lookup failed.
func (s *Source) lookupRole(ctx context.Context, accountID, accountType string) (domain.Role, bool) {
	// Me and bots are known without asking Jira for groups.
	if accountID == s.rules.MyAccountID || accountType == "app" {
		return s.rules.Classify(accountID, accountType, nil), true
	}
	u, err := s.client.User(ctx, accountID)
	if err != nil {
		return domain.RoleUnknown, false
	}
	return s.rules.Classify(accountID, u.AccountType, u.Groups), true
}

// metadata loads board info once. The caller holds s.mu.
func (s *Source) metadata(ctx context.Context) (*boardMeta, error) {
	if s.meta != nil {
		return s.meta, nil
	}

	me, err := s.client.Myself(ctx)
	if err != nil {
		return nil, err
	}
	s.rules.MyAccountID = me

	info, err := s.client.Board(ctx, s.boardID)
	if err != nil {
		return nil, err
	}
	meta := &boardMeta{name: info.Name}
	if info.Scrum {
		sp, ok, err := s.client.ActiveSprint(ctx, s.boardID)
		if err != nil {
			return nil, err
		}
		if ok {
			meta.sprint = sp
		}
	}
	if meta.columns, err = s.client.Columns(ctx, s.boardID); err != nil {
		return nil, err
	}
	s.meta = meta
	return meta, nil
}
