package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/LiquidMonkey/jiraffe/internal/domain"
)

// SignalText summarises attention for the list, e.g. "PO 2d ⧖6d": who
// commented last and how long ago, plus the days in status when stale.
// nerd picks the Nerd Font glyphs.
func SignalText(a domain.Attention, now time.Time, nerd bool) string {
	var parts []string
	if a.HasComment {
		parts = append(parts, a.LastBy.Label()+" "+shortAge(now.Sub(a.LastAt)))
	}
	if a.Stale {
		parts = append(parts, fmt.Sprintf("%s%dd", StaleGlyph.For(nerd), int(a.InStatus.Hours()/24)))
	}
	return strings.Join(parts, " ")
}

// shortAge formats a duration as "5m", "3h" or "2d".
func shortAge(d time.Duration) string {
	switch {
	case d < time.Hour:
		return fmt.Sprintf("%dm", max(int(d.Minutes()), 0))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	}
	return fmt.Sprintf("%dd", int(d.Hours()/24))
}
