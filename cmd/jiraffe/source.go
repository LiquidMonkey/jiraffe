package main

import (
	"context"
	"sync"

	"github.com/LiquidMonkey/jiraffe/internal/config"
	"github.com/LiquidMonkey/jiraffe/internal/domain"
	"github.com/LiquidMonkey/jiraffe/internal/jira"
	"github.com/LiquidMonkey/jiraffe/internal/ui"
)

// source adapts the Jira client to ui.Source for one board. Board metadata
// (type, active sprint, columns, my account) and commenter roles are fetched
// once and reused on reloads.
type source struct {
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

func newSource(client *jira.Client, boardID int, cfg config.Config) *source {
	return &source{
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
func (s *source) Board(ctx context.Context, includeDone bool) (ui.Board, error) {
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

// Comments returns an issue's newest comments with roles resolved.
func (s *source) Comments(ctx context.Context, issueKey string) ([]domain.Comment, error) {
	comments, err := s.client.Comments(ctx, issueKey)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.resolveRoles(ctx, comments)
	return comments, nil
}

// completeComments replaces a truncated comment list with the newest
// comments, so "who commented last" is never based on a partial list.
func (s *source) completeComments(ctx context.Context, is *domain.Issue) error {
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

// resolveRoles sets each comment's Role, looking up every author once. A
// failed lookup (e.g. a deleted user) leaves RoleUnknown, which still counts
// as "someone else commented". The caller holds s.mu.
func (s *source) resolveRoles(ctx context.Context, comments []domain.Comment) {
	for i := range comments {
		c := &comments[i]
		role, ok := s.roles[c.AuthorID]
		if !ok {
			role = s.lookupRole(ctx, c.AuthorID, c.AuthorType)
			s.roles[c.AuthorID] = role
		}
		c.Role = role
	}
}

func (s *source) lookupRole(ctx context.Context, accountID, accountType string) domain.Role {
	// Me and bots need no group lookup.
	if r := s.rules.Classify(accountID, accountType, nil); r == domain.RoleMe || r == domain.RoleBot {
		return r
	}
	u, err := s.client.User(ctx, accountID)
	if err != nil {
		return domain.RoleUnknown
	}
	return s.rules.Classify(accountID, u.AccountType, u.Groups)
}

// metadata loads board info once. The caller holds s.mu.
func (s *source) metadata(ctx context.Context) (*boardMeta, error) {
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
