package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LiquidMonkey/jiraffe/internal/domain"
)

var t0 = time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)

// The state dir does not exist yet; the clock is fixed.
func newStore(t *testing.T) (*Store, *time.Time) {
	t.Helper()
	now := t0
	s := New(filepath.Join(t.TempDir(), "jiraffe", "state.json"))
	s.now = func() time.Time { return now }
	return s, &now
}

func issue(key string, updated time.Time) domain.Issue {
	return domain.Issue{Key: key, Updated: updated}
}

// changed is the keys of the issues with any change, as the UI works it out.
func changed(h *History, issues []domain.Issue) (map[string]bool, error) {
	seen, err := h.Seen(0, issues)
	if seen == nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, is := range issues {
		if s, ok := seen[is.Key]; ok && domain.Diff(s, is, "").Any() {
			out[is.Key] = true
		}
	}
	return out, err
}

func TestPath(t *testing.T) {
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	if got := Path(env(map[string]string{"HOME": "/home/u"})); got != "/home/u/.local/state/jiraffe/state.json" {
		t.Errorf("Path = %q", got)
	}
	if got := Path(env(map[string]string{"HOME": "/home/u", "XDG_STATE_HOME": "/xdg"})); got != "/xdg/jiraffe/state.json" {
		t.Errorf("Path = %q", got)
	}
}

func TestFirstLookMarksNothingThenChangesShow(t *testing.T) {
	s, _ := newStore(t)
	h := NewHistory(s, 112, true, true)
	issues := []domain.Issue{issue("D-1", t0.Add(-time.Hour)), issue("D-2", t0.Add(-time.Hour))}

	got, err := changed(h, issues)
	if err != nil || len(got) != 0 {
		t.Fatalf("first look: changed=%v err=%v, want nothing", got, err)
	}
	// Next run: D-2's summary changed in Jira, D-3 is new.
	issues[1].Updated, issues[1].Summary = t0, "renamed"
	issues = append(issues, issue("D-3", t0))
	got, err = changed(NewHistory(s, 112, true, true), issues)
	if err != nil || len(got) != 1 || !got["D-2"] {
		t.Errorf("changed = %v (err %v), want only D-2: new issues are not marked", got, err)
	}
	// Seeing D-2 clears it; D-3 was recorded silently and stays clear.
	if err := h.MarkSeen(issues[1]); err != nil {
		t.Fatal(err)
	}
	if got, _ = changed(h, issues); len(got) != 0 {
		t.Errorf("after MarkSeen changed = %v, want nothing", got)
	}
}

// An update to a field jiraffe does not show (rank, sprint) is no change.
func TestUpdateWithoutVisibleChangeIsNoChange(t *testing.T) {
	s, _ := newStore(t)
	h := NewHistory(s, 1, true, true)
	is := issue("D-1", t0.Add(-time.Hour))
	h.Seen(0, []domain.Issue{is})
	is.Updated = t0
	if got, _ := changed(h, []domain.Issue{is}); len(got) != 0 {
		t.Errorf("changed = %v, want nothing", got)
	}
}

// MarkStatusSeen clears a status change but keeps other changes.
func TestMarkStatusSeenKeepsOtherChanges(t *testing.T) {
	s, _ := newStore(t)
	h := NewHistory(s, 1, true, true)
	a := domain.Issue{Key: "D-1", Updated: t0.Add(-time.Hour), StatusID: "1", Status: "To do"}
	b := domain.Issue{Key: "D-2", Updated: t0.Add(-time.Hour), StatusID: "1", Status: "To do"}
	h.Seen(0, []domain.Issue{a, b})
	a.Updated, a.StatusID, a.Status = t0, "3", "Doing"
	b.Updated, b.StatusID, b.Status, b.Summary = t0, "3", "Doing", "renamed"
	if err := h.MarkStatusSeen(a, b); err != nil {
		t.Fatal(err)
	}
	seen, _ := h.Seen(0, []domain.Issue{a, b})
	if c := domain.Diff(seen["D-1"], a, ""); c.Any() {
		t.Errorf("D-1 still changed: %+v", c)
	}
	if c := domain.Diff(seen["D-2"], b, ""); c.StatusMoved || !c.Summary {
		t.Errorf("D-2 = %+v, want the summary change only", c)
	}
}

