package jira

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

// BoardRef is a board found by SearchBoards.
type BoardRef struct {
	ID      int
	Name    string
	Scrum   bool
	Project string // project key, e.g. "WEB"; empty for boards without one
}

// maxBoardResults caps one search; the picker shows a short list anyway.
const maxBoardResults = 50

// projectKeyPattern matches text that could be a project key, so a search
// for "GOUD" also finds boards of project GOUD whatever their name.
var projectKeyPattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{1,9}$`)

type boardListDTO struct {
	Values []struct {
		ID       int    `json:"id"`
		Name     string `json:"name"`
		Type     string `json:"type"`
		Location struct {
			ProjectKey string `json:"projectKey"`
		} `json:"location"`
	} `json:"values"`
}

// SearchBoards finds boards whose name contains query (case ignored), plus
// the boards of the project with that key when query looks like one.
// Read-only: two GETs at most.
func (c *Client) SearchBoards(ctx context.Context, query string) ([]BoardRef, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, nil
	}
	searches := []url.Values{{"name": {query}}}
	if projectKeyPattern.MatchString(query) {
		searches = append(searches, url.Values{"projectKeyOrId": {strings.ToUpper(query)}})
	}
	var out []BoardRef
	seen := map[int]bool{}
	for i, q := range searches {
		q.Set("maxResults", fmt.Sprint(maxBoardResults))
		var dto boardListDTO
		err := c.getJSON(ctx, "/rest/agile/1.0/board?"+q.Encode(), &dto)
		if err != nil {
			// An unknown project key is a 404 or 400, not a failed search.
			if i > 0 {
				continue
			}
			return nil, fmt.Errorf("search boards: %w", err)
		}
		for _, b := range dto.Values {
			if b.ID <= 0 || seen[b.ID] {
				continue
			}
			seen[b.ID] = true
			out = append(out, BoardRef{
				ID:      b.ID,
				Name:    sanitize(b.Name),
				Scrum:   b.Type == "scrum",
				Project: sanitize(b.Location.ProjectKey),
			})
		}
	}
	return out, nil
}
