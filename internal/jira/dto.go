package jira

import (
	"time"

	"github.com/LiquidMonkey/jiraffe/internal/domain"
)

// jiraTimeLayout is Jira's timestamp format, e.g. 2026-12-01T10:15:00.000+0100.
const jiraTimeLayout = "2006-01-02T15:04:05.000-0700"

// issuePage is one page of GET /rest/agile/1.0/board/{id}/issue.
type issuePage struct {
	StartAt    int        `json:"startAt"`
	MaxResults int        `json:"maxResults"`
	Total      int        `json:"total"`
	Issues     []issueDTO `json:"issues"`
}

type issueDTO struct {
	Key    string `json:"key"`
	Fields struct {
		Summary string `json:"summary"`
		Status  struct {
			Name           string `json:"name"`
			StatusCategory struct {
				Key string `json:"key"`
			} `json:"statusCategory"`
		} `json:"status"`
		Assignee *struct {
			DisplayName string `json:"displayName"`
		} `json:"assignee"`
		Updated string `json:"updated"`
	} `json:"fields"`
}

func (d issueDTO) toDomain() domain.Issue {
	issue := domain.Issue{
		Key:            d.Key,
		Summary:        d.Fields.Summary,
		Status:         d.Fields.Status.Name,
		StatusCategory: domain.StatusCategory(d.Fields.Status.StatusCategory.Key),
	}
	if d.Fields.Assignee != nil {
		issue.Assignee = d.Fields.Assignee.DisplayName
	}
	// A malformed timestamp leaves Updated zero rather than failing the board.
	if t, err := time.Parse(jiraTimeLayout, d.Fields.Updated); err == nil {
		issue.Updated = t
	}
	return issue
}
