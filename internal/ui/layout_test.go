package ui

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/LiquidMonkey/jiraffe/internal/domain"
)

// layoutBoard has issues with long summaries, statuses and two-word names.
func layoutBoard() Board {
	mk := func(k, sum, status string, cat domain.StatusCategory, who string) domain.Issue {
		return domain.Issue{Key: k, Summary: sum, Status: status, StatusCategory: cat, Assignee: who}
	}
	return Board{Name: "Webshop", Sprint: "Sprint 14", SprintStarted: true, Total: 4, Issues: []domain.Issue{
		mk("SHOP-142", "Checkout fails when voucher and gift card are combined", "In Progress", domain.CategoryInProgress, "Ada Visser"),
		mk("SHOP-151", "Migrate product images to the new CDN bucket", "In Progress", domain.CategoryInProgress, "Sam de Wit"),
		mk("SHOP-171", "Newsletter signup shows twice on mobile", "To Do", domain.CategoryToDo, ""),
		mk("SHOP-168", "Update cookie banner texts for the new policy", "To Do", domain.CategoryToDo, "Ada Visser"),
	}}
}

func layoutModel(t *testing.T, w, h int, opts Options, keys ...string) Model {
	t.Helper()
	msgs := []tea.Msg{tea.WindowSizeMsg{Width: w, Height: h}, loadedMsg{board: layoutBoard()}}
	for _, k := range keys {
		msgs = append(msgs, press(k))
	}
	return send(t, New(1, nil, opts), msgs...)
}

func TestListTierByWidth(t *testing.T) {
	for _, c := range []struct {
		width int
		want  tier
		has   []string
		lacks []string
	}{
		{120, tierWide, []string{"Status", "Assignee", "Ada Visser", "In Progress", "Checkout fails when voucher and gift card"}, nil},
		{80, tierMedium, []string{"Assignee", "Ada ", "In Progress", "Checkout fails when"}, []string{"Ada Visser"}},
		{60, tierCompact, []string{"Who", "AV", "◑", "Checkout fails"}, []string{"Status", "In Progress"}},
		{44, tierStacked, []string{"SHOP-142 ◑ In Progress", "    Checkout fails when"}, []string{"Summary"}},
	} {
		t.Run(fmt.Sprint(c.width), func(t *testing.T) {
			m := layoutModel(t, c.width, 20, Options{})
			if got := m.list.tier(); got != c.want {
				t.Errorf("tier = %v, want %v", got, c.want)
			}
			out := ansi.Strip(m.list.view())
			for _, s := range c.has {
				if !strings.Contains(out, s) {
					t.Errorf("list lacks %q:\n%s", s, out)
				}
			}
			for _, s := range c.lacks {
				if strings.Contains(out, s) {
					t.Errorf("list has %q:\n%s", s, out)
				}
			}
		})
	}
}

func TestGroupedByAssigneeDropsAssigneeColumn(t *testing.T) {
	m := layoutModel(t, 120, 20, Options{}, "g", "a")
	if strings.Contains(ansi.Strip(m.list.view()), "Assignee ") {
		t.Errorf("assignee column shown while grouped by assignee:\n%s", ansi.Strip(m.list.view()))
	}
}

func TestShortNames(t *testing.T) {
	for in, want := range map[string]string{"Ada Visser": "AV", "Sam de Wit": "SW", "admin": "AD", "": ""} {
		if got := initials(in); got != want {
			t.Errorf("initials(%q) = %q, want %q", in, got, want)
		}
	}
	if got := firstName("Noor Jansen"); got != "Noor" {
		t.Errorf("firstName = %q", got)
	}
}

func TestStackedCursorStaysVisible(t *testing.T) {
	b := testBoard(30)
	m := send(t, New(1, nil, Options{}), tea.WindowSizeMsg{Width: 44, Height: 12}, loadedMsg{board: b})
	for range 20 {
		m = send(t, m, press("down"))
	}
	out := ansi.Strip(m.list.view())
	r, _ := m.list.current()
	if !strings.Contains(out, r.issue.Key+" ") {
		t.Errorf("cursor issue %s off screen:\n%s", r.issue.Key, out)
	}
	if h := lipgloss.Height(m.list.view()); h != m.list.height {
		t.Errorf("list is %d lines, pane is %d", h, m.list.height)
	}
}

