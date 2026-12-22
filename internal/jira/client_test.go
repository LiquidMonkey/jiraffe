package jira

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/LiquidMonkey/jiraffe/internal/domain"
)

func newTestServer(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	return New(srv.URL, "me@example.com", "secret-token", srv.Client())
}

func TestIssues(t *testing.T) {
	fixture, err := os.ReadFile("testdata/board_issues.json")
	if err != nil {
		t.Fatal(err)
	}

	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/rest/software/1.0/board/128/issue" {
			t.Errorf("path = %q", r.URL.Path)
		}
		if got := r.URL.Query().Get("fields"); got != issueFields {
			t.Errorf("fields = %q, want %q", got, issueFields)
		}
		if got := r.URL.Query().Get("jql"); got != openJQL {
			t.Errorf("jql = %q, want %q", got, openJQL)
		}
		user, pass, ok := r.BasicAuth()
		if !ok || user != "me@example.com" || pass != "secret-token" {
			t.Errorf("basic auth = %q/%q/%v", user, pass, ok)
		}
		w.Write(fixture)
	})

	got, err := c.Issues(context.Background(), Scope{BoardID: 128})
	if err != nil {
		t.Fatal(err)
	}
	if got.More || len(got.Issues) != 3 {
		t.Fatalf("more=%v len=%d, want all 3", got.More, len(got.Issues))
	}

	first := got.Issues[0]
	want := domain.Issue{
		Key:            "DEMO-1",
		Summary:        "Upgrade search module",
		Status:         "Actief",
		StatusID:       "3",
		StatusCategory: domain.CategoryInProgress,
		Assignee:       "Alex Backend",
		Updated:        time.Date(2026, 12, 1, 9, 15, 0, 0, time.UTC),
	}
	if first.Key != want.Key || first.Summary != want.Summary || first.Status != want.Status || first.StatusID != want.StatusID ||
		first.StatusCategory != want.StatusCategory || first.Assignee != want.Assignee || !first.Updated.Equal(want.Updated) {
		t.Errorf("issue[0] = %+v\nwant      %+v", first, want)
	}
	if first.Description != "h2. Goal\n* upgrade to 8.x" {
		t.Errorf("description = %q", first.Description)
	}
	if len(first.Comments) != 1 || first.CommentTotal != 3 || !first.CommentsTruncated() {
		t.Errorf("comments = %d of %d, want 1 of 3 (truncated)", len(first.Comments), first.CommentTotal)
	}
	if c := first.Comments[0]; c.AuthorID != "acc-po" || c.AuthorName != "Pat Client" || c.Body != "Any update?" || c.Created.IsZero() {
		t.Errorf("comment[0] = %+v", c)
	}
	if first.AssigneeID != "acc-me" || first.StatusChanged.IsZero() || first.Comments[0].AuthorType != "atlassian" {
		t.Errorf("assigneeID=%q statusChanged=%v authorType=%q", first.AssigneeID, first.StatusChanged, first.Comments[0].AuthorType)
	}
	wantAtt := []domain.Attachment{{ID: "10057", Filename: "screenshot menu.png", MimeType: "image/png", Size: 54718}}
	if !reflect.DeepEqual(first.Attachments, wantAtt) {
		t.Errorf("attachments = %+v, want %+v (non-numeric id dropped)", first.Attachments, wantAtt)
	}
	if first.Epic != "DEMO-10 Search revamp" || first.Parent != "" {
		t.Errorf("epic parent: epic = %q, parent = %q", first.Epic, first.Parent)
	}
	if got.Issues[1].Epic != "DEMO-20 Menu work" || got.Issues[1].Parent != "" {
		t.Errorf("legacy epic: epic = %q, parent = %q", got.Issues[1].Epic, got.Issues[1].Parent)
	}
	if got.Issues[2].Epic != "" || got.Issues[2].Parent != "" {
		t.Errorf("issue without parent: epic = %q, parent = %q", got.Issues[2].Epic, got.Issues[2].Parent)
	}
	if got.Issues[1].CommentsTruncated() {
		t.Error("issue without comments reported as truncated")
	}
	if got.Issues[1].Assignee != "" {
		t.Errorf("unassigned issue has assignee %q", got.Issues[1].Assignee)
	}
	if !got.Issues[2].Updated.IsZero() {
		t.Errorf("malformed timestamp parsed as %v, want zero", got.Issues[2].Updated)
	}
}

