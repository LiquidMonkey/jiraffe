package jira

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
)

// AssignIssue sets an issue's assignee. It is one of jiraffe's two write
// calls, with TransitionIssue (see docs/adr/0002-allow-assigning-issues.md
// and 0003): a new write needs its own method and ADR, and this must not
// turn into a generic write helper.
func (c *Client) AssignIssue(ctx context.Context, issueKey, accountID string) error {
	// Only a well-formed key goes into the path (issueKeyPattern: checklist.go).
	if !issueKeyPattern.MatchString(issueKey) {
		return fmt.Errorf("not an issue key: %q", issueKey)
	}
	if accountID == "" {
		return errors.New("no account to assign to")
	}
	body, err := json.Marshal(map[string]string{"accountId": accountID})
	if err != nil {
		return err
	}
	path := fmt.Sprintf("/rest/api/2/issue/%s/assignee", url.PathEscape(issueKey))
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, c.baseURL+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.SetBasicAuth(c.email, c.token)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")

	// Never follow a redirect: Go turns a redirected PUT into a GET, whose
	// 200 would look like a successful assign. A 3xx fails below instead.
	hc := *c.http
	hc.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := hc.Do(req)
	if err != nil {
		return fmt.Errorf("assign %s: %w", issueKey, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusUnauthorized {
		return ErrUnauthorized
	}
	// Jira answers a successful assign with 204 and nothing else.
	if resp.StatusCode != http.StatusNoContent {
		return fmt.Errorf("assign %s: jira returned HTTP %d: %s", issueKey, resp.StatusCode, errorMessage(resp.Body))
	}
	return nil
}