func TestSplitListKeepsSummary(t *testing.T) {
	// A 120-column split leaves the list 60 columns: the compact tier
	// still shows the summary.
	m := layoutModel(t, 120, 30, Options{}, "down", "enter")
	if !m.split() || !strings.Contains(ansi.Strip(m.list.view()), "Checkout fails") {
		t.Errorf("split=%v, list:\n%s", m.split(), ansi.Strip(m.list.view()))
	}
}

func TestZoomSteps(t *testing.T) {
	m := layoutModel(t, 120, 30, Options{}, "down", "enter", "+")
	if m.arrangement() != arrSplit || m.list.tier() != tierMini || m.list.width > 30 {
		t.Fatalf("after +: arr=%v tier=%v width=%d", m.arrangement(), m.list.tier(), m.list.width)
	}
	m = send(t, m, press("+"))
	if m.arrangement() != arrFull || m.keys.Zoom.Enabled() {
		t.Fatalf("after ++: arr=%v, zoom key enabled=%v", m.arrangement(), m.keys.Zoom.Enabled())
	}
	m = send(t, m, press("_"), press("_"))
	if m.arrangement() != arrSplit || m.list.tier() != tierCompact || m.keys.Unzoom.Enabled() {
		t.Errorf("after __: arr=%v tier=%v", m.arrangement(), m.list.tier())
	}
}

func TestLayoutSetting(t *testing.T) {
	for _, c := range []struct {
		layout string
		w, h   int
		want   arrangement
	}{
		{"", 160, 40, arrSplit},
		{"", 80, 40, arrPortrait},
		{"", 80, 30, arrFull},
		{LayoutSingle, 160, 40, arrFull},
		{LayoutSplit, 80, 40, arrFull},
		{LayoutPortrait, 160, 40, arrPortrait},
		{LayoutPortrait, 160, 30, arrSplit},
	} {
		m := layoutModel(t, c.w, c.h, Options{Layout: c.layout}, "down", "enter")
		if got := m.arrangement(); got != c.want {
			t.Errorf("layout %q at %dx%d: %v, want %v", c.layout, c.w, c.h, got, c.want)
		}
	}
}

func TestPortraitShowsBoth(t *testing.T) {
	m := layoutModel(t, 64, 34, Options{}, "down", "enter")
	out := ansi.Strip(m.content())
	if !strings.Contains(out, "SHOP-168 ") || !strings.Contains(out, "────") || !strings.Contains(out, "Description") {
		t.Errorf("portrait should show list, divider and details:\n%s", out)
	}
	if !m.keys.Switch.Enabled() {
		t.Error("tab should switch panes in portrait")
	}
}

func TestNextPrevFromDetail(t *testing.T) {
	m := layoutModel(t, 48, 22, Options{}, "down", "enter")
	if m.focus != paneDetail || !strings.Contains(m.title(), "issue") {
		t.Fatalf("full-screen detail should show the position: %q", ansi.Strip(m.title()))
	}
	m = send(t, m, press("]"))
	if is, _ := m.selected(); is.Key != "SHOP-151" || !strings.Contains(ansi.Strip(m.content()), "Migrate product images") {
		t.Errorf("] moved to %s", is.Key)
	}
	// ] skips the "To Do" header.
	m = send(t, m, press("]"))
	if is, _ := m.selected(); is.Key != "SHOP-171" {
		t.Errorf("second ] at %s, want SHOP-171", is.Key)
	}
	m = send(t, m, press("["), press("["), press("["))
	if is, _ := m.selected(); is.Key != "SHOP-142" {
		t.Errorf("[ past the first issue at %s", is.Key)
	}
}

