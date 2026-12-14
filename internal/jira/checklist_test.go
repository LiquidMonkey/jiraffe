package jira

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/LiquidMonkey/jiraffe/internal/domain"
)

func TestChecklists(t *testing.T) {
	var calls int
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Method != http.MethodGet || r.URL.Path != "/rest/api/2/search/jql" {
			t.Errorf("request = %s %s", r.Method, r.URL.Path)
		}
		q := r.URL.Query()
		if got := q.Get("jql"); got != "key in (DEMO-1,DEMO-2,DEMO-3)" {
			t.Errorf("jql = %q", got)
		}
		if q.Get("properties") != "checklist" || q.Get("fields") != "key" {
			t.Errorf("properties=%q fields=%q", q.Get("properties"), q.Get("fields"))
		}
		if q.Get("nextPageToken") == "" {
			// First page: one checklist with a control character, one
			// empty checklist, one issue without the property.
			fmt.Fprint(w, `{"nextPageToken":"p2","isLast":false,"issues":[
				{"key":"DEMO-1","properties":{"checklist":{"allItems":3,"uncheckedItems":2,"allMandatoryItems":2,
					"uncheckedMandatoryItems":1,"items":"Fix spacing\u001b[31m Check colour"}}},
				{"key":"DEMO-2","properties":{"checklist":{"allItems":0,"uncheckedItems":0,"items":""}}}]}`)
			return
		}
		fmt.Fprint(w, `{"isLast":true,"issues":[{"key":"DEMO-3","properties":{}}]}`)
	})

	got, err := c.Checklists(context.Background(), []string{"DEMO-1", "DEMO-2", "bad) OR (1=1", "DEMO-3"})
	if err != nil {
		t.Fatal(err)
	}
	if calls != 2 {
		t.Errorf("calls = %d, want 2 (two pages)", calls)
	}
	want := domain.Checklist{Total: 3, Unchecked: 2, Mandatory: 2, UncheckedMandatory: 1, Items: "Fix spacing[31m Check colour"}
	if len(got) != 1 || got["DEMO-1"] != want {
		t.Errorf("checklists = %+v\nwant DEMO-1 = %+v", got, want)
	}
}

func TestChecklistsBatchesKeys(t *testing.T) {
	var sizes []int
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		jql := r.URL.Query().Get("jql")
		sizes = append(sizes, strings.Count(jql, ",")+1)
		fmt.Fprint(w, `{"isLast":true,"issues":[]}`)
	})
	keys := make([]string, 150)
	for i := range keys {
		keys[i] = fmt.Sprintf("DEMO-%d", i+1)
	}
	if _, err := c.Checklists(context.Background(), keys); err != nil {
		t.Fatal(err)
	}
	if len(sizes) != 2 || sizes[0] != 100 || sizes[1] != 50 {
		t.Errorf("batch sizes = %v, want [100 50]", sizes)
	}
}

func TestChecklistsNoKeysNoRequest(t *testing.T) {
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected request %s", r.URL)
	})
	got, err := c.Checklists(context.Background(), nil)
	if err != nil || len(got) != 0 {
		t.Errorf("got %v, %v", got, err)
	}
}
