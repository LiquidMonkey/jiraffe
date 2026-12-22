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

// Jira sends fewer per page when the issues are large.
const pageSize = 500

const issueFields = "summary,status,assignee,updated,description,comment,issuetype,parent,epic,statuscategorychangedate,attachment"

var ErrUnauthorized = errors.New("jira rejected the credentials (HTTP 401): check JIRA_EMAIL and the API token (JIRA_API_TOKEN or token_command)")

// Called on every request, so a slow source (a password manager) should
// cache; see tokencmd.Cached.
type TokenSource func(ctx context.Context) (string, error)

type Client struct {
	baseURL  string
	email    string
	token    TokenSource
	rejected func(token string)
	http     *http.Client
	// A field so tests can lower it.
	maxBody int64
}

// Caps any single response. A full page of issues with descriptions and
// comments is a few MiB.
const maxResponseBytes = 32 << 20

// httpClient may be nil. Redirects are only followed within the same scheme
// and host, so credentials never go over plain HTTP or to another site.
func New(baseURL, email, token string, httpClient *http.Client) *Client {
	return NewWithTokenSource(baseURL, email, func(context.Context) (string, error) { return token, nil }, httpClient)
}

// The token is fetched when a request needs it, so the UI can start before
// a password manager hands it over.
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

// Only matching keys go into a request path or JQL, so a key can never
// change the request.
var issueKeyPattern = regexp.MustCompile(`^[A-Z][A-Z0-9_]*-[0-9]+$`)

func checkIssueKey(issueKey string) error {
	if !issueKeyPattern.MatchString(issueKey) {
		return fmt.Errorf("not an issue key: %q", issueKey)
	}
	return nil
}

// The shape of Jira's attachment and transition ids.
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

type BoardIssues struct {
	Issues []domain.Issue
	// Jira has more: maxIssues was hit or it stopped sending pages early. It
	// does not say how many.
	More bool
}

type Scope struct {
	BoardID int
	// 0 means the whole board.
	SprintID    int
	IncludeDone bool
	// Numeric ids of issues changed just now. Jira's search can lag behind a
	// write; for these it returns the current state. The last maxReconcile count.
	Changed []string
}

// Jira rejects a longer list.
const maxReconcile = 50

// Filters server-side, so large boards stay cheap.
const openJQL = "statusCategory != Done"

// So a huge board cannot stall the UI; BoardIssues.More tells it to say so.
const maxIssues = 1000

// In board rank order.
func (c *Client) Issues(ctx context.Context, s Scope) (BoardIssues, error) {
	base := fmt.Sprintf("/rest/software/1.0/board/%d/issue", s.BoardID)
	if s.SprintID != 0 {
		base = fmt.Sprintf("/rest/software/1.0/board/%d/sprint/%d/issue", s.BoardID, s.SprintID)
	}

	// The same on every page, as Jira asks.
	reconcile := s.Changed[max(0, len(s.Changed)-maxReconcile):]

	var out BoardIssues
	token := ""
	for {
		q := url.Values{}
		if token != "" {
			q.Set("nextPageToken", token)
		}
		for _, id := range reconcile {
			q.Add("reconcileIssues", id)
		}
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
		if page.IsLast || page.NextPageToken == "" {
			return out, nil
		}
		// An empty page or a repeated token guards against a last page that
		// never comes.
		if len(page.Issues) == 0 || page.NextPageToken == token || len(out.Issues) >= maxIssues {
			out.More = true
			return out, nil
		}
		token = page.NextPageToken
	}
}

type BoardInfo struct {
	Name  string
	Scrum bool
}

func (c *Client) Board(ctx context.Context, boardID int) (BoardInfo, error) {
	var b boardDTO
	if err := c.getJSON(ctx, fmt.Sprintf("/rest/agile/1.0/board/%d", boardID), &b); err != nil {
		return BoardInfo{}, fmt.Errorf("board %d: %w", boardID, err)
	}
	return BoardInfo{Name: sanitize(b.Name), Scrum: b.Type == "scrum"}, nil
}

type Sprint struct {
	ID   int
	Name string
	// false: a future sprint.
	Active bool
	// Planned end; zero when Jira gave none, as for most future sprints.
	End time.Time
}

// So a board with endless planned sprints cannot stall the start-up.
const maxSprints = 200

// Active first, each group in backlog order. Scrum boards only: Jira
// rejects it for kanban.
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
			sp := Sprint{ID: v.ID, Name: sanitize(v.Name), Active: v.State == "active", End: parseTime(v.EndDate)}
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

// In display order.
func (c *Client) Columns(ctx context.Context, boardID int) ([]domain.Column, error) {
	var cfg boardConfigDTO
	if err := c.getJSON(ctx, fmt.Sprintf("/rest/agile/1.0/board/%d/configuration", boardID), &cfg); err != nil {
		return nil, fmt.Errorf("columns of board %d: %w", boardID, err)
	}
	return cfg.toDomain(), nil
}

const commentLimit = 20

// The newest commentLimit comments, oldest first. For when the board
// payload truncated an issue's comments.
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

// The authenticated user's accountId.
func (c *Client) Myself(ctx context.Context) (string, error) {
	var u userDTO
	if err := c.getJSON(ctx, "/rest/api/2/myself", &u); err != nil {
		return "", fmt.Errorf("current user: %w", err)
	}
	return u.AccountID, nil
}

// For role classification.
type User struct {
	AccountType string
	Groups      []string
}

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

func (c *Client) auth(req *http.Request) error {
	token, err := c.token(req.Context())
	if err != nil {
		return err
	}
	req.SetBasicAuth(c.email, token)
	return nil
}

// f gets the token of every 401, so a cache can drop it (tokencmd.Cached).
// Not synchronized: set it before first use.
func (c *Client) OnRejected(f func(token string)) { c.rejected = f }

func (c *Client) unauthorized(req *http.Request) error {
	if _, token, ok := req.BasicAuth(); ok && c.rejected != nil {
		c.rejected(token)
	}
	return ErrUnauthorized
}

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
