package ui

import (
	"fmt"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/LiquidMonkey/jiraffe/internal/domain"
)

// Counts per recent board on the start screen (ADR 0019).

// BoardCounts covers a board's open issues.
type BoardCounts struct {
	NeedMe  int
	Changed int
}

const (
	// Each counted board is a full load, so only the most recent ones.
	maxCounted = 5
	// Going back and forth to the start screen does not load them all again.
	countsKeepFor = 5 * time.Minute
)

type countState struct {
	counts  BoardCounts
	at      time.Time // zero until the first answer
	loading bool
	failed  bool
}

type countsMsg struct {
	id     int
	counts BoardCounts
	at     time.Time // when the board was loaded
	err    error
}

// seen and handled as History returns them.
func CountBoard(b Board, seen map[string]domain.Seen, handled map[string]time.Time, now time.Time) BoardCounts {
	var out BoardCounts
	for _, is := range domain.Open(b.Issues) {
		if domain.Assess(is, b.Me, b.StaleDays, handled[is.Key], now).Needed {
			out.NeedMe++
		}
		if s, ok := seen[is.Key]; ok && domain.Diff(s, is, b.Me).Any() {
			out.Changed++
		}
	}
	return out
}

// For the start screen, so going back there needs no new load.
func (m Model) counts() BoardCounts {
	var out BoardCounts
	for _, is := range domain.Open(m.board.Issues) {
		if m.attn[is.Key].Needed {
			out.NeedMe++
		}
		if m.changed[is.Key].Any() {
			out.Changed++
		}
	}
	return out
}

// force also renews counts that are still fresh.
func (p picker) fetchCounts(force bool) tea.Cmd {
	count := p.launch.Counts
	if count == nil {
		return nil
	}
	var cmds []tea.Cmd
	for _, b := range p.recent[:min(len(p.recent), maxCounted)] {
		c := p.counts[b.ID]
		if c.loading || (!force && p.now().Sub(c.at) < countsKeepFor) {
			continue
		}
		c.loading = true
		p.counts[b.ID] = c
		cmds = append(cmds, func() tea.Msg {
			got, err := count(b.ID)
			return countsMsg{id: b.ID, counts: got, at: p.now(), err: err}
		})
	}
	return tea.Batch(cmds...)
}

func (p picker) gotCounts(msg countsMsg) picker {
	if msg.err != nil {
		p.counts[msg.id] = countState{failed: true}
		return p
	}
	p.counts[msg.id] = countState{counts: msg.counts, at: msg.at}
	return p
}

// "" for a board that is not counted. Old counts stay until new ones arrive.
func (c countState) label(short bool) string {
	switch {
	case c.at.IsZero() && c.loading:
		return st.Faint.Render("counting…")
	case c.failed:
		return st.Faint.Render("could not count")
	case c.at.IsZero():
		return ""
	}
	n := c.counts
	needs := fmt.Sprintf("%d need you", n.NeedMe)
	if n.NeedMe == 1 {
		needs = "1 needs you"
	}
	if short {
		needs = fmt.Sprintf("!%d", n.NeedMe)
	}
	needs, changed := st.Needed.Render(needs), st.Changed.Render(fmt.Sprintf("%d changed", n.Changed))
	switch {
	case n.NeedMe == 0 && n.Changed == 0:
		return st.Faint.Render("nothing new")
	case n.Changed == 0:
		return needs
	case n.NeedMe == 0:
		return changed
	}
	return needs + " " + changed
}

// Narrow screens drop the opened time first and then shorten the counts.
func (p picker) countedLabel(b BoardRef, meta string) string {
	c, name := p.counts[b.ID], boardLabel(b)
	switch {
	case p.width >= 90:
		return fit(name, p.width-54) + " " + fit(c.label(false), 24) + " " + st.Faint.Render(meta)
	case p.width >= 70:
		return fit(name, p.width-36) + " " + c.label(false)
	}
	return fit(name, max(10, p.width-27)) + " " + c.label(true)
}
