package ui

type Glyph struct {
	Name  string // what it marks, for jiraffe --glyphs
	Nerd  string // Nerd Font codepoint, shown when nerd_font is on
	Plain string // fallback when nerd_font is off
}

var StaleGlyph = Glyph{Name: "stale: days in status", Nerd: "\U000F051F", Plain: "⧖"} // nf-md-timer_sand

var ChecklistGlyph = Glyph{Name: "checklist: items ticked of total", Nerd: "\U000F0756", Plain: "☐"} // nf-md-format_list_checks

var ChangedGlyph = Glyph{Name: "changed since you last looked", Nerd: "\uF444", Plain: "●"} // nf-oct-dot_fill

var StatusMovedGlyph = Glyph{Name: "status changed since you last looked", Nerd: "\U000F04E1", Plain: "⇄"} // nf-md-swap_horizontal

// Status glyphs stand in for the status column in narrow lists, one per
// status category.
var (
	StatusToDoGlyph       = Glyph{Name: "status: to do", Nerd: "\uF10C", Plain: "○"}       // nf-fa-circle_o
	StatusInProgressGlyph = Glyph{Name: "status: in progress", Nerd: "\uF042", Plain: "◑"} // nf-fa-adjust
	StatusDoneGlyph       = Glyph{Name: "status: done", Nerd: "\uF00C", Plain: "✓"}        // nf-fa-check
)

var Glyphs = []Glyph{StaleGlyph, ChecklistGlyph, ChangedGlyph, StatusMovedGlyph, StatusToDoGlyph, StatusInProgressGlyph, StatusDoneGlyph}

func (g Glyph) For(nerd bool) string {
	if nerd {
		return g.Nerd
	}
	return g.Plain
}
