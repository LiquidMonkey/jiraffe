package main

import (
	"context"
	"sync"

	"github.com/LiquidMonkey/jiraffe/internal/domain"
	"github.com/LiquidMonkey/jiraffe/internal/jira"
	"github.com/LiquidMonkey/jiraffe/internal/ui"
)

// source adapts the Jira client to ui.Source for one board. Board metadata
// (type, active sprint, columns) is fetched once and reused on reloads.
type source struct {
	client  *jira.Client
	boardID int

	mu   sync.Mutex
	meta *boardMeta
}

type boardMeta struct {
	name    string
	sprint  jira.Sprint // zero when kanban or no active sprint
	columns []domain.Column
}

func newSource(client *jira.Client, boardID int) *source {
	return &source{client: client, boardID: boardID}
}

// Board fetches the issues for the chosen view. Scrum boards are scoped to
// the active sprint, like Jira's own board view; kanban boards show the
// whole board.
func (s *source) Board(ctx context.Context, includeDone bool) (ui.Board, error) {
	meta, err := s.metadata(ctx)
	if err != nil {
		return ui.Board{}, err
	}
	res, err := s.client.Issues(ctx, jira.Scope{BoardID: s.boardID, SprintID: meta.sprint.ID, IncludeDone: includeDone})
	if err != nil {
		return ui.Board{}, err
	}
	return ui.Board{
		Name:    meta.name,
		Sprint:  meta.sprint.Name,
		Columns: meta.columns,
		Issues:  res.Issues,
		Total:   res.Total,
	}, nil
}

func (s *source) metadata(ctx context.Context) (*boardMeta, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.meta != nil {
		return s.meta, nil
	}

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

// Comments returns an issue's newest comments.
func (s *source) Comments(ctx context.Context, issueKey string) ([]domain.Comment, error) {
	return s.client.Comments(ctx, issueKey)
}
