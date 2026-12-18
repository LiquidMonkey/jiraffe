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
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/LiquidMonkey/jiraffe/internal/domain"
)

// pageSize is the number of issues requested per call. Jira caps it at 50
// for the agile endpoints; Issues pages through larger scopes.
const pageSize = 50

// issueFields limits the payload to the fields jiraffe uses.
const issueFields = "summary,status,assignee,updated,description,comment,issuetype,parent,epic,statuscategorychangedate,attachment"

// ErrUnauthorized is returned when Jira rejects the credentials.
var ErrUnauthorized = errors.New("jira rejected the credentials (HTTP 401): check JIRA_EMAIL and the API token (JIRA_API_TOKEN or token_command)")

// TokenSource returns the API token. The client asks for it on every
// request, so a source that is slow (a password manager) should cache it;
// see tokencmd.Cached.
type TokenSource func(ctx context.Context) (string, error)

// Client talks to one Jira Cloud site.
type Client struct {
	baseURL  string
	email    string
	token    TokenSource
	rejected func(token string)
	http     *http.Client
	// maxBody caps a response body; a field so tests can lower it.
	maxBody int64
}

// maxResponseBytes caps any single Jira response. A page of 50 issues with
// descriptions and comments is well under 1 MiB.
const maxResponseBytes = 32 << 20

// New returns a client with a fixed token. httpClient may be nil to use a
// default with timeout. Redirects are only followed within the same scheme
// and host, so the credentials can never be sent over plain HTTP or to
// another site.
func New(baseURL, email, token string, httpClient *http.Client) *Client {
	return NewWithTokenSource(baseURL, email, func(context.Context) (string, error) { return token, nil }, httpClient)
}

// NewWithTokenSource is New with a token fetched when a request needs it,
// so the UI can start before a password manager hands it over.
func NewWithTokenSource(baseURL, email string, token TokenSource, httpClient *http.Client) *Client {
	hc := http.Client{Timeout: 30 * time.Second}
	if httpClient != nil {
		hc = *httpClient
	}
	hc.CheckRedirect = sameOriginRedirect
	return &Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		email:   email,
		token:   token,
		http:    &hc,
		maxBody: maxResponseBytes,
	}
}

// errRedirect is returned when Jira redirects off the configured origin.
var errRedirect = errors.New("refusing redirect to a different scheme or host")

func sameOriginRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= 10 {
		return errors.New("stopped after 10 redirects")
	}
	first := via[0].URL
	if req.URL.Scheme != first.Scheme || req.URL.Host != first.Host {
		return fmt.Errorf("%w: %s://%s", errRedirect, req.URL.Scheme, req.URL.Host)
	}
	return nil
}

// issueKeyPattern matches a Jira issue key. Only matching keys go into a
// request path or JQL, so a key can never change the request.
var issueKeyPattern = regexp.MustCompile(`^[A-Z][A-Z0-9_]*-[0-9]+$`)

// checkIssueKey rejects anything that is not a plain issue key.
func checkIssueKey(issueKey string) error {
	if !issueKeyPattern.MatchString(issueKey) {
		return fmt.Errorf("not an issue key: %q", issueKey)
	}
	return nil
}

// isDigits reports a non-empty string of ASCII digits: the shape of
// Jira's attachment and transition ids.
func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// BoardIssues is the result of fetching a board's issues.
type BoardIssues struct {
	Issues []domain.Issue
	// Total is how many issues match the scope; it exceeds len(Issues) when
	// the maxIssues cap was hit, or Jira stopped sending pages early.
	Total int
}

// Scope selects which issues Issues fetches.
type Scope struct {
	BoardID int
	// SprintID limits the fetch to one sprint (scrum boards); 0 means the
	// whole board.
	SprintID int
	// IncludeDone also returns issues whose status category is done.
	IncludeDone bool
}

// openJQL filters out finished work server-side, so large boards stay cheap.
const openJQL = "statusCategory != Done"

// maxIssues caps a fetch so a huge board cannot stall the UI; BoardIssues
// reports the real total, so the UI can say what is missing.
const maxIssues = 1000

// Issues fetches every issue in scope (up to maxIssues), in board rank
// order, following Jira's pagination.
func (c *Client) Issues(ctx context.Context, s Scope) (BoardIssues, error) {
	base := fmt.Sprintf("/rest/agile/1.0/board/%d/issue", s.BoardID)
	if s.SprintID != 0 {
		base = fmt.Sprintf("/rest/agile/1.0/board/%d/sprint/%d/issue", s.BoardID, s.SprintID)
	}

	var out BoardIssues
	for {
		q := url.Values{}
		q.Set("startAt", strconv.Itoa(len(out.Issues)))
		q.Set("maxResults", strconv.Itoa(pageSize))
		q.Set("fields", issueFields)
		if !s.IncludeDone {
			q.Set("jql", openJQL)
		}

		var page issuePage
		if err := c.getJSON(ctx, base+"?"+q.Encode(), &page); err != nil {
			return BoardIssues{}, fmt.Errorf("board %d: %w", s.BoardID, err)
		}
		for _, dto := range page.Issues {
			out.Issues = append(out.Issues, dto.toDomain())
		}
		out.Total = page.Total

		// An empty page guards against a total that never gets reached.
		if len(page.Issues) == 0 || len(out.Issues) >= page.Total || len(out.Issues) >= maxIssues {
			return out, nil
		}
	}
}

