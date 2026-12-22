package ui

import (
	"fmt"
	"strings"
	"time"

	"charm.land/lipgloss/v2"

	"github.com/LiquidMonkey/jiraffe/internal/domain"
)

type signalPart struct {
	text  string
	style lipgloss.Style
}

// An unanswered mention, of me or by me, shows instead of the last comment. Days in status show only when stale, checklist items only when some are
// open. nerd picks the Nerd Font glyphs.
func signalParts(a domain.Attention, cl domain.Checklist, now time.Time, nerd bool) []signalPart {
	var parts []signalPart
	switch {
	case !a.MentionAt.IsZero():
		parts = append(parts, signalPart{"@" + a.MentionBy.Label() + " " + shortAge(now.Sub(a.MentionAt)), st.roleStyle(a.MentionBy)})
	case !a.NudgeAt.IsZero():
		parts = append(parts, signalPart{"nudge " + shortAge(now.Sub(a.NudgeAt)), st.Stale})
	case a.HasComment:
		parts = append(parts, signalPart{a.LastBy.Label() + " " + shortAge(now.Sub(a.LastAt)), st.roleStyle(a.LastBy)})
	}
	if a.Stale {
		parts = append(parts, signalPart{fmt.Sprintf("%s%dd", StaleGlyph.For(nerd), int(a.InStatus.Hours()/24)), st.Stale})
	}
	if a.ChecklistOpen {
		parts = append(parts, signalPart{fmt.Sprintf("%s%d/%d", ChecklistGlyph.For(nerd), cl.Done(), cl.Total), lipgloss.NewStyle().Foreground(st.th.Checklist)})
	}
	return parts
}

// e.g. "PO 2d ⧖6d ☐1/3".
func SignalText(a domain.Attention, cl domain.Checklist, now time.Time, nerd bool) string {
	return joinParts(signalParts(a, cl, now, nerd), func(p signalPart) string { return p.text })
}

func styledSignal(a domain.Attention, cl domain.Checklist, now time.Time, nerd bool) string {
	return joinParts(signalParts(a, cl, now, nerd), func(p signalPart) string { return p.style.Render(p.text) })
}

func joinParts(parts []signalPart, render func(signalPart) string) string {
	texts := make([]string, 0, len(parts))
	for _, p := range parts {
		texts = append(texts, render(p))
	}
	return strings.Join(texts, " ")
}

func shortAge(d time.Duration) string {
	switch {
	case d < time.Hour:
		return fmt.Sprintf("%dm", max(int(d.Minutes()), 0))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	}
	return fmt.Sprintf("%dd", int(d.Hours()/24))
}
