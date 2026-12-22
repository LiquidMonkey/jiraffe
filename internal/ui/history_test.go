package ui

import (
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/LiquidMonkey/jiraffe/internal/domain"
)

type fakeHistory struct {
	tracking   bool
	changed    []string
	moved      []string // status changed only
	reopened   []string // status left done
	isNew      []string // came on the board since the last look
	err        error
	opened     []string
	seen       []string
	statusSeen []string
	view       *[2]string // group by, view
	handled    map[string]time.Time
}

func (f *fakeHistory) Handled() (map[string]time.Time, error) { return maps.Clone(f.handled), nil }
func (f *fakeHistory) SetHandled(issueKey string, comment time.Time) error {
	if f.handled == nil {
		f.handled = map[string]time.Time{}
	}
	f.handled[issueKey] = comment
	if comment.IsZero() {
		delete(f.handled, issueKey)
	}
	return f.err
}

func (f *fakeHistory) LastView() (string, string, bool) {
	if f.view == nil {
		return "", "", false
	}
	return f.view[0], f.view[1], true
}
func (f *fakeHistory) SaveView(g, view string) error {
	f.view = &[2]string{g, view}
	return f.err
}

func (f *fakeHistory) Opened(name string) error { f.opened = append(f.opened, name); return f.err }
func (f *fakeHistory) Tracking() bool           { return f.tracking }

// Seen reports f.changed as updated without a snapshot (an unknown
// change) and f.moved as a status change only.
func (f *fakeHistory) Seen(_ int, issues []domain.Issue) (map[string]domain.Seen, error) {
	if !f.tracking {
		return nil, nil
	}
	out := map[string]domain.Seen{}
	for _, is := range issues {
		switch {
		case slices.Contains(f.seen, is.Key):
		case slices.Contains(f.isNew, is.Key):
			snap := domain.Snap(is)
			snap.New = true
			out[is.Key] = domain.Seen{At: is.Updated, Snap: &snap}
		case slices.Contains(f.changed, is.Key):
			out[is.Key] = domain.Seen{At: is.Updated.Add(-time.Hour)}
		case slices.Contains(f.reopened, is.Key) && !slices.Contains(f.statusSeen, is.Key):
			snap := domain.Snap(is)
			snap.StatusID, snap.Status, snap.StatusCategory = "old", "Done", domain.CategoryDone
			out[is.Key] = domain.Seen{At: is.Updated, Snap: &snap}
		case slices.Contains(f.moved, is.Key) && !slices.Contains(f.statusSeen, is.Key):
			snap := domain.Snap(is)
			snap.StatusID, snap.Status = "old", "Old status"
			out[is.Key] = domain.Seen{At: is.Updated, Snap: &snap}
		}
	}
	return out, f.err
}
func (f *fakeHistory) MarkSeen(issues ...domain.Issue) error {
	for _, is := range issues {
		f.seen = append(f.seen, is.Key)
	}
	return f.err
}
func (f *fakeHistory) MarkUnread(issueKey string, _ domain.Seen) error {
	f.seen = slices.DeleteFunc(f.seen, func(k string) bool { return k == issueKey })
	return f.err
}
func (f *fakeHistory) MarkStatusSeen(issues ...domain.Issue) error {
	for _, is := range issues {
		f.statusSeen = append(f.statusSeen, is.Key)
	}
	return f.err
}

// D-1 and D-3 changed. Assigning is on, to test my own writes.
func historyModel(t *testing.T, h *fakeHistory) Model {
	t.Helper()
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	m := New(1, fakeSource{board: attentionBoard(now)}, Options{
		History: h,
		Assign:  func(string, string) error { return nil },
	})
	m.now = func() time.Time { return now }
	return send(t, m, tea.WindowSizeMsg{Width: 120, Height: 30}, loadedMsg{board: attentionBoard(now)})
}

func rowLine(m Model, key string) string {
	for _, line := range strings.Split(ansi.Strip(m.list.view()), "\n") {
		if strings.Contains(line, key+" ") {
			return line
		}
	}
	return ""
}

