package jira

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestAssignIssue(t *testing.T) {
	calls := 0
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		body, _ := io.ReadAll(r.Body)
		if r.Method != http.MethodPut || r.URL.Path != "/rest/api/2/issue/DEMO-652/assignee" {
			t.Errorf("request = %s %s", r.Method, r.URL.Path)
		}
		if got := r.Header.Get("Content-Type"); got != "application/json" {
			t.Errorf("content type = %q", got)
		}
		if string(body) != `{"accountId":"me-123"}` {
			t.Errorf("body = %s", body)
		}
		w.WriteHeader(http.StatusNoContent)
	})
	if err := c.AssignIssue(context.Background(), "DEMO-652", "me-123"); err != nil || calls != 1 {
		t.Errorf("err = %v, calls = %d", err, calls)
	}
}

func TestAssignIssueErrors(t *testing.T) {
	status := http.StatusForbidden
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(status)
		w.Write([]byte(`{"errorMessages":["You do not have permission to assign issues.\u001b[31m"]}`))
	})
	ctx := context.Background()

	err := c.AssignIssue(ctx, "DEMO-652", "me")
	if err == nil || !strings.Contains(err.Error(), "HTTP 403: You do not have permission") || strings.Contains(err.Error(), "\x1b") {
		t.Errorf("403: err = %v, want Jira's sanitized message", err)
	}
	status = http.StatusUnauthorized
	if err := c.AssignIssue(ctx, "DEMO-652", "me"); !errors.Is(err, ErrUnauthorized) {
		t.Errorf("401: err = %v", err)
	}
}

func TestAssignIssueRejectsBadInputWithoutRequest(t *testing.T) {
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected request %s %s", r.Method, r.URL)
	})
	for _, tc := range []struct{ key, account string }{
		{"../../myself", "me"},
		{"DEMO-652/../1", "me"},
		{"demo-652", "me"},
		{"DEMO-652", ""},
	} {
		if err := c.AssignIssue(context.Background(), tc.key, tc.account); err == nil {
			t.Errorf("AssignIssue(%q, %q) = nil, want an error", tc.key, tc.account)
		}
	}
}

func TestAssignIssueDoesNotFollowRedirects(t *testing.T) {
	var requests []string
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, r.Method+" "+r.URL.Path)
		if r.URL.Path == "/rest/api/2/issue/DEMO-1/assignee" {
			http.Redirect(w, r, "/elsewhere", http.StatusFound)
			return
		}
		w.WriteHeader(http.StatusOK)
	})
	err := c.AssignIssue(context.Background(), "DEMO-1", "me")
	if err == nil || !strings.Contains(err.Error(), "HTTP 302") || len(requests) != 1 {
		t.Errorf("err = %v, requests = %v; want an HTTP 302 error and no second request", err, requests)
	}
}

func TestAssignIssueRejectsOK(t *testing.T) {
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	if err := c.AssignIssue(context.Background(), "DEMO-1", "me"); err == nil {
		t.Error("a 200 is not Jira's assign answer; want an error")
	}
}