func TestBoardIssuesUnauthorized(t *testing.T) {
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	})

	_, err := c.Issues(context.Background(), Scope{BoardID: 1})
	if !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("err = %v, want ErrUnauthorized", err)
	}
	if strings.Contains(err.Error(), "secret-token") {
		t.Fatal("error message leaks the token")
	}
}

func TestBoardIssuesJiraError(t *testing.T) {
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		w.Write([]byte(`{"errorMessages":["The requested board cannot be viewed because it either does not exist or you do not have permission to view it."]}`))
	})

	_, err := c.Issues(context.Background(), Scope{BoardID: 999})
	if err == nil || !strings.Contains(err.Error(), "HTTP 404") || !strings.Contains(err.Error(), "does not exist") {
		t.Fatalf("err = %v, want HTTP 404 with Jira message", err)
	}
}

func TestComments(t *testing.T) {
	fixture, err := os.ReadFile("testdata/comments.json")
	if err != nil {
		t.Fatal(err)
	}
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/rest/api/2/issue/DEMO-1/comment" {
			t.Errorf("path = %q", r.URL.Path)
		}
		if got := r.URL.Query().Get("orderBy"); got != "-created" {
			t.Errorf("orderBy = %q", got)
		}
		w.Write(fixture)
	})

	got, err := c.Comments(context.Background(), "DEMO-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Body != "Any update?" || got[1].Body != "Done, please test." {
		t.Errorf("comments not oldest-first: %+v", got)
	}
}

func TestCommentsRejectsMalformedKey(t *testing.T) {
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("request sent for a malformed key: %s", r.URL.Path)
	})
	for _, k := range []string{"..", "X/..", "demo-1", ""} {
		if _, err := c.Comments(context.Background(), k); err == nil || !strings.Contains(err.Error(), "not an issue key") {
			t.Errorf("Comments(%q) err = %v, want not an issue key", k, err)
		}
	}
}

func TestIssuesScope(t *testing.T) {
	tests := []struct {
		name     string
		scope    Scope
		wantPath string
		wantJQL  string
	}{
		{"kanban digest", Scope{BoardID: 5}, "/rest/software/1.0/board/5/issue", openJQL},
		{"kanban all", Scope{BoardID: 5, IncludeDone: true}, "/rest/software/1.0/board/5/issue", ""},
		{"sprint digest", Scope{BoardID: 5, SprintID: 77}, "/rest/software/1.0/board/5/sprint/77/issue", openJQL},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != tt.wantPath {
					t.Errorf("path = %q, want %q", r.URL.Path, tt.wantPath)
				}
				if got := r.URL.Query().Get("jql"); got != tt.wantJQL {
					t.Errorf("jql = %q, want %q", got, tt.wantJQL)
				}
				w.Write([]byte(`{"isLast":true,"issues":[]}`))
			})
			if _, err := c.Issues(context.Background(), tt.scope); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestBoardSprintColumns(t *testing.T) {
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/rest/agile/1.0/board/7":
			w.Write([]byte(`{"id":7,"name":"Demo Backlog","type":"scrum"}`))
		case "/rest/agile/1.0/board/7/sprint":
			if r.URL.Query().Get("state") != "active,future" {
				t.Errorf("sprint state = %q", r.URL.Query().Get("state"))
			}
			w.Write([]byte(`{"isLast":true,"values":[{"id":43,"name":"Sprint 10","state":"future"},{"id":42,"name":"Sprint 9","state":"active","endDate":"2026-12-17T22:00:00.000Z"}]}`))
		case "/rest/agile/1.0/board/7/configuration":
			w.Write([]byte(`{"columnConfig":{"columns":[{"name":"Backlog","statuses":[]},{"name":"Actief","statuses":[{"id":"3"},{"id":"10204"}]}]}}`))
		default:
			t.Errorf("unexpected path %q", r.URL.Path)
		}
	})
	ctx := context.Background()

	info, err := c.Board(ctx, 7)
	if err != nil || info.Name != "Demo Backlog" || !info.Scrum {
		t.Errorf("Board = %+v, %v", info, err)
	}
	sprints, err := c.OpenSprints(ctx, 7)
	want := []Sprint{{ID: 42, Name: "Sprint 9", Active: true, End: time.Date(2026, 12, 17, 22, 0, 0, 0, time.UTC)}, {ID: 43, Name: "Sprint 10"}}
	if err != nil || !reflect.DeepEqual(sprints, want) {
		t.Errorf("OpenSprints = %+v, %v; want active first: %+v", sprints, err, want)
	}
	cols, err := c.Columns(ctx, 7)
	if err != nil || len(cols) != 2 || cols[1].Name != "Actief" || len(cols[1].StatusIDs) != 2 || cols[1].StatusIDs[1] != "10204" {
		t.Errorf("Columns = %+v, %v", cols, err)
	}
}