// Entries from before snapshots: an unchanged issue gets a snapshot
// silently, an updated one is an unknown change.
func TestEntryWithoutSnapshot(t *testing.T) {
	s, _ := newStore(t)
	s.Update(1, func(b *Board) {
		b.Seen = map[string]time.Time{"D-1": t0, "D-2": t0.Add(-time.Hour)}
	})
	h := NewHistory(s, 1, true, true)
	issues := []domain.Issue{issue("D-1", t0), issue("D-2", t0)}
	seen, err := h.Seen(0, issues)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := seen["D-1"]; ok {
		t.Errorf("unchanged legacy entry returned: %+v", seen["D-1"])
	}
	if c := domain.Diff(seen["D-2"], issues[1], ""); !c.Unknown || !c.Content() {
		t.Errorf("D-2 = %+v, want an unknown change", c)
	}
	st, _ := s.Load()
	if _, ok := st.Boards["1"].Snaps["D-1"]; !ok {
		t.Error("D-1 got no snapshot")
	}
}

func TestMarkSeenNeverMovesBack(t *testing.T) {
	s, _ := newStore(t)
	h := NewHistory(s, 1, false, true)
	h.MarkSeen(issue("D-1", t0))
	h.MarkSeen(issue("D-1", t0.Add(-time.Hour)))
	st, _ := s.Load()
	if got := st.Boards["1"].Seen["D-1"]; !got.Equal(t0) {
		t.Errorf("seen = %v, want %v", got, t0)
	}
}

func TestSettingsOff(t *testing.T) {
	s, _ := newStore(t)
	h := NewHistory(s, 1, false, false)
	if err := h.Opened("Board"); err != nil {
		t.Fatal(err)
	}
	if got, err := changed(h, []domain.Issue{issue("D-1", t0)}); got != nil || err != nil {
		t.Errorf("tracking off: changed=%v err=%v", got, err)
	}
	h.MarkSeen(issue("D-1", t0))
	if _, err := os.Stat(s.path); !os.IsNotExist(err) {
		t.Errorf("with both settings off no file may be written (stat err %v)", err)
	}
}

func TestRecentOnlyAndTrackOnly(t *testing.T) {
	s, _ := newStore(t)
	NewHistory(s, 1, true, false).Opened("Website")
	NewHistory(s, 2, false, true).Seen(0, []domain.Issue{issue("D-1", t0)})
	st, err := s.Load()
	if err != nil {
		t.Fatal(err)
	}
	if b := st.Boards["1"]; b == nil || b.Name != "Website" || !b.Recent || b.Seen != nil {
		t.Errorf("board 1 = %+v, want recent, no seen times", b)
	}
	if b := st.Boards["2"]; b == nil || b.Recent || len(b.Seen) != 1 {
		t.Errorf("board 2 = %+v, want seen times, not recent", b)
	}
}

func TestUpdateKeepsOtherBoards(t *testing.T) {
	// Two jiraffe windows: each save re-reads the file.
	s, _ := newStore(t)
	other := New(s.path)
	other.now = s.now
	NewHistory(s, 1, true, false).Opened("One")
	NewHistory(other, 2, true, false).Opened("Two")
	NewHistory(s, 1, true, false).Opened("One again")
	st, _ := s.Load()
	if len(st.Boards) != 2 || st.Boards["2"].Name != "Two" || st.Boards["1"].Name != "One again" {
		t.Errorf("boards = %+v", st.Boards)
	}
}

