package jira

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/LiquidMonkey/jiraffe/internal/domain"
)

// checklistProperty is the issue property a checklist app keeps its summary
// in. The agile board endpoints ignore the properties parameter, so it is
// read through issue search instead.
const checklistProperty = "checklist"

// checklistBatch is how many issue keys go into one search request.
const checklistBatch = 100

// issueKeyPattern matches a Jira issue key. Only matching keys go into JQL,
// so a key can never change the query.
var issueKeyPattern = regexp.MustCompile(`^[A-Z][A-Z0-9_]*-[0-9]+$`)

// searchPage is one page of GET /rest/api/2/search/jql.
type searchPage struct {
	Issues []struct {
		Key        string `json:"key"`
		Properties struct {
			Checklist *checklistDTO `json:"checklist"`
		} `json:"properties"`
	} `json:"issues"`
	NextPageToken string `json:"nextPageToken"`
	IsLast        bool   `json:"isLast"`
}

// checklistDTO is the value of the "checklist" issue property.
type checklistDTO struct {
	AllItems                int    `json:"allItems"`
	UncheckedItems          int    `json:"uncheckedItems"`
	AllMandatoryItems       int    `json:"allMandatoryItems"`
	UncheckedMandatoryItems int    `json:"uncheckedMandatoryItems"`
	Items                   string `json:"items"`
}

func (d checklistDTO) toDomain() domain.Checklist {
	return domain.Checklist{
		Total:              max(d.AllItems, 0),
		Unchecked:          min(max(d.UncheckedItems, 0), max(d.AllItems, 0)),
		Mandatory:          max(d.AllMandatoryItems, 0),
		UncheckedMandatory: max(d.UncheckedMandatoryItems, 0),
		Items:              sanitize(d.Items),
	}
}

// Checklists returns the checklist of each given issue that has at least
// one item, by issue key. Keys that are not valid issue keys are skipped.
func (c *Client) Checklists(ctx context.Context, keys []string) (map[string]domain.Checklist, error) {
	var valid []string
	for _, k := range keys {
		if issueKeyPattern.MatchString(k) {
			valid = append(valid, k)
		}
	}

	out := map[string]domain.Checklist{}
	for start := 0; start < len(valid); start += checklistBatch {
		batch := valid[start:min(start+checklistBatch, len(valid))]
		if err := c.checklistBatch(ctx, batch, out); err != nil {
			return nil, fmt.Errorf("checklists: %w", err)
		}
	}
	return out, nil
}

// checklistBatch fetches the checklists of up to checklistBatch issues into
// out, following the search's page tokens.
func (c *Client) checklistBatch(ctx context.Context, keys []string, out map[string]domain.Checklist) error {
	token := ""
	for {
		q := url.Values{}
		q.Set("jql", "key in ("+strings.Join(keys, ",")+")")
		q.Set("fields", "key")
		q.Set("properties", checklistProperty)
		q.Set("maxResults", strconv.Itoa(checklistBatch))
		if token != "" {
			q.Set("nextPageToken", token)
		}

		var page searchPage
		if err := c.getJSON(ctx, "/rest/api/2/search/jql?"+q.Encode(), &page); err != nil {
			return err
		}
		for _, is := range page.Issues {
			cl := is.Properties.Checklist
			if cl == nil || cl.AllItems <= 0 {
				continue
			}
			out[sanitize(is.Key)] = cl.toDomain()
		}
		if page.IsLast || page.NextPageToken == "" || len(page.Issues) == 0 {
			return nil
		}
		token = page.NextPageToken
	}
}