func TestNoOpenSprints(t *testing.T) {
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"values":[]}`))
	})
	if sprints, err := c.OpenSprints(context.Background(), 7); len(sprints) != 0 || err != nil {
		t.Errorf("sprints=%v err=%v, want none and no error", sprints, err)
	}
}

func TestOpenSprintsPaginates(t *testing.T) {
	var starts []string
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		start := r.URL.Query().Get("startAt")
		starts = append(starts, start)
		if start == "0" {
			w.Write([]byte(`{"isLast":false,"values":[{"id":1,"name":"A","state":"future"}]}`))
			return
		}
		w.Write([]byte(`{"isLast":true,"values":[{"id":2,"name":"B","state":"active"}]}`))
	})
	sprints, err := c.OpenSprints(context.Background(), 7)
	if err != nil || len(sprints) != 2 || sprints[0].ID != 2 || strings.Join(starts, ",") != "0,1" {
		t.Errorf("sprints=%+v err=%v startAt=%v", sprints, err, starts)
	}
}

func TestIssuesPaginates(t *testing.T) {
	var tokens []string
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		tokens = append(tokens, q.Get("nextPageToken"))
		if q.Has("startAt") {
			t.Error("startAt sent to a token-paged endpoint")
		}
		if got := q["reconcileIssues"]; !reflect.DeepEqual(got, []string{"11", "12"}) {
			t.Errorf("reconcileIssues = %v, want the same ids on every page", got)
		}
		if q.Get("nextPageToken") == "" {
			w.Write([]byte(`{"nextPageToken":"t2","isLast":false,"issues":[{"key":"P-1","id":"11"},{"key":"P-2","id":"x"}]}`))
			return
		}
		w.Write([]byte(`{"isLast":true,"issues":[{"key":"P-3"}]}`))
	})

	got, err := c.Issues(context.Background(), Scope{BoardID: 1, Changed: []string{"11", "12"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Issues) != 3 || got.Issues[2].Key != "P-3" || got.More {
		t.Errorf("got %d issues (more %v), want all 3", len(got.Issues), got.More)
	}
	if got.Issues[0].ID != "11" || got.Issues[1].ID != "" {
		t.Errorf("ids = %q, %q; want 11 and a non-number dropped", got.Issues[0].ID, got.Issues[1].ID)
	}
	if strings.Join(tokens, ",") != ",t2" {
		t.Errorf("tokens = %q", tokens)
	}
}

func TestIssuesReconcilesTheLastFifty(t *testing.T) {
	var ids []string
	for i := range 60 {
		ids = append(ids, strconv.Itoa(i))
	}
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query()["reconcileIssues"]; !reflect.DeepEqual(got, ids[10:]) {
			t.Errorf("reconcileIssues = %v, want the last 50", got)
		}
		w.Write([]byte(`{"isLast":true,"issues":[]}`))
	})
	if _, err := c.Issues(context.Background(), Scope{BoardID: 1, Changed: ids}); err != nil {
		t.Fatal(err)
	}
}

func TestIssuesStopsWithoutALastPage(t *testing.T) {
	for name, tt := range map[string]struct {
		page  string
		calls int
	}{
		"empty page":     {`{"nextPageToken":"t","issues":[]}`, 1},
		"repeated token": {`{"nextPageToken":"t","issues":[{"key":"P-1"}]}`, 2},
	} {
		calls := 0
		c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
			calls++
			w.Write([]byte(tt.page))
		})
		got, err := c.Issues(context.Background(), Scope{BoardID: 1})
		if err != nil || calls != tt.calls || !got.More {
			t.Errorf("%s: calls=%d more=%v err=%v, want %d calls and more", name, calls, got.More, err, tt.calls)
		}
	}
}

func TestMyselfAndUser(t *testing.T) {
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/rest/api/2/myself":
			w.Write([]byte(`{"accountId":"me-1","accountType":"atlassian"}`))
		case "/rest/api/2/user":
			if r.URL.Query().Get("accountId") != "u-1" || r.URL.Query().Get("expand") != "groups" {
				t.Errorf("query = %v", r.URL.Query())
			}
			w.Write([]byte(`{"accountId":"u-1","accountType":"atlassian","groups":{"size":2,"items":[{"name":"flink-backend"},{"name":"jira-software-users"}]}}`))
		default:
			t.Errorf("unexpected path %q", r.URL.Path)
		}
	})
	ctx := context.Background()
	if id, err := c.Myself(ctx); err != nil || id != "me-1" {
		t.Errorf("Myself = %q, %v", id, err)
	}
	u, err := c.User(ctx, "u-1")
	if err != nil || u.AccountType != "atlassian" || len(u.Groups) != 2 || u.Groups[0] != "flink-backend" {
		t.Errorf("User = %+v, %v", u, err)
	}
}

func TestIssuesStopsAtMaxIssues(t *testing.T) {
	calls := 0
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		start := (calls - 1) * pageSize
		var issues []string
		for i := range pageSize {
			issues = append(issues, fmt.Sprintf(`{"key":"P-%d"}`, start+i))
		}
		fmt.Fprintf(w, `{"nextPageToken":"t%d","issues":[%s]}`, calls, strings.Join(issues, ","))
	})
	got, err := c.Issues(context.Background(), Scope{BoardID: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Issues) != maxIssues || !got.More || calls != maxIssues/pageSize {
		t.Errorf("got %d issues in %d calls (more %v), want %d in %d", len(got.Issues), calls, got.More, maxIssues, maxIssues/pageSize)
	}
}

func TestRedirectToOtherOriginRefused(t *testing.T) {
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, _, ok := r.BasicAuth(); ok {
			t.Error("credentials sent to another origin")
		}
		w.Write([]byte(`{}`))
	}))
	t.Cleanup(other.Close)
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+r.URL.Path, http.StatusFound)
	})
	_, err := c.Board(context.Background(), 1)
	if !errors.Is(err, errRedirect) {
		t.Fatalf("err = %v, want errRedirect", err)
	}
}

func TestRedirectWithinOriginFollowed(t *testing.T) {
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/rest/agile/1.0/board/1" {
			http.Redirect(w, r, "/moved", http.StatusFound)
			return
		}
		w.Write([]byte(`{"name":"Moved","type":"kanban"}`))
	})
	info, err := c.Board(context.Background(), 1)
	if err != nil || info.Name != "Moved" {
		t.Fatalf("Board = %+v, %v", info, err)
	}
}

func TestResponseSizeCapped(t *testing.T) {
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"name":"` + strings.Repeat("x", 2048) + `"}`))
	})
	c.maxBody = 1024
	_, err := c.Board(context.Background(), 1)
	var tooBig *http.MaxBytesError
	if !errors.As(err, &tooBig) {
		t.Fatalf("err = %v, want MaxBytesError", err)
	}
}

