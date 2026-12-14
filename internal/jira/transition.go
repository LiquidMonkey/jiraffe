package jira

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"

	"github.com/LiquidMonkey/jiraffe/internal/domain"
)

// transitionIDPattern: Jira transition ids are numbers. Anything else is
// dropped, so only a plain number is ever sent back in a request body.
var transitionIDPattern = regexp.MustCompile(`^[0-9]+$`)

type transitionsDTO struct {
	Transitions []struct {
		ID          string `json:"id"`
		Name        string `json:"name"`
		IsAvailable *bool  `json:"isAvailable"`
		To          struct {
			ID             string `json:"id"`
			Name           string `json:"name"`
			StatusCategory struct {
				Key string `json:"key"`
			} `json:"statusCategory"`
		} `json:"to"`
	} `json:"transitions"`
}

// Transitions lists the transitions the workflow allows for an issue right
// now. Jira has no "set status" call: a status changes by running one of
// these. Transitions with a non-numeric id, or that Jira marks unavailable,
// are left out.
func (c *Client) Transitions(ctx context.Context, issueKey string) ([]domain.Transition, error) {
	if !issueKeyPattern.MatchString(issueKey) {
		return nil, fmt.Errorf("not an issue key: %q", issueKey)
	}
	var dto transitionsDTO
	path := fmt.Sprintf("/rest/api/2/issue/%s/transitions", url.PathEscape(issueKey))
	if err := c.getJSON(ctx, path, &dto); err != nil {
		return nil, fmt.Errorf("transitions of %s: %w", issueKey, err)
	}
	out := make([]domain.Transition, 0, len(dto.Transitions))
	for _, t := range dto.Transitions {
		if !transitionIDPattern.MatchString(t.ID) {
			continue
		}
		if t.IsAvailable != nil && !*t.IsAvailable {
			continue
		}
		out = append(out, domain.Transition{
			ID:         t.ID,
			Name:       sanitize(t.Name),
			ToID:       t.To.ID,
			To:         sanitize(t.To.Name),
			ToCategory: domain.StatusCategory(t.To.StatusCategory.Key),
		})
	}
	return out, nil
}

// TransitionIssue runs one workflow transition on an issue, which changes
// its status. Like AssignIssue it is a write with its own ADR
// (docs/adr/0003-edit-menu-and-status-transitions.md): do not turn it into
// a generic write helper.
func (c *Client) TransitionIssue(ctx context.Context, issueKey, transitionID string) error {
	// Only a well-formed key goes into the path (issueKeyPattern: checklist.go).
	if !issueKeyPattern.MatchString(issueKey) {
		return fmt.Errorf("not an issue key: %q", issueKey)
	}
	if !transitionIDPattern.MatchString(transitionID) {
		return fmt.Errorf("not a transition id: %q", transitionID)
	}
	body, err := json.Marshal(map[string]map[string]string{"transition": {"id": transitionID}})
	if err != nil {
		return err
	}
	path := fmt.Sprintf("/rest/api/2/issue/%s/transitions", url.PathEscape(issueKey))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.SetBasicAuth(c.email, c.token)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")

	// Never follow a redirect: Go turns a redirected POST into a GET, whose
	// 200 would look like a successful transition. A 3xx fails below instead.
	hc := *c.http
	hc.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := hc.Do(req)
	if err != nil {
		return fmt.Errorf("transition %s: %w", issueKey, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusUnauthorized {
		return ErrUnauthorized
	}
	// Jira answers a successful transition with 204 and nothing else.
	if resp.StatusCode != http.StatusNoContent {
		return fmt.Errorf("transition %s: jira returned HTTP %d: %s", issueKey, resp.StatusCode, errorMessage(resp.Body))
	}
	return nil
}
