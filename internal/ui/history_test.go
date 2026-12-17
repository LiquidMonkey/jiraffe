package ui

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/LiquidMonkey/jiraffe/internal/domain"
)

// fakeHistory reports a fixed set of changed issues and records calls.
type fakeHistory struct {
	tracking bool
	changed  []string
	moved    []string // status changed only
	reopened []string // status left done
	err      error
	opened   []string
	seen     []string
	// statusSeen records MarkStatusSeen.
	statusSeen []string
	view       *[2]string // group by, view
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
func (f *fakeHistory) Seen(issues []domain.Issue) (map[string]domain.Seen, error) {
	if !f.tracking {
		return nil, nil
	}
	out := map[string]domain.Seen{}
	for _, is := range issues {
		switch {
		case slices.Contains(f.seen, is.Key):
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
func (f *fakeHistory) MarkStatusSeen(issues ...domain.Issue) error {
	for _, is := range issues {
		f.statusSeen = append(f.statusSeen, is.Key)
	}
	return f.err
}

// historyModel loads attentionBoard with h; D-1 and D-3 changed. Assigning
// is on, to test my own writes.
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

// rowLine returns the list line of an issue, without colours.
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
	m = send(t, m, press("r"), loadedMsg{board: m.board})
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

// has reports whether an issue has a change marker.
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