// A token source is asked when a request needs the token; when it fails,
// no request goes out.
func TestTokenSource(t *testing.T) {
	var requests int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if _, pass, _ := r.BasicAuth(); pass != "from-source" {
			t.Errorf("token = %q, want the source's", pass)
		}
		fmt.Fprint(w, `{"accountId":"me"}`)
	}))
	t.Cleanup(srv.Close)

	failing := NewWithTokenSource(srv.URL, "me@example.com", func(context.Context) (string, error) {
		return "", errors.New("vault locked")
	}, srv.Client())
	if _, err := failing.Myself(context.Background()); err == nil || !strings.Contains(err.Error(), "vault locked") {
		t.Fatalf("err = %v, want the source's error", err)
	}
	if requests != 0 {
		t.Fatalf("%d request(s) sent without a token", requests)
	}

	c := NewWithTokenSource(srv.URL, "me@example.com", func(context.Context) (string, error) {
		return "from-source", nil
	}, srv.Client())
	if id, err := c.Myself(context.Background()); err != nil || id != "me" {
		t.Fatalf("Myself = %q, %v", id, err)
	}
}

// A 401 hands the rejected token to OnRejected, so a cache can drop it.
func TestOnRejected(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	t.Cleanup(srv.Close)

	c := New(srv.URL, "me@example.com", "bad-token", srv.Client())
	var rejected []string
	c.OnRejected(func(tok string) { rejected = append(rejected, tok) })
	ctx := context.Background()
	if _, err := c.Myself(ctx); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("Myself: err = %v, want ErrUnauthorized", err)
	}
	if err := c.AssignIssue(ctx, "DEMO-1", "me"); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("AssignIssue: err = %v, want ErrUnauthorized", err)
	}
	if err := c.TransitionIssue(ctx, "DEMO-1", "21"); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("TransitionIssue: err = %v, want ErrUnauthorized", err)
	}
	if len(rejected) != 3 || rejected[0] != "bad-token" || rejected[2] != "bad-token" {
		t.Fatalf("rejected = %q, want bad-token three times", rejected)
	}
}
