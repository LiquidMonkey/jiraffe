package jira

import (
	"context"
	"net/http"
	"reflect"
	"testing"
)

func TestSearchBoards(t *testing.T) {
	var queries []string
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/rest/agile/1.0/board" {
			t.Errorf("request = %s %s", r.Method, r.URL.Path)
		}
		queries = append(queries, r.URL.RawQuery)
		if r.URL.Query().Get("projectKeyOrId") == "WEB" {
			// Board 7 again, plus one named differently.
			w.Write([]byte(`{"values":[{"id":7,"name":"Website","type":"scrum","location":{"projectKey":"WEB"}},
				{"id":9,"name":"Support","type":"kanban","location":{"projectKey":"WEB"}}]}`))
			return
		}
		w.Write([]byte(`{"values":[{"id":7,"name":"Website","type":"scrum","location":{"projectKey":"WEB"}},
			{"id":8,"name":"Web\u001b[2Jshop","type":"kanban","location":{"projectKey":"SHOP"}},
			{"id":0,"name":"broken"}]}`))
	})
	got, err := c.SearchBoards(context.Background(), " web ")
	if err != nil {
		t.Fatal(err)
	}
	want := []BoardRef{
		{ID: 7, Name: "Website", Scrum: true, Project: "WEB"},
		{ID: 8, Name: "Web[2Jshop", Project: "SHOP"},
		{ID: 9, Name: "Support", Project: "WEB"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
	if len(queries) != 2 || queries[0] != "maxResults=50&name=web" || queries[1] != "maxResults=50&projectKeyOrId=WEB" {
		t.Errorf("queries = %v", queries)
	}
}

func TestSearchBoardsUnknownProjectKeyIsNoError(t *testing.T) {
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Has("projectKeyOrId") {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Write([]byte(`{"values":[]}`))
	})
	got, err := c.SearchBoards(context.Background(), "nope")
	if err != nil || len(got) != 0 {
		t.Errorf("got %v, err %v; want nothing and no error", got, err)
	}
}

func TestSearchBoardsSkipsProjectLookupForLongText(t *testing.T) {
	calls := 0
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Write([]byte(`{"values":[]}`))
	})
	c.SearchBoards(context.Background(), "modules list")
	if calls != 1 {
		t.Errorf("calls = %d, want only the name search", calls)
	}
	if got, _ := c.SearchBoards(context.Background(), "  "); got != nil || calls != 1 {
		t.Error("empty query must not call Jira")
	}
}
