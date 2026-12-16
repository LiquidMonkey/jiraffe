package ui

// Glyph is a symbol jiraffe draws, with a Nerd Font version and a plain
// Unicode fallback that renders in any font.
type Glyph struct {
	Name  string // what it marks, for jiraffe --glyphs
	Nerd  string // Nerd Font codepoint, shown when nerd_font is on
	Plain string // fallback when nerd_font is off
}

// StaleGlyph marks the days an issue has sat in an active status.
var StaleGlyph = Glyph{Name: "stale: days in status", Nerd: "\U000F051F", Plain: "⧖"} // nf-md-timer_sand

// ChecklistGlyph marks ticked of total checklist items.
var ChecklistGlyph = Glyph{Name: "checklist: items ticked of total", Nerd: "\U000F0756", Plain: "☐"} // nf-md-format_list_checks

// ChangedGlyph marks an issue Jira updated after I last saw it.
var ChangedGlyph = Glyph{Name: "changed since you last looked", Nerd: "\uF444", Plain: "●"} // nf-oct-dot_fill

// StatusMovedGlyph marks an issue whose status changed since I last saw it.
var StatusMovedGlyph = Glyph{Name: "status changed since you last looked", Nerd: "\U000F04E1", Plain: "⇄"} // nf-md-swap_horizontal

// Status glyphs stand in for the status column in narrow lists, one per
// status category.
var (
	StatusToDoGlyph       = Glyph{Name: "status: to do", Nerd: "\uF10C", Plain: "○"}       // nf-fa-circle_o
	StatusInProgressGlyph = Glyph{Name: "status: in progress", Nerd: "\uF042", Plain: "◑"} // nf-fa-adjust
	StatusDoneGlyph       = Glyph{Name: "status: done", Nerd: "\uF00C", Plain: "✓"}        // nf-fa-check
)

// Glyphs lists every glyph jiraffe uses, for jiraffe --glyphs.
var Glyphs = []Glyph{StaleGlyph, ChecklistGlyph, ChangedGlyph, StatusMovedGlyph, StatusToDoGlyph, StatusInProgressGlyph, StatusDoneGlyph}

// For returns the Nerd Font or the plain version.
func (g Glyph) For(nerd bool) string {
	if nerd {
		return g.Nerd
	}
	return g.Plain
}
