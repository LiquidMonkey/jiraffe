package ui

import (
	"fmt"
	"strings"
	"time"

	"charm.land/lipgloss/v2"

	"github.com/LiquidMonkey/jiraffe/internal/domain"
)

// signalPart is one piece of a signal with the style the list draws it in.
type signalPart struct {
	text  string
	style lipgloss.Style
}

// signalParts lists the pieces of an issue's signal: who commented last and
// how long ago, the days in status when stale, and the ticked checklist
// items when some are open. nerd picks the Nerd Font glyphs.
func signalParts(a domain.Attention, cl domain.Checklist, now time.Time, nerd bool) []signalPart {
	var parts []signalPart
	if a.HasComment {
		parts = append(parts, signalPart{a.LastBy.Label() + " " + shortAge(now.Sub(a.LastAt)), st.roleStyle(a.LastBy)})
	}
	if a.Stale {
		parts = append(parts, signalPart{fmt.Sprintf("%s%dd", StaleGlyph.For(nerd), int(a.InStatus.Hours()/24)), st.Needed.Bold(false)})
	}
	if a.ChecklistOpen {
		parts = append(parts, signalPart{fmt.Sprintf("%s%d/%d", ChecklistGlyph.For(nerd), cl.Done(), cl.Total), lipgloss.NewStyle().Foreground(st.th.Checklist)})
	}
	return parts
}

// SignalText summarises attention as plain text, e.g. "PO 2d ⧖6d ☐1/3".
func SignalText(a domain.Attention, cl domain.Checklist, now time.Time, nerd bool) string {
	return joinParts(signalParts(a, cl, now, nerd), false)
}

// styledSignal is SignalText with each piece in its colour.
func styledSignal(a domain.Attention, cl domain.Checklist, now time.Time, nerd bool) string {
	return joinParts(signalParts(a, cl, now, nerd), true)
}

func joinParts(parts []signalPart, styled bool) string {
	texts := make([]string, 0, len(parts))
	for _, p := range parts {
		if styled {
			texts = append(texts, p.style.Render(p.text))
			continue
		}
		texts = append(texts, p.text)
	}
	return strings.Join(texts, " ")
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