func TestChangedMarkersShow(t *testing.T) {
	h := &fakeHistory{tracking: true, changed: []string{"D-1", "D-3"}}
	m := historyModel(t, h)
	if !strings.HasPrefix(rowLine(m, "D-1"), "!●") || !strings.HasPrefix(rowLine(m, "D-3"), " ●") || strings.Contains(rowLine(m, "D-2"), "●") {
		t.Errorf("rows:\n%s\n%s\n%s", rowLine(m, "D-1"), rowLine(m, "D-2"), rowLine(m, "D-3"))
	}
	if !strings.Contains(ansi.Strip(m.title()), "2 changed") {
		t.Errorf("title = %q, want the changed count", ansi.Strip(m.title()))
	}
	if strings.Join(h.opened, ",") != "board 1" {
		t.Errorf("opened = %v, want the board recorded once", h.opened)
	}
	m = send(t, m, press("R"), loadedMsg{board: m.board})
	if len(h.opened) != 1 {
		t.Errorf("opened = %v after a reload, want it recorded once per run", h.opened)
	}
}

func TestOpeningDetailMarksSeen(t *testing.T) {
	h := &fakeHistory{tracking: true, changed: []string{"D-1"}}
	m := historyModel(t, h)
	m = send(t, m, press("down"), press("enter")) // header, then D-1
	if strings.Join(h.seen, ",") != "D-1" || has(m, "D-1") {
		t.Fatalf("seen = %v, changed = %v; want D-1 marked seen", h.seen, m.changed)
	}
	if d := ansi.Strip(m.detail.View()); !strings.Contains(d, "Since you last looked") || !strings.Contains(d, "updated in Jira") {
		t.Errorf("the detail pane must still say it changed:\n%s", d)
	}
	if strings.Contains(rowLine(m, "D-1"), "●") {
		t.Error("the list marker must clear at once")
	}
}

func TestMarkAllRead(t *testing.T) {
	h := &fakeHistory{tracking: true, changed: []string{"D-1", "D-3"}}
	m := send(t, historyModel(t, h), press("A"))
	if m.dialog.kind != dialogRead || !strings.Contains(ansi.Strip(m.View().Content), "everything (2)") {
		t.Fatalf("A did not open the read menu: dialog=%v", m.dialog.kind)
	}
	m = send(t, m, press("a"))
	if len(m.changed) != 0 || len(h.seen) != 2 || m.status != "marked 2 read" {
		t.Errorf("changed=%v seen=%v status=%q", m.changed, h.seen, m.status)
	}
	if m = send(t, m, press("A")); m.status != "nothing changed" {
		t.Errorf("status = %q", m.status)
	}
}

func TestMarkAllSeenOnlyVisible(t *testing.T) {
	h := &fakeHistory{tracking: true, changed: []string{"D-1", "D-3"}}
	m := historyModel(t, h)
	m.query = "D-3"
	m.rebuild()
	m = send(t, m, press("A"), press("a"))
	if strings.Join(h.seen, ",") != "D-3" || !has(m, "D-1") {
		t.Errorf("seen = %v, want only the filtered D-3", h.seen)
	}
}

// A status change alone shows next to the status, not as the changed dot.
func TestStatusChangeOnly(t *testing.T) {
	h := &fakeHistory{tracking: true, changed: []string{"D-1"}, moved: []string{"D-3"}}
	m := historyModel(t, h)
	if line := rowLine(m, "D-3"); strings.Contains(line, "●") || !strings.Contains(line, "⇄ ") {
		t.Errorf("D-3 row = %q, want ⇄ next to the status and no dot", line)
	}
	if title := ansi.Strip(m.title()); !strings.Contains(title, "1 changed") || !strings.Contains(title, "1 moved") {
		t.Errorf("title = %q", title)
	}
	m = send(t, m, press("A"))
	if v := ansi.Strip(m.View().Content); !strings.Contains(v, "status changes only (1)") || !strings.Contains(v, "everything (2)") {
		t.Errorf("read menu:\n%s", v)
	}
	m = send(t, m, press("s"))
	if strings.Join(h.statusSeen, ",") != "D-3" || len(h.seen) != 0 || has(m, "D-3") || !has(m, "D-1") {
		t.Errorf("statusSeen=%v seen=%v changed=%v: want only D-3's status read", h.statusSeen, h.seen, m.changed)
	}
	if strings.Contains(rowLine(m, "D-3"), "⇄") {
		t.Error("the status mark must clear at once")
	}
}