// BoardInfo describes a board.
type BoardInfo struct {
	Name string
	// Scrum is true for scrum boards, which work in sprints.
	Scrum bool
}

// Board fetches a board's name and type.
func (c *Client) Board(ctx context.Context, boardID int) (BoardInfo, error) {
	var b boardDTO
	if err := c.getJSON(ctx, fmt.Sprintf("/rest/agile/1.0/board/%d", boardID), &b); err != nil {
		return BoardInfo{}, fmt.Errorf("board %d: %w", boardID, err)
	}
	return BoardInfo{Name: sanitize(b.Name), Scrum: b.Type == "scrum"}, nil
}

// Sprint identifies a sprint.
type Sprint struct {
	ID   int
	Name string
	// Active is true for a started sprint, false for a future one.
	Active bool
}

// maxSprints caps OpenSprints, so a board with endless planned sprints
// cannot stall the start-up.
const maxSprints = 200

// OpenSprints returns the board's active and future sprints, active ones
// first, each group in Jira's backlog order. Only call it for scrum boards:
// Jira rejects it for kanban.
func (c *Client) OpenSprints(ctx context.Context, boardID int) ([]Sprint, error) {
	var active, future []Sprint
	for {
		q := url.Values{}
		q.Set("state", "active,future")
		q.Set("startAt", strconv.Itoa(len(active)+len(future)))
		var page sprintPage
		if err := c.getJSON(ctx, fmt.Sprintf("/rest/agile/1.0/board/%d/sprint?%s", boardID, q.Encode()), &page); err != nil {
			return nil, fmt.Errorf("sprints of board %d: %w", boardID, err)
		}
		for _, v := range page.Values {
			sp := Sprint{ID: v.ID, Name: sanitize(v.Name), Active: v.State == "active"}
			if sp.Active {
				active = append(active, sp)
				continue
			}
			future = append(future, sp)
		}
		// An empty page guards against an isLast that never comes.
		if page.IsLast || len(page.Values) == 0 || len(active)+len(future) >= maxSprints {
			return append(active, future...), nil
		}
	}
}

// Columns returns the board's columns in display order.
func (c *Client) Columns(ctx context.Context, boardID int) ([]domain.Column, error) {
	var cfg boardConfigDTO
	if err := c.getJSON(ctx, fmt.Sprintf("/rest/agile/1.0/board/%d/configuration", boardID), &cfg); err != nil {
		return nil, fmt.Errorf("columns of board %d: %w", boardID, err)
	}
	return cfg.toDomain(), nil
}

// commentLimit is how many of the newest comments Comments fetches.
const commentLimit = 20

// Comments fetches the newest comments of an issue, returned oldest first.
// Use it when the board payload truncated an issue's comments.
func (c *Client) Comments(ctx context.Context, issueKey string) ([]domain.Comment, error) {
	if err := checkIssueKey(issueKey); err != nil {
		return nil, err
	}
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

// Myself returns the accountId of the authenticated user.
func (c *Client) Myself(ctx context.Context) (string, error) {
	var u userDTO
	if err := c.getJSON(ctx, "/rest/api/2/myself", &u); err != nil {
		return "", fmt.Errorf("current user: %w", err)
	}
	return u.AccountID, nil
}

// User describes a Jira user for role classification.
type User struct {
	AccountType string
	Groups      []string
}

// User looks up a user's account type and group names.
func (c *Client) User(ctx context.Context, accountID string) (User, error) {
	q := url.Values{}
	q.Set("accountId", accountID)
	q.Set("expand", "groups")
	var u userDTO
	if err := c.getJSON(ctx, "/rest/api/2/user?"+q.Encode(), &u); err != nil {
		return User{}, fmt.Errorf("user %s: %w", accountID, err)
	}
	out := User{AccountType: u.AccountType}
	for _, g := range u.Groups.Items {
		out.Groups = append(out.Groups, g.Name)
	}
	return out, nil
}

// getJSON performs an authenticated GET and decodes the JSON body into out.
func (c *Client) getJSON(ctx context.Context, path string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+path, nil)
	if err != nil {
		return err
	}
	if err := c.auth(req); err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusUnauthorized {
		return c.unauthorized(req)
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("jira returned HTTP %d: %s", resp.StatusCode, errorMessage(resp.Body))
	}
	body := http.MaxBytesReader(nil, resp.Body, c.maxBody)
	if err := json.NewDecoder(body).Decode(out); err != nil {
		return fmt.Errorf("decode jira response: %w", err)
	}
	return nil
}

// auth sets the request's basic auth from the token source.
func (c *Client) auth(req *http.Request) error {
	token, err := c.token(req.Context())
	if err != nil {
		return err
	}
	req.SetBasicAuth(c.email, token)
	return nil
}

// OnRejected receives the token of every 401, so a cache can drop it
// (tokencmd.Cached). Not synchronized: set it before first use.
func (c *Client) OnRejected(f func(token string)) { c.rejected = f }

func (c *Client) unauthorized(req *http.Request) error {
	if _, token, ok := req.BasicAuth(); ok && c.rejected != nil {
		c.rejected(token)
	}
	return ErrUnauthorized
}

// errorMessage extracts Jira's error text from a failed response, falling
// back to a short raw snippet.
func errorMessage(body io.Reader) string {
	return sanitize(rawErrorMessage(body))
}

func rawErrorMessage(body io.Reader) string {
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