func TestPrune(t *testing.T) {
	s, now := newStore(t)
	NewHistory(s, 1, true, true).Seen(0, []domain.Issue{issue("OLD", t0.Add(-100*24*time.Hour)), issue("NEW", t0)})
	NewHistory(s, 2, true, false).Opened("Stale board")

	*now = t0.Add(60 * 24 * time.Hour)
	NewHistory(s, 1, true, true).Opened("Board") // any save prunes
	st, _ := s.Load()
	if _, ok := st.Boards["1"].Seen["OLD"]; !ok {
		t.Error("quiet issue that was on the board 60 days ago was dropped")
	}
	if _, ok := st.Boards["1"].Seen["NEW"]; !ok {
		t.Error("recent issue was dropped")
	}
	if _, ok := st.Boards["2"]; !ok {
		t.Error("board opened 60 days ago was dropped")
	}

	*now = t0.Add(91 * 24 * time.Hour)
	NewHistory(s, 1, true, true).Opened("Board")
	if st, _ = s.Load(); st.Boards["2"] != nil {
		t.Error("board not opened for 91 days was kept")
	}
	if b := st.Boards["1"]; len(b.Seen)+len(b.Snaps)+len(b.Loaded)+len(b.Looks) != 0 {
		t.Errorf("issues neither updated nor loaded for 91 days were kept: %+v", b)
	}
}

func TestForget(t *testing.T) {
	s, _ := newStore(t)
	NewHistory(s, 1, true, true).Opened("One")
	NewHistory(s, 2, true, true).Opened("Two")
	if err := s.Forget(1); err != nil {
		t.Fatal(err)
	}
	st, _ := s.Load()
	if st.Boards["1"] != nil || st.Boards["2"] == nil {
		t.Errorf("boards = %v", st.Boards)
	}
}

func TestBrokenFileStartsFresh(t *testing.T) {
	s, _ := newStore(t)
	os.MkdirAll(filepath.Dir(s.path), 0o700)
	os.WriteFile(s.path, []byte("{not json"), 0o600)
	if st, err := s.Load(); err == nil || len(st.Boards) != 0 || !strings.Contains(err.Error(), "broken") {
		t.Errorf("Load = %v, %v; want an empty state and an error", st, err)
	}
	// The next write replaces it, and still reports it once.
	if err := NewHistory(s, 1, true, false).Opened("One"); err == nil {
		t.Error("want the broken-file error on the write that replaced it")
	}
	if st, err := s.Load(); err != nil || st.Boards["1"] == nil {
		t.Errorf("after replace: %v, %v", st, err)
	}
}

func TestFileIsPrivateAndNoTempLeft(t *testing.T) {
	s, _ := newStore(t)
	NewHistory(s, 1, true, false).Opened("One")
	fi, err := os.Stat(s.path)
	if err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("stat = %v, %v; want mode 0600", fi, err)
	}
	if di, _ := os.Stat(filepath.Dir(s.path)); di.Mode().Perm() != 0o700 {
		t.Errorf("dir mode = %v, want 0700", di.Mode().Perm())
	}
	entries, _ := os.ReadDir(filepath.Dir(s.path))
	if len(entries) != 1 {
		t.Errorf("dir holds %d files, want only state.json", len(entries))
	}
}

func TestRecent(t *testing.T) {
	s, now := newStore(t)
	NewHistory(s, 1, true, true).Opened("One")
	*now = t0.Add(time.Hour)
	NewHistory(s, 2, true, true).Opened("Two")
	NewHistory(s, 3, false, true).Seen(0, []domain.Issue{issue("D-1", t0)}) // tracked, not recent
	got, err := s.Recent()
	if err != nil || len(got) != 2 || got[0].ID != 2 || got[1].ID != 1 || got[0].Name != "Two" {
		t.Errorf("Recent = %+v, %v; want 2 then 1", got, err)
	}
}

