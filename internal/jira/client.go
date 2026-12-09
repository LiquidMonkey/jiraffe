// Package jira is a minimal Jira Cloud REST client covering only what
// jiraffe needs. It maps Jira's JSON into domain types.
package jira

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/LiquidMonkey/jiraffe/internal/domain"
)

// pageSize is the number of issues requested per call. Jira caps it at 50
// for the agile endpoints.
const pageSize = 50

// issueFields limits the payload to the fields jiraffe uses.
const issueFields = "summary,status,assignee,updated,description,comment"

// ErrUnauthorized is returned when Jira rejects the credentials.
var ErrUnauthorized = errors.New("jira rejected the credentials (HTTP 401): check JIRA_EMAIL and JIRA_API_TOKEN")

// Client talks to one Jira Cloud site.
type Client struct {
	baseURL string
	email   string
	token   string
	http    *http.Client
}

// New returns a client. httpClient may be nil to use a default with timeout.
func New(baseURL, email, token string, httpClient *http.Client) *Client {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 30 * time.Second}
	}
	return &Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		email:   email,
		token:   token,
		http:    httpClient,
	}
}

// BoardIssues is the result of fetching a board's issues.
type BoardIssues struct {
	Issues []domain.Issue
	// Total is how many issues the board holds; it exceeds len(Issues) when
	// more pages exist (pagination lands in a later task).
	Total int
}

// BoardIssues fetches the first page of issues on a board.
func (c *Client) BoardIssues(ctx context.Context, boardID int) (BoardIssues, error) {
	q := url.Values{}
	q.Set("maxResults", strconv.Itoa(pageSize))
	q.Set("fields", issueFields)
	path := fmt.Sprintf("/rest/agile/1.0/board/%d/issue?%s", boardID, q.Encode())

	var page issuePage
	if err := c.getJSON(ctx, path, &page); err != nil {
		return BoardIssues{}, fmt.Errorf("board %d: %w", boardID, err)
	}

	issues := make([]domain.Issue, 0, len(page.Issues))
	for _, dto := range page.Issues {
		issues = append(issues, dto.toDomain())
	}
	return BoardIssues{Issues: issues, Total: page.Total}, nil
}

// commentLimit is how many of the newest comments Comments fetches.
const commentLimit = 20

// Comments fetches the newest comments of an issue, returned oldest first.
// Use it when the board payload truncated an issue's comments.
func (c *Client) Comments(ctx context.Context, issueKey string) ([]domain.Comment, error) {
	q := url.Values{}
	q.Set("orderBy", "-created")
	q.Set("maxResults", strconv.Itoa(commentLimit))
	path := fmt.Sprintf("/rest/api/2/issue/%s/comment?%s", url.PathEscape(issueKey), q.Encode())

	var page commentPage
	if err := c.getJSON(ctx, path, &page); err != nil {
		return nil, fmt.Errorf("comments of %s: %w", issueKey, err)
	}
	comments := commentsToDomain(page.Comments)
	slices.Reverse(comments) // newest-first from the API, oldest-first for callers
	return comments, nil
}

// getJSON performs an authenticated GET and decodes the JSON body into out.
func (c *Client) getJSON(ctx context.Context, path string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+path, nil)
	if err != nil {
		return err
	}
	req.SetBasicAuth(c.email, c.token)
	req.Header.Set("Accept", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusUnauthorized {
		return ErrUnauthorized
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("jira returned HTTP %d: %s", resp.StatusCode, errorMessage(resp.Body))
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("decode jira response: %w", err)
	}
	return nil
}

// errorMessage extracts Jira's error text from a failed response, falling
// back to a short raw snippet.
func errorMessage(body io.Reader) string {
	raw, _ := io.ReadAll(io.LimitReader(body, 4096))
	var e struct {
		ErrorMessages []string `json:"errorMessages"`
		Message       string   `json:"message"`
	}
	if json.Unmarshal(raw, &e) == nil {
		if len(e.ErrorMessages) > 0 {
			return strings.Join(e.ErrorMessages, "; ")
		}
		if e.Message != "" {
			return e.Message
		}
	}
	s := strings.TrimSpace(string(raw))
	if len(s) > 200 {
		s = s[:200] + "…"
	}
	return s
}
