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
		Updated     string `json:"updated"`
		Description string `json:"description"`
		Comment     struct {
			Total    int          `json:"total"`
			Comments []commentDTO `json:"comments"`
		} `json:"comment"`
	} `json:"fields"`
}

type commentDTO struct {
	Author struct {
		AccountID   string `json:"accountId"`
		DisplayName string `json:"displayName"`
	} `json:"author"`
	Body    string `json:"body"`
	Created string `json:"created"`
}

// commentPage is GET /rest/api/2/issue/{key}/comment.
type commentPage struct {
	Total    int          `json:"total"`
	Comments []commentDTO `json:"comments"`
}

func (d commentDTO) toDomain() domain.Comment {
	return domain.Comment{
		AuthorID:   d.Author.AccountID,
		AuthorName: d.Author.DisplayName,
		Body:       d.Body,
		Created:    parseTime(d.Created),
	}
}

func commentsToDomain(dtos []commentDTO) []domain.Comment {
	out := make([]domain.Comment, 0, len(dtos))
	for _, c := range dtos {
		out = append(out, c.toDomain())
	}
	return out
}

// parseTime parses a Jira timestamp; a malformed one yields the zero time
// rather than failing the whole board.
func parseTime(s string) time.Time {
	t, err := time.Parse(jiraTimeLayout, s)
	if err != nil {
		return time.Time{}
	}
	return t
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
	issue.Updated = parseTime(d.Fields.Updated)
	issue.Description = d.Fields.Description
	issue.Comments = commentsToDomain(d.Fields.Comment.Comments)
	issue.CommentTotal = d.Fields.Comment.Total
	return issue
}
