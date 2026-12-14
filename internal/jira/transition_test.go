package jira

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/LiquidMonkey/jiraffe/internal/domain"
)

func TestTransitions(t *testing.T) {
	fixture, err := os.ReadFile("testdata/transitions.json")
	if err != nil {
		t.Fatal(err)
	}
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/rest/api/2/issue/DEMO-652/transitions" {
			t.Errorf("request = %s %s", r.Method, r.URL.Path)
		}
		w.Write(fixture)
	})
	got, err := c.Transitions(context.Background(), "DEMO-652")
	if err != nil {
		t.Fatal(err)
	}
	// Unavailable and non-numeric transitions are dropped; names lose
	// their control characters (the ESC byte, so "[31m" is inert text).
	want := []domain.Transition{
		{ID: "11", Name: "To do", ToID: "10000", To: "To do", ToCategory: domain.CategoryToDo},
		{ID: "21", Name: "Start[31m work", ToID: "3", To: "In progress", ToCategory: domain.CategoryInProgress},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

func TestTransitionsRejectsBadKeyWithoutRequest(t *testing.T) {
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected request %s %s", r.Method, r.URL)
	})
	if _, err := c.Transitions(context.Background(), "../../myself"); err == nil {
		t.Error("want an error for a bad key")
	}
}

func TestTransitionIssue(t *testing.T) {
	calls := 0
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		body, _ := io.ReadAll(r.Body)
		if r.Method != http.MethodPost || r.URL.Path != "/rest/api/2/issue/DEMO-652/transitions" {
			t.Errorf("request = %s %s", r.Method, r.URL.Path)
		}
		if got := r.Header.Get("Content-Type"); got != "application/json" {
			t.Errorf("content type = %q", got)
		}
		if string(body) != `{"transition":{"id":"21"}}` {
			t.Errorf("body = %s", body)
		}
		w.WriteHeader(http.StatusNoContent)
	})
	if err := c.TransitionIssue(context.Background(), "DEMO-652", "21"); err != nil || calls != 1 {
		t.Errorf("err = %v, calls = %d", err, calls)
	}
}

func TestTransitionIssueErrors(t *testing.T) {
	status := http.StatusBadRequest
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(status)
		w.Write([]byte(`{"errorMessages":["Field Resolution is required.\u001b[31m"]}`))
	})
	ctx := context.Background()

	err := c.TransitionIssue(ctx, "DEMO-652", "21")
	if err == nil || !strings.Contains(err.Error(), "HTTP 400: Field Resolution is required.") || strings.Contains(err.Error(), "\x1b") {
		t.Errorf("400: err = %v, want Jira's sanitized message", err)
	}
	status = http.StatusUnauthorized
	if err := c.TransitionIssue(ctx, "DEMO-652", "21"); !errors.Is(err, ErrUnauthorized) {
		t.Errorf("401: err = %v", err)
	}
}

func TestTransitionIssueRejectsBadInputWithoutRequest(t *testing.T) {
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected request %s %s", r.Method, r.URL)
	})
	for _, tc := range []struct{ key, id string }{
		{"../../myself", "21"},
		{"DEMO-652/../1", "21"},
		{"demo-652", "21"},
		{"DEMO-652", ""},
		{"DEMO-652", "21\"}"},
		{"DEMO-652", "abc"},
	} {
		if err := c.TransitionIssue(context.Background(), tc.key, tc.id); err == nil {
			t.Errorf("TransitionIssue(%q, %q) = nil, want an error", tc.key, tc.id)
		}
	}
}

func TestTransitionIssueDoesNotFollowRedirects(t *testing.T) {
	var requests []string
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, r.Method+" "+r.URL.Path)
		if r.URL.Path == "/rest/api/2/issue/DEMO-1/transitions" {
			http.Redirect(w, r, "/elsewhere", http.StatusFound)
			return
		}
		w.WriteHeader(http.StatusOK)
	})
	err := c.TransitionIssue(context.Background(), "DEMO-1", "21")
	if err == nil || !strings.Contains(err.Error(), "HTTP 302") || len(requests) != 1 {
		t.Errorf("err = %v, requests = %v; want an HTTP 302 error and no second request", err, requests)
	}
}

func TestTransitionIssueRejectsOK(t *testing.T) {
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	if err := c.TransitionIssue(context.Background(), "DEMO-1", "21"); err == nil {
		t.Error("a 200 is not Jira's transition answer; want an error")
	}
}