func TestView(t *testing.T) {
	s, _ := newStore(t)
	h := NewHistory(s, 1, true, false)
	if _, _, ok := h.LastView(); ok {
		t.Error("no view remembered yet")
	}
	if err := h.SaveView("assignee", "digest"); err != nil {
		t.Fatal(err)
	}
	if g, v, ok := NewHistory(s, 1, true, false).LastView(); !ok || g != "assignee" || v != "digest" {
		t.Errorf("LastView = %q %q %v", g, v, ok)
	}
	off := NewHistory(s, 1, false, true)
	if _, _, ok := off.LastView(); ok {
		t.Error("with recent_boards off no view is restored")
	}
	if off.SaveView("parent", "all"); func() bool { g, _, _ := h.LastView(); return g != "assignee" }() {
		t.Error("with recent_boards off no view is saved")
	}
}

// A view saved before views had names reads as all or open.
func TestViewFromBeforeModes(t *testing.T) {
	s, _ := newStore(t)
	for _, tt := range []struct {
		all  bool
		want string
	}{{true, "all"}, {false, "open"}} {
		if err := s.Update(1, func(b *Board) { b.LastOpened, b.View = t0, &View{GroupBy: "column", All: tt.all} }); err != nil {
			t.Fatal(err)
		}
		if _, v, ok := NewHistory(s, 1, true, false).LastView(); !ok || v != tt.want {
			t.Errorf("all=%v: view %q, want %q", tt.all, v, tt.want)
		}
	}
}

func TestMarkUnreadPutsTheChangeBack(t *testing.T) {
	s, _ := newStore(t)
	h := NewHistory(s, 1, true, true)
	is := issue("D-1", t0.Add(-time.Hour))
	h.Seen(0, []domain.Issue{is})
	is.Updated, is.Summary = t0, "renamed"
	before, _ := h.Seen(0, []domain.Issue{is})
	if err := h.MarkSeen(is); err != nil {
		t.Fatal(err)
	}
	if err := h.MarkUnread("D-1", before["D-1"]); err != nil {
		t.Fatal(err)
	}
	if got, _ := changed(h, []domain.Issue{is}); !got["D-1"] {
		t.Error("D-1 must be changed again after MarkUnread")
	}
}

// Counting a board must not mark new issues read or move it up the recent list.
func TestPeekWritesNothing(t *testing.T) {
	s, now := newStore(t)
	h := NewHistory(s, 1, true, true)
	is := issue("D-1", t0.Add(-time.Hour))
	h.Seen(0, []domain.Issue{is})
	before, err := os.ReadFile(s.path)
	if err != nil {
		t.Fatal(err)
	}
	*now = t0.Add(time.Hour)
	is.Updated, is.Summary = t0, "renamed"
	seen, err := h.Peek(0, []domain.Issue{is, issue("D-2", t0)})
	if err != nil || len(seen) != 2 || !domain.Diff(seen["D-1"], is, "").Summary || !seen["D-2"].Snap.New {
		t.Errorf("seen = %v, %v; want D-1 with its change and D-2 as new", seen, err)
	}
	if after, _ := os.ReadFile(s.path); string(after) != string(before) {
		t.Error("Peek changed the state file")
	}
}

func TestHandled(t *testing.T) {
	s, now := newStore(t)
	h := NewHistory(s, 1, true, false)
	if err := h.SetHandled("D-1", t0); err != nil {
		t.Fatal(err)
	}
	// One mark counts on every board, and outlives a forgotten one.
	if err := s.Forget(1); err != nil {
		t.Fatal(err)
	}
	*now = t0.Add(200 * 24 * time.Hour)
	NewHistory(s, 2, true, false).Opened("Two")
	if got, err := NewHistory(s, 2, true, false).Handled(); err != nil || !got["D-1"].Equal(t0) {
		t.Errorf("handled = %v, %v", got, err)
	}
	h.SetHandled("D-2", t0)
	h.SetHandled("D-2", time.Time{})
	if got, _ := h.Handled(); len(got) != 1 {
		t.Errorf("after undo: handled = %v", got)
	}
	*now = t0.Add(366 * 24 * time.Hour)
	NewHistory(s, 2, true, false).Opened("Two")
	if got, _ := h.Handled(); len(got) != 0 {
		t.Errorf("after a year: handled = %v", got)
	}
}