func TestDetailShowsStatusChange(t *testing.T) {
	h := &fakeHistory{tracking: true, moved: []string{"D-1"}}
	m := send(t, historyModel(t, h), press("down"), press("enter"))
	if d := ansi.Strip(m.detail.View()); !strings.Contains(d, "status: Old status → ") {
		t.Errorf("detail:\n%s", d)
	}
}

func has(m Model, key string) bool {
	_, ok := m.changed[key]
	return ok
}

func TestMyOwnWriteIsNotFlagged(t *testing.T) {
	h := &fakeHistory{tracking: true}
	m := historyModel(t, h)
	m, cmd := update(m, assignedMsg{key: "D-3"})
	if cmd == nil {
		t.Fatal("want a reload")
	}
	h.changed = []string{"D-3"} // Jira updated it: my assign
	m = send(t, m, loadedMsg{board: m.board})
	if has(m, "D-3") || !slices.Contains(h.seen, "D-3") {
		t.Errorf("changed=%v seen=%v: my own assign must not be flagged", m.changed, h.seen)
	}
}

func TestTrackingOff(t *testing.T) {
	h := &fakeHistory{tracking: false, changed: []string{"D-1"}}
	m := historyModel(t, h)
	if strings.Contains(rowLine(m, "D-1"), "●") || strings.Contains(m.footer()+keysBox(200, 50, m.keys.groups()), "all seen") {
		t.Error("no markers and no A key when tracking is off")
	}
	if m = send(t, m, press("A")); len(h.seen) != 0 {
		t.Errorf("A marked %v with tracking off", h.seen)
	}
	if len(h.opened) != 1 {
		t.Errorf("opened = %v: the recent list works without tracking", h.opened)
	}
}

func TestHistoryErrorShowsInTitle(t *testing.T) {
	h := &fakeHistory{tracking: true, err: errors.New("disk full")}
	m := historyModel(t, h)
	if m.state != stateReady || !strings.Contains(m.status, "history: disk full") {
		t.Errorf("state=%v status=%q, want the board shown and the error in the title", m.state, m.status)
	}
}

func TestViewRemembered(t *testing.T) {
	h := &fakeHistory{tracking: true}
	m := historyModel(t, h)
	m = send(t, m, press("g"), press("a"))
	if h.view == nil || h.view[0] != "assignee" || h.view[1] != "open" {
		t.Fatalf("view = %v, want assignee, open", h.view)
	}
	send(t, m, press("v"))
	if h.view[1] != "digest" {
		t.Fatalf("view = %v, want digest saved", h.view)
	}

	// Next time the board opens it starts as it was left.
	next := New(1, fakeSource{}, Options{History: h})
	if next.groupBy != domain.ByAssignee || next.view != viewDigest {
		t.Errorf("groupBy=%v view=%v, want assignee and digest", next.groupBy, next.view)
	}
	if next.query != "" || next.neededOnly {
		t.Error("filters must never be restored")
	}
}

func TestUnknownSavedGroupingIsIgnored(t *testing.T) {
	h := &fakeHistory{view: &[2]string{"swimlane", ""}}
	if m := New(1, fakeSource{}, Options{History: h}); m.groupBy != domain.ByColumn {
		t.Errorf("groupBy = %v, want the default", m.groupBy)
	}
}

func TestGroupBySettingIsTheStart(t *testing.T) {
	if m := New(1, fakeSource{}, Options{GroupBy: domain.ByParent, History: &fakeHistory{}}); m.groupBy != domain.ByParent {
		t.Errorf("groupBy = %v, want the setting for a board without a remembered view", m.groupBy)
	}
	h := &fakeHistory{view: &[2]string{"assignee", ""}}
	if m := New(1, fakeSource{}, Options{GroupBy: domain.ByParent, History: h}); m.groupBy != domain.ByAssignee {
		t.Errorf("groupBy = %v, want the board's remembered grouping", m.groupBy)
	}
}

