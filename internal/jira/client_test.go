package jira

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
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

func TestBoardIssues(t *testing.T) {
	fixture, err := os.ReadFile("testdata/board_issues.json")
	if err != nil {
		t.Fatal(err)
	}

	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/rest/agile/1.0/board/128/issue" {
			t.Errorf("path = %q", r.URL.Path)
		}
		if got := r.URL.Query().Get("fields"); got != issueFields {
			t.Errorf("fields = %q, want %q", got, issueFields)
		}
		user, pass, ok := r.BasicAuth()
		if !ok || user != "me@example.com" || pass != "secret-token" {
			t.Errorf("basic auth = %q/%q/%v", user, pass, ok)
		}
		w.Write(fixture)
	})

	got, err := c.BoardIssues(context.Background(), 128)
	if err != nil {
		t.Fatal(err)
	}
	if got.Total != 3 || len(got.Issues) != 3 {
		t.Fatalf("total=%d len=%d, want 3/3", got.Total, len(got.Issues))
	}

	first := got.Issues[0]
	want := domain.Issue{
		Key:            "DEMO-1",
		Summary:        "Upgrade search module",
		Status:         "Actief",
		StatusCategory: domain.CategoryInProgress,
		Assignee:       "Alex Backend",
		Updated:        time.Date(2026, 12, 1, 9, 15, 0, 0, time.UTC),
	}
	if first.Key != want.Key || first.Summary != want.Summary || first.Status != want.Status ||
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

	_, err := c.BoardIssues(context.Background(), 1)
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

	_, err := c.BoardIssues(context.Background(), 999)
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