func TestNewOnTheBoardStaysUntilRead(t *testing.T) {
	s, now := newStore(t)
	h := NewHistory(s, 1, true, true)
	first := issue("D-1", t0.Add(-time.Hour))
	if got, _ := h.Seen(0, []domain.Issue{first}); len(got) != 0 {
		t.Fatalf("first look = %v, want nothing new", got)
	}
	*now = t0.Add(48 * time.Hour)
	fresh := issue("D-2", t0.Add(24*time.Hour))
	old := issue("D-3", t0.Add(-30*24*time.Hour)) // e.g. from another sprint
	done := issue("D-4", t0.Add(24*time.Hour))
	done.StatusCategory = domain.CategoryDone
	all := []domain.Issue{first, fresh, old, done}

	isNew := func(seen map[string]domain.Seen) string {
		var keys []string
		for _, is := range all {
			if sn := seen[is.Key].Snap; sn != nil && sn.New {
				keys = append(keys, is.Key)
			}
		}
		return strings.Join(keys, ",")
	}
	if got, _ := h.Peek(0, all); isNew(got) != "D-2" {
		t.Errorf("Peek: new = %q, want D-2", isNew(got))
	}
	// Loading again is not reading.
	for range 2 {
		if got, _ := h.Seen(0, all); isNew(got) != "D-2" {
			t.Errorf("Seen: new = %q, want D-2", isNew(got))
		}
		*now = now.Add(24 * time.Hour)
	}
	h.MarkSeen(fresh)
	if got, _ := h.Seen(0, all); isNew(got) != "" {
		t.Errorf("after reading: new = %q", isNew(got))
	}
}

// A first look at a sprint cannot tell what is new in it.
func TestFirstLookAtAnotherSprintMarksNothingNew(t *testing.T) {
	s, now := newStore(t)
	h := NewHistory(s, 1, true, true)
	h.Seen(1, []domain.Issue{issue("A-1", t0.Add(-time.Hour))})

	*now = t0.Add(5 * time.Minute)
	b1 := issue("B-1", t0.Add(-30*time.Minute))
	if got, _ := h.Peek(2, []domain.Issue{b1}); len(got) != 0 {
		t.Errorf("Peek = %v, want nothing new", got)
	}
	if got, _ := h.Seen(2, []domain.Issue{b1}); len(got) != 0 {
		t.Errorf("first look at sprint 2 = %v, want nothing new", got)
	}

	*now = t0.Add(3 * time.Hour)
	b2 := issue("B-2", t0.Add(2*time.Hour))
	got, _ := h.Seen(2, []domain.Issue{b1, b2})
	if sn := got["B-2"].Snap; sn == nil || !sn.New {
		t.Errorf("second look at sprint 2 = %v, want B-2 new", got)
	}
}

func TestQuietIssueOnTheBoardIsNotNewAfterAComment(t *testing.T) {
	s, now := newStore(t)
	h := NewHistory(s, 1, true, true)
	is := issue("D-1", t0)
	is.AssigneeID = "me"
	for range 20 {
		h.Seen(0, []domain.Issue{is})
		*now = now.Add(5 * 24 * time.Hour)
	}
	is.Updated = *now
	is.Comments = []domain.Comment{{AuthorID: "po", Created: *now}}
	got, err := h.Seen(0, []domain.Issue{is})
	if c := domain.Diff(got["D-1"], is, "me"); err != nil || c.New || c.NewComments != 1 {
		t.Errorf("change = %+v, %v; want one new comment and not new", c, err)
	}
}