func TestHandledToggles(t *testing.T) {
	h := &fakeHistory{} // works without change tracking
	m := send(t, historyModel(t, h), press("down"), press("enter"), press("!"))
	at := m.now().Add(-48 * time.Hour)
	if !h.handled["D-1"].Equal(at) || m.attn["D-1"].Needed {
		t.Fatalf("handled = %v, attention = %+v", h.handled, m.attn["D-1"])
	}
	if out := ansi.Strip(m.content()); !strings.Contains(out, "marked handled") || strings.Contains(out, "waiting on you") {
		t.Errorf("details do not say it is handled:\n%s", out)
	}
	if m.counts().NeedMe != 0 {
		t.Errorf("counts = %+v", m.counts())
	}

	b := m.board
	if m = send(t, m, loadedMsg{board: b}); m.attn["D-1"].Needed {
		t.Error("a reload brought the ! back without a new comment")
	}
	m = send(t, m, press("!"))
	if len(h.handled) != 0 || !m.attn["D-1"].Needed {
		t.Errorf("undo: handled = %v, attention = %+v", h.handled, m.attn["D-1"])
	}
}

func TestHandledOnIssueThatDoesNotWait(t *testing.T) {
	h := &fakeHistory{}
	m := send(t, historyModel(t, h), press("down"), press("down"), press("!"))
	if len(h.handled) != 0 || !strings.Contains(m.status, "does not wait on you") {
		t.Errorf("handled = %v, status = %q", h.handled, m.status)
	}
}

func TestHandledInNeedsMeMovesToTheNextIssue(t *testing.T) {
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	b := attentionBoard(now)
	for i := range b.Issues {
		b.Issues[i].AssigneeID = "me"
		b.Issues[i].Comments = []domain.Comment{{Role: domain.RolePO, Created: now.Add(-time.Hour)}}
	}
	m := send(t, historyModel(t, &fakeHistory{}), loadedMsg{board: b}, press("n"), press("down"), press("down"), press("!"))
	if is, _ := m.selected(); is.Key != "D-3" {
		t.Errorf("selected %q after handling D-2, want D-3", is.Key)
	}
	// The last issue goes: the cursor stays on the list.
	m = send(t, m, press("down"), press("!"))
	if is, _ := m.selected(); is.Key != "D-3" {
		t.Errorf("selected %q after handling the last issue, want D-3", is.Key)
	}
}

func TestNewForMeShowsUntilRead(t *testing.T) {
	h := &fakeHistory{tracking: true, isNew: []string{"D-2", "D-3"}}
	m := send(t, historyModel(t, h), press("down"), press("down"))
	// D-3 is someone else's.
	if l := rowLine(m, "D-2"); !strings.Contains(l, "new ⧖6d") || strings.Contains(rowLine(m, "D-3"), "new") {
		t.Fatalf("rows:\n%s\n%s", l, rowLine(m, "D-3"))
	}
	narrow := send(t, m, tea.WindowSizeMsg{Width: 45, Height: 30})
	if l := rowLine(narrow, "D-2"); narrow.list.tier() != tierStacked || !strings.Contains(l, "new ⧖6d") {
		t.Errorf("stacked row = %q, want new", l)
	}
	// Without room for both, the assignee goes before the signal.
	narrow = send(t, m, tea.WindowSizeMsg{Width: 21, Height: 30})
	if l := rowLine(narrow, "D-2"); !strings.Contains(l, "new ⧖6d") {
		t.Errorf("very narrow row = %q, want new", l)
	}
	m = send(t, m, press("enter"))
	if out := ansi.Strip(m.content()); !strings.Contains(out, "new on this board, assigned to you") {
		t.Errorf("details do not say it is new:\n%s", out)
	}
	if l := rowLine(m, "D-2"); strings.Contains(l, "new") {
		t.Errorf("still new after reading: %s", l)
	}
}