func TestFooterPinsHelpAndQuit(t *testing.T) {
	for _, w := range []int{44, 60, 80, 120} {
		m := layoutModel(t, w, 20, Options{Open: func(string) error { return nil }})
		f := ansi.Strip(m.footer())
		if !strings.HasSuffix(f, "? keys  q quit") || ansi.StringWidth(f) > w {
			t.Errorf("width %d footer %q", w, f)
		}
	}
}

// split reports whether list and detail are shown side by side.
func (m Model) split() bool {
	return m.arrangement() == arrSplit
}

func TestKeysOverlay(t *testing.T) {
	m := layoutModel(t, 80, 24, Options{}, "?")
	out := ansi.Strip(m.content())
	for _, want := range []string{"Keys", "group by", "refresh", "esc close"} {
		if !strings.Contains(out, want) {
			t.Errorf("overlay lacks %q:\n%s", want, out)
		}
	}
	m = send(t, m, press("j"))
	if !m.showKeys || m.list.cursor != 0 {
		t.Errorf("j should do nothing while the overlay is open: open=%v cursor=%d", m.showKeys, m.list.cursor)
	}
	for _, k := range []string{"esc", "?"} {
		if m := send(t, m, press(k)); m.showKeys || m.list.cursor != 0 {
			t.Errorf("%s should close the overlay and do nothing else: open=%v cursor=%d", k, m.showKeys, m.list.cursor)
		}
	}
}

func TestTitleKeepsCounts(t *testing.T) {
	m := layoutModel(t, 120, 20, Options{})
	if got := ansi.Strip(m.title()); !strings.Contains(got, "digest · by column · 4 issues") {
		t.Errorf("wide title = %q", got)
	}
	m = layoutModel(t, 44, 20, Options{})
	got := ansi.Strip(m.title())
	if strings.Contains(got, "by column") || !strings.HasSuffix(got, "4 issues") || strings.Contains(got, "…") {
		t.Errorf("narrow title = %q, want sections dropped and the count kept", got)
	}
}

func TestCompactChromeOnShortTerminal(t *testing.T) {
	tall := layoutModel(t, 80, 24, Options{})
	short := layoutModel(t, 80, 14, Options{})
	if lines := strings.Split(tall.content(), "\n"); lines[1] != "" {
		t.Errorf("tall terminal: line 2 = %q, want blank", lines[1])
	}
	if lines := strings.Split(ansi.Strip(short.content()), "\n"); !strings.Contains(lines[1], "Key") {
		t.Errorf("short terminal: line 2 = %q, want the column header", lines[1])
	}
}

func TestTooSmall(t *testing.T) {
	m := layoutModel(t, 32, 7, Options{})
	out := ansi.Strip(m.content())
	if !strings.Contains(out, "needs at least 40×8") || !strings.Contains(out, "now 32×7") {
		t.Errorf("too-small view = %q", out)
	}
	if _, cmd := m.Update(press("q")); cmd == nil {
		t.Error("q should still quit")
	}
}

func TestDialogWrapsSummary(t *testing.T) {
	m := layoutModel(t, 48, 20, Options{Assign: func(string, string) error { return nil }}, "down", "e")
	out := ansi.Strip(m.dialogView())
	if !strings.Contains(out, "Checkout fails when voucher") || !strings.Contains(out, "gift card are combined") {
		t.Errorf("summary should wrap, not be cut:\n%s", out)
	}
	if w := lipgloss.Width(m.dialogView()); w != 46 {
		t.Errorf("dialog width %d, want 46 (screen less a column a side)", w)
	}
}

func TestNarrowDetailStacksMeta(t *testing.T) {
	m := layoutModel(t, 48, 22, Options{}, "down", "enter")
	out := ansi.Strip(m.detail.View())
	lines := strings.Split(out, "\n")
	if strings.TrimSpace(lines[0]) != "SHOP-142" || !strings.Contains(out, "\nIn Progress · Ada Visser") {
		t.Errorf("narrow detail head:\n%s", out)
	}
}
