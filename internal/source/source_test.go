package source

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/LiquidMonkey/jiraffe/internal/config"
	"github.com/LiquidMonkey/jiraffe/internal/domain"
	"github.com/LiquidMonkey/jiraffe/internal/jira"
)

// Counts calls per path.
type fakeJira struct {
	t         *testing.T
	boardType string
	// Open-sprints response; empty means one active Sprint 9.
	sprints string
	// User lookup for these accountIds fails once.
	userFails      map[string]bool
	checklistFails bool

	mu    sync.Mutex
	calls map[string]int
	// The last reconcileIssues sent.
	reconciled []string
}

var groups = map[string]string{
	"col":    `["flink-backend","jira-software-users"]`,
	"po":     `["flink-product-owner","confluence-users"]`,
	"client": `["jira-software-users"]`,
}

const comment = `{"author":{"accountId":%q,"accountType":%q,"displayName":%q},"body":"x","created":"2026-12-0%dT10:00:00.000+0100"}`

func (f *fakeJira) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	f.calls[r.URL.Path]++
	if ids := r.URL.Query()["reconcileIssues"]; ids != nil {
		f.reconciled = ids
	}
	f.mu.Unlock()

	switch p := r.URL.Path; {
	case p == "/rest/api/2/myself":
		fmt.Fprint(w, `{"accountId":"me"}`)
	case p == "/rest/agile/1.0/board/7":
		fmt.Fprintf(w, `{"name":"Demo","type":%q}`, f.boardType)
	case p == "/rest/agile/1.0/board/7/sprint":
		if f.sprints != "" {
			fmt.Fprint(w, f.sprints)
			return
		}
		fmt.Fprint(w, `{"isLast":true,"values":[{"id":9,"name":"Sprint 9","state":"active"}]}`)
	case p == "/rest/agile/1.0/board/7/configuration":
		fmt.Fprint(w, `{"columnConfig":{"columns":[{"name":"Actief","statuses":[{"id":"3"}]}]}}`)
	case p == "/rest/software/1.0/board/7/sprint/9/issue", p == "/rest/software/1.0/board/7/sprint/10/issue", p == "/rest/software/1.0/board/7/issue":
		embedded := fmt.Sprintf(comment, "col", "atlassian", "Colleague", 1)
		fmt.Fprintf(w, `{"isLast":true,"issues":[{"id":"11","key":"A-1","fields":{"summary":"s","status":{"id":"3","name":"Actief","statusCategory":{"key":"indeterminate"}},
			"comment":{"total":25,"comments":[%s]}}}]}`, embedded)
	case p == "/rest/api/2/issue/A-1/comment":
		// Newest first, as requested with orderBy=-created.
		fmt.Fprintf(w, `{"total":25,"comments":[%s,%s,%s,%s,%s]}`,
			fmt.Sprintf(comment, "bot", "app", "Automation", 6),
			fmt.Sprintf(comment, "client", "atlassian", "Client", 5),
			fmt.Sprintf(comment, "po", "atlassian", "Product Owner", 4),
			fmt.Sprintf(comment, "col", "atlassian", "Colleague", 3),
			fmt.Sprintf(comment, "me", "atlassian", "Me", 2))
	case p == "/rest/api/2/search/jql":
		if f.checklistFails {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		if got := r.URL.Query().Get("jql"); got != "key in (A-1)" {
			f.t.Errorf("checklist jql = %q", got)
		}
		fmt.Fprint(w, `{"isLast":true,"issues":[{"key":"A-1","properties":{"checklist":{"allItems":2,"uncheckedItems":1,"items":"a b"}}}]}`)
	case p == "/rest/api/2/user":
		id := r.URL.Query().Get("accountId")
		f.mu.Lock()
		fail := f.userFails[id]
		delete(f.userFails, id)
		f.mu.Unlock()
		if fail {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		g, ok := groups[id]
		if !ok {
			f.t.Errorf("unexpected user lookup for %q", id)
			g = "[]"
		}
		var items []string
		for _, name := range strings.Split(strings.Trim(g, "[]"), ",") {
			items = append(items, fmt.Sprintf(`{"name":%s}`, name))
		}
		fmt.Fprintf(w, `{"accountId":%q,"accountType":"atlassian","groups":{"items":[%s]}}`, id, strings.Join(items, ","))
	default:
		f.t.Errorf("unexpected request %s", r.URL)
		w.WriteHeader(http.StatusNotFound)
	}
}

func (f *fakeJira) count(path string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls[path]
}

func newTestSource(t *testing.T, boardType string, userFails ...string) (*Source, *fakeJira) {
	t.Helper()
	return newSprintSource(t, boardType, "", "", userFails...)
}

// Empty sprints uses the default open-sprints response.
func newSprintSource(t *testing.T, boardType, sprint, sprints string, userFails ...string) (*Source, *fakeJira) {
	t.Helper()
	f := &fakeJira{t: t, boardType: boardType, sprints: sprints, calls: map[string]int{}, userFails: map[string]bool{}}
	for _, id := range userFails {
		f.userFails[id] = true
	}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	cfg := config.Config{
		POGroups:              config.DefaultPOGroups,
		InternalGroupPrefixes: config.DefaultInternalGroupPrefixes,
		StaleDays:             5,
	}
	return New(jira.New(srv.URL, "me@example.com", "tok", srv.Client()), 7, sprint, cfg), f
}

func roles(is domain.Issue) string {
	var out []string
	for _, c := range is.Comments {
		out = append(out, c.AuthorName+"="+c.Role.Label())
	}
	return strings.Join(out, " ")
}

func TestScrumBoardScopedToActiveSprint(t *testing.T) {
	s, f := newTestSource(t, "scrum")
	b, err := s.Board(context.Background(), false)
	if err != nil {
		t.Fatal(err)
	}
	if b.Name != "Demo" || b.Sprint != "Sprint 9" || b.SprintID != 9 || !b.SprintStarted || b.Me != "me" || b.StaleDays != 5 || len(b.Columns) != 1 {
		t.Errorf("board = %+v", b)
	}
	if f.count("/rest/software/1.0/board/7/sprint/9/issue") != 1 || f.count("/rest/software/1.0/board/7/issue") != 0 {
		t.Error("scrum board not scoped to the active sprint")
	}
}

func TestKanbanBoardHasNoSprint(t *testing.T) {
	s, f := newTestSource(t, "kanban")
	b, err := s.Board(context.Background(), true)
	if err != nil {
		t.Fatal(err)
	}
	if b.Sprint != "" || b.SprintID != 0 || f.count("/rest/agile/1.0/board/7/sprint") != 0 || f.count("/rest/software/1.0/board/7/issue") != 1 {
		t.Errorf("kanban: sprint=%q sprint calls=%d", b.Sprint, f.count("/rest/agile/1.0/board/7/sprint"))
	}
}

func TestScrumBoardFallsBackToFutureSprint(t *testing.T) {
	s, f := newSprintSource(t, "scrum", "", `{"isLast":true,"values":[{"id":9,"name":"Q4","state":"future"},{"id":10,"name":"Q1","state":"future"}]}`)
	b, err := s.Board(context.Background(), false)
	if err != nil {
		t.Fatal(err)
	}
	if b.Sprint != "Q4" || b.SprintStarted || f.count("/rest/software/1.0/board/7/sprint/9/issue") != 1 {
		t.Errorf("sprint=%q started=%v, want the first future sprint, not started", b.Sprint, b.SprintStarted)
	}
}

func TestScrumBoardWithoutOpenSprintShowsWholeBoard(t *testing.T) {
	s, f := newSprintSource(t, "scrum", "", `{"isLast":true,"values":[]}`)
	b, err := s.Board(context.Background(), false)
	if err != nil {
		t.Fatal(err)
	}
	if b.Sprint != "" || f.count("/rest/software/1.0/board/7/issue") != 1 {
		t.Errorf("sprint=%q, want the whole board", b.Sprint)
	}
}

func TestChosenSprintOnKanbanBoardFails(t *testing.T) {
	s, _ := newSprintSource(t, "kanban", "Q4", "")
	if _, err := s.Board(context.Background(), false); err == nil || !strings.Contains(err.Error(), "kanban") {
		t.Errorf("err = %v, want a kanban error", err)
	}
}

func TestUnknownSprintFails(t *testing.T) {
	s, f := newSprintSource(t, "scrum", "nope", "")
	_, err := s.Board(context.Background(), false)
	if err == nil || !strings.Contains(err.Error(), `"Sprint 9" (9)`) {
		t.Errorf("err = %v, want one naming the open sprints", err)
	}
	if f.count("/rest/software/1.0/board/7/issue") != 0 {
		t.Error("fetched issues despite the bad sprint")
	}
}

func TestPickSprint(t *testing.T) {
	sprints := []jira.Sprint{
		{ID: 1, Name: "Sprint 12", Active: true},
		{ID: 2, Name: "Release Q4 2026"},
		{ID: 3, Name: "Release Q1 2027"},
		{ID: 4, Name: "Sprint 1"},
	}
	for _, tc := range []struct {
		want   string
		id     int
		errHas string
	}{
		{want: "", id: 1},
		{want: "3", id: 3},
		{want: "release q4 2026", id: 2},
		{want: "Q1", id: 3},
		{want: "Sprint 1", id: 4}, // exact name beats the "Sprint 12" substring match
		{want: "release", errHas: "be more specific"},
		{want: "99", errHas: "no active or future sprint"},
	} {
		sp, err := pickSprint(sprints, tc.want)
		if tc.errHas != "" {
			if err == nil || !strings.Contains(err.Error(), tc.errHas) {
				t.Errorf("pickSprint(%q) err = %v, want %q", tc.want, err, tc.errHas)
			}
			continue
		}
		if err != nil || sp.ID != tc.id {
			t.Errorf("pickSprint(%q) = %+v, %v; want id %d", tc.want, sp, err, tc.id)
		}
	}
	if sp, err := pickSprint(nil, ""); err != nil || sp.ID != 0 {
		t.Errorf("no sprints, no choice: %+v, %v; want the whole board", sp, err)
	}
	if _, err := pickSprint(nil, "Q4"); err == nil {
		t.Error("no sprints, a choice: want an error")
	}
}

func TestTruncatedCommentsCompletedAndRolesResolved(t *testing.T) {
	s, f := newTestSource(t, "scrum")
	b, err := s.Board(context.Background(), false)
	if err != nil {
		t.Fatal(err)
	}
	is := b.Issues[0]
	want := "Me=me Colleague=INT Product Owner=PO Client=PO Automation=bot"
	if got := roles(is); got != want {
		t.Errorf("roles = %q\nwant    %q", got, want)
	}
	if f.count("/rest/api/2/issue/A-1/comment") != 1 {
		t.Error("truncated comments were not completed")
	}
}

func TestMetadataAndRolesCachedAcrossLoads(t *testing.T) {
	s, f := newTestSource(t, "scrum")
	for range 2 {
		if _, err := s.Board(context.Background(), false); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range []string{"/rest/api/2/myself", "/rest/agile/1.0/board/7", "/rest/agile/1.0/board/7/sprint", "/rest/agile/1.0/board/7/configuration"} {
		if n := f.count(p); n != 1 {
			t.Errorf("%s fetched %d times, want 1", p, n)
		}
	}
	// One lookup per human author who is not me: col, po, client.
	if n := f.count("/rest/api/2/user"); n != 3 {
		t.Errorf("user lookups = %d, want 3 (me and bots need none)", n)
	}
}

func TestRefetchMovesToTheNewSprint(t *testing.T) {
	const next = `{"isLast":true,"values":[{"id":10,"name":"Sprint 10","state":"active"}]}`
	for _, tt := range []struct{ choice, want string }{{"", "Sprint 10"}, {"Sprint 9", "Sprint 9"}} {
		s, f := newSprintSource(t, "scrum", tt.choice, "")
		if _, err := s.Board(context.Background(), false); err != nil {
			t.Fatal(err)
		}
		f.sprints = next // Sprint 9 ended
		if b, _ := s.Board(context.Background(), false); b.Sprint != "Sprint 9" {
			t.Errorf("choice %q: sprint = %q before Refetch, want the cached one", tt.choice, b.Sprint)
		}
		s.Refetch()
		b, err := s.Board(context.Background(), false)
		if err != nil || b.Sprint != tt.want {
			t.Errorf("choice %q: sprint = %q, %v; want %q", tt.choice, b.Sprint, err, tt.want)
		}
		if n := f.count("/rest/agile/1.0/board/7/configuration"); n != 2 {
			t.Errorf("columns fetched %d times, want 2", n)
		}
	}
}

func TestWrittenIssuesAreReconciled(t *testing.T) {
	s, f := newTestSource(t, "kanban")
	if _, err := s.Board(context.Background(), false); err != nil || f.reconciled != nil {
		t.Fatalf("reconciled = %v, %v; want none before a write", f.reconciled, err)
	}
	for _, id := range []string{"11", "11", "", "12"} {
		s.Wrote(id)
	}
	if _, err := s.Board(context.Background(), false); err != nil || strings.Join(f.reconciled, ",") != "11,12" {
		t.Errorf("reconciled = %v, %v; want 11 and 12", f.reconciled, err)
	}
}

func TestFailedLookupRetriedOnNextLoad(t *testing.T) {
	s, _ := newTestSource(t, "scrum", "po")
	b, err := s.Board(context.Background(), false)
	if err != nil {
		t.Fatal(err)
	}
	if got := roles(b.Issues[0]); !strings.Contains(got, "Product Owner=?") {
		t.Errorf("failed lookup should give ?, got %q", got)
	}
	b, err = s.Board(context.Background(), false)
	if err != nil {
		t.Fatal(err)
	}
	if got := roles(b.Issues[0]); !strings.Contains(got, "Product Owner=PO") {
		t.Errorf("failed lookup was cached, got %q", got)
	}
}

func TestChecklistsAdded(t *testing.T) {
	s, _ := newTestSource(t, "kanban")
	b, err := s.Board(context.Background(), false)
	if err != nil {
		t.Fatal(err)
	}
	want := domain.Checklist{Total: 2, Unchecked: 1, Items: "a b"}
	if got := b.Issues[0].Checklist; got != want {
		t.Errorf("checklist = %+v, want %+v", got, want)
	}
}

func TestChecklistFailureKeepsBoard(t *testing.T) {
	s, f := newTestSource(t, "kanban")
	f.checklistFails = true
	b, err := s.Board(context.Background(), false)
	if err != nil {
		t.Fatalf("board failed with checklist error: %v", err)
	}
	if len(b.Issues) != 1 || b.Issues[0].Checklist != (domain.Checklist{}) {
		t.Errorf("issues = %+v", b.Issues)
	}
}

func TestSprintByIDNeverMatchesNames(t *testing.T) {
	sprints := []jira.Sprint{{ID: 1, Name: "Release 2025-12", Active: true}, {ID: 7, Name: "Next"}}
	if sp, err := sprintByID(sprints, 7); err != nil || sp.ID != 7 {
		t.Errorf("sprintByID(7) = %v, %v", sp, err)
	}
	// Sprint 12 closed since it was picked: no match on "…-12" in a name.
	if sp, err := sprintByID(sprints, 12); err == nil || !strings.Contains(err.Error(), "sprint 12 is no longer") {
		t.Errorf("sprintByID(12) = %v, %v, want a closed-sprint error", sp, err)
	}
}
