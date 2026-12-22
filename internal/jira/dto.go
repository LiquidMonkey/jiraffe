package jira

import (
	"time"

	"github.com/LiquidMonkey/jiraffe/internal/domain"
)

const jiraTimeLayout = "2006-01-02T15:04:05.000-0700"

type issuePage struct {
	Issues        []issueDTO `json:"issues"`
	NextPageToken string     `json:"nextPageToken"`
	IsLast        bool       `json:"isLast"`
}

type issueDTO struct {
	ID     string `json:"id"`
	Key    string `json:"key"`
	Fields struct {
		Summary string `json:"summary"`
		Status  struct {
			ID             string `json:"id"`
			Name           string `json:"name"`
			StatusCategory struct {
				Key string `json:"key"`
			} `json:"statusCategory"`
		} `json:"status"`
		Assignee *struct {
			AccountID   string `json:"accountId"`
			DisplayName string `json:"displayName"`
		} `json:"assignee"`
		StatusCategoryChangeDate string       `json:"statuscategorychangedate"`
		Updated                  string       `json:"updated"`
		Description              string       `json:"description"`
		IssueType                issueTypeDTO `json:"issuetype"`
		Parent                   *struct {
			Key    string `json:"key"`
			Fields struct {
				Summary   string       `json:"summary"`
				IssueType issueTypeDTO `json:"issuetype"`
			} `json:"fields"`
		} `json:"parent"`
		// Legacy epic link, still set on some company-managed projects next
		// to (or instead of) parent.
		Epic *struct {
			Key     string `json:"key"`
			Name    string `json:"name"`
			Summary string `json:"summary"`
		} `json:"epic"`
		Comment struct {
			Total    int          `json:"total"`
			Comments []commentDTO `json:"comments"`
		} `json:"comment"`
		Attachment []attachmentDTO `json:"attachment"`
	} `json:"fields"`
}

// Jira's content and thumbnail URLs are ignored: jiraffe builds the URL
// from the configured site and the id, so Jira data cannot point the
// browser elsewhere.
type attachmentDTO struct {
	ID       string `json:"id"`
	Filename string `json:"filename"`
	MimeType string `json:"mimeType"`
	Size     int64  `json:"size"`
}

// Drops attachments whose id is not a plain number.
func attachmentsToDomain(dtos []attachmentDTO) []domain.Attachment {
	var out []domain.Attachment
	for _, d := range dtos {
		if !isDigits(d.ID) {
			continue
		}
		out = append(out, domain.Attachment{
			ID:       d.ID,
			Filename: sanitize(d.Filename),
			MimeType: sanitize(d.MimeType),
			Size:     d.Size,
		})
	}
	return out
}

type commentDTO struct {
	Author struct {
		AccountID   string `json:"accountId"`
		AccountType string `json:"accountType"`
		DisplayName string `json:"displayName"`
	} `json:"author"`
	Body    string `json:"body"`
	Created string `json:"created"`
}

type commentPage struct {
	Comments []commentDTO `json:"comments"`
}

func (d commentDTO) toDomain() domain.Comment {
	return domain.Comment{
		AuthorID:   d.Author.AccountID,
		AuthorName: sanitize(d.Author.DisplayName),
		AuthorType: d.Author.AccountType,
		Body:       sanitize(d.Body),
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

// A malformed timestamp yields the zero time rather than failing the whole
// board.
func parseTime(s string) time.Time {
	t, err := time.Parse(jiraTimeLayout, s)
	if err != nil {
		t, err = time.Parse(time.RFC3339, s)
	}
	if err != nil {
		return time.Time{}
	}
	return t
}

func (d issueDTO) toDomain() domain.Issue {
	issue := domain.Issue{
		Key:            sanitize(d.Key),
		Summary:        sanitize(d.Fields.Summary),
		Status:         sanitize(d.Fields.Status.Name),
		StatusID:       d.Fields.Status.ID,
		StatusCategory: domain.StatusCategory(d.Fields.Status.StatusCategory.Key),
		StatusChanged:  parseTime(d.Fields.StatusCategoryChangeDate),
		Updated:        parseTime(d.Fields.Updated),
		Description:    sanitize(d.Fields.Description),
		Comments:       commentsToDomain(d.Fields.Comment.Comments),
		CommentTotal:   d.Fields.Comment.Total,
		Attachments:    attachmentsToDomain(d.Fields.Attachment),
	}
	if isDigits(d.ID) {
		issue.ID = d.ID
	}
	issue.Parent, issue.Epic = d.parentAndEpic()
	if d.Fields.Assignee != nil {
		issue.Assignee = sanitize(d.Fields.Assignee.DisplayName)
		issue.AssigneeID = d.Fields.Assignee.AccountID
	}
	return issue
}

// HierarchyLevel: 1 epic, 0 story or task, -1 subtask; nil when Jira left
// it out.
type issueTypeDTO struct {
	HierarchyLevel *int `json:"hierarchyLevel"`
}

// A parent above story level is the epic; any other parent is the story of
// a subtask. Without the parent's level, the issue's own level decides. The
// legacy epic link fills the epic when parent did not.
func (d issueDTO) parentAndEpic() (parent, epic string) {
	if p := d.Fields.Parent; p != nil && p.Key != "" {
		name := sanitize(p.Key + " " + p.Fields.Summary)
		if isEpicParent(p.Fields.IssueType.HierarchyLevel, d.Fields.IssueType.HierarchyLevel) {
			epic = name
		} else {
			parent = name
		}
	}
	if e := d.Fields.Epic; epic == "" && e != nil && e.Key != "" {
		name := e.Summary
		if name == "" {
			name = e.Name
		}
		epic = sanitize(e.Key + " " + name)
	}
	return parent, epic
}

func isEpicParent(parentLevel, ownLevel *int) bool {
	if parentLevel != nil {
		return *parentLevel >= 1
	}
	return ownLevel == nil || *ownLevel >= 0
}

type boardDTO struct {
	Name string `json:"name"`
	Type string `json:"type"` // scrum, kanban or simple
}

type sprintPage struct {
	IsLast bool `json:"isLast"`
	Values []struct {
		ID    int    `json:"id"`
		Name  string `json:"name"`
		State string `json:"state"`
		// "2026-12-17T22:00:00.000Z": a Z, unlike issue times.
		EndDate string `json:"endDate"`
	} `json:"values"`
}

type boardConfigDTO struct {
	ColumnConfig struct {
		Columns []struct {
			Name     string `json:"name"`
			Statuses []struct {
				ID string `json:"id"`
			} `json:"statuses"`
		} `json:"columns"`
	} `json:"columnConfig"`
}

func (d boardConfigDTO) toDomain() []domain.Column {
	cols := make([]domain.Column, 0, len(d.ColumnConfig.Columns))
	for _, c := range d.ColumnConfig.Columns {
		col := domain.Column{Name: sanitize(c.Name)}
		for _, st := range c.Statuses {
			col.StatusIDs = append(col.StatusIDs, st.ID)
		}
		cols = append(cols, col)
	}
	return cols
}

type userDTO struct {
	AccountID   string `json:"accountId"`
	AccountType string `json:"accountType"`
	Groups      struct {
		Items []struct {
			Name string `json:"name"`
		} `json:"items"`
	} `json:"groups"`
}
