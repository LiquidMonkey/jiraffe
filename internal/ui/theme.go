package ui

import (
	"fmt"
	"image/color"

	"charm.land/lipgloss/v2"

	"github.com/LiquidMonkey/jiraffe/internal/domain"
)

// theme holds the UI's colours. The default is built from the terminal's
// own 16 ANSI colours, so it follows the terminal theme; the theme setting
// can pick a fixed palette instead (see themes).
type theme struct {
	Panel  color.Color // popup background
	Card   color.Color // inner block of a popup; NoColor shows the terminal background
	Text   color.Color // text on Panel and Card
	Accent color.Color // badges, group headers, section titles, key names
	OnAcc  color.Color // text on Accent
	Muted  color.Color // secondary text on Panel

	IssueKey color.Color
	// Status colours by status category; NoColor keeps the terminal's text colour.
	ToDo, InProgress, Done color.Color
	// Commenter roles in signals and comment headers.
	Me, Internal, PO, Unknown color.Color
	Mine                      color.Color // my name as assignee
	Warn                      color.Color // the ! marker and stale issues
	Checklist                 color.Color
	Changed                   color.Color // issues changed since I last saw them
	// Pane divider: Border normally, BorderFocus beside the focused detail.
	Border, BorderFocus color.Color
}

// ansiTheme uses ANSI colour numbers: 0-7 normal, 8-15 bright.
var ansiTheme = theme{
	Panel:  lipgloss.Color("0"),
	Card:   lipgloss.NoColor{},
	Text:   lipgloss.Color("15"),
	Accent: lipgloss.Color("8"),
	OnAcc:  lipgloss.Color("0"),
	Muted:  lipgloss.Color("7"),

	IssueKey:   lipgloss.Color("6"),
	ToDo:       lipgloss.NoColor{},
	InProgress: lipgloss.Color("3"),
	Done:       lipgloss.Color("2"),
	Me:         lipgloss.Color("2"),
	Internal:   lipgloss.Color("6"),
	PO:         lipgloss.Color("5"),
	Unknown:    lipgloss.Color("7"),
	Mine:       lipgloss.Color("12"),
	Warn:       lipgloss.Color("1"),
	Checklist:  lipgloss.Color("4"),
	Changed:    lipgloss.Color("14"),

	Border:      lipgloss.Color("8"),
	BorderFocus: lipgloss.Color("7"),
}

// styles are the lipgloss styles the UI draws with, built from one theme.
type styles struct {
	th theme

	Title, Badge, TitleAccent, Faint, Status lipgloss.Style
	ColumnHead, Group, Cursor, BlurCursor    lipgloss.Style
	Key, Needed, Stale, Mine, Changed, Moved lipgloss.Style
	// Reopened marks a status that left done; MovedOn a status that moved
	// forward, the least interesting move.
	Reopened, MovedOn    lipgloss.Style
	Section, CommentHead lipgloss.Style
	HelpKey, HelpDesc    lipgloss.Style
	// Popup text on Panel and Card: normal and secondary.
	PopupText, PopupMuted lipgloss.Style
	// Border is the left border of the detail pane beside the list, in the
	// focus colour when the detail has focus; Divider is the line above it
	// in portrait layout.
	Border, BorderFocus, Divider, DividerFocus lipgloss.Style
}

// st is the active style set. One theme per run, so a package variable is
// enough; SetTheme replaces it at start-up.
var st = newStyles(ansiTheme)

// SetTheme picks the theme by its theme setting name; call it before the
// first model is built. An unknown name is an error and keeps the theme.
func SetTheme(name string) error {
	th, ok := themes[name]
	if !ok {
		return fmt.Errorf("unknown theme %q", name)
	}
	st = newStyles(th)
	return nil
}

func newStyles(th theme) styles {
	s := lipgloss.NewStyle()
	return styles{
		th:           th,
		Title:        s.Bold(true),
		Badge:        s.Background(th.Accent).Foreground(th.OnAcc),
		TitleAccent:  s.Foreground(th.Accent).Bold(true),
		Faint:        s.Faint(true),
		Status:       s.Italic(true),
		ColumnHead:   s.Faint(true),
		Group:        s.Foreground(th.Accent).Bold(true),
		Cursor:       s.Reverse(true),
		BlurCursor:   s.Underline(true),
		Key:          s.Foreground(th.IssueKey),
		Needed:       s.Foreground(th.Warn).Bold(true),
		Stale:        s.Foreground(th.Warn),
		Mine:         s.Foreground(th.Mine),
		Changed:      s.Foreground(th.Changed).Bold(true),
		Moved:        s.Foreground(th.Changed),
		Reopened:     s.Foreground(th.Warn).Bold(true),
		MovedOn:      s.Foreground(th.Changed).Faint(true),
		Section:      s.Foreground(th.Accent).Bold(true),
		CommentHead:  s.Bold(true),
		HelpKey:      s.Foreground(th.Accent),
		HelpDesc:     s.Faint(true),
		PopupText:    s.Foreground(th.Text),
		PopupMuted:   s.Foreground(th.Muted),
		Border:       s.Border(lipgloss.NormalBorder(), false, false, false, true).BorderForeground(th.Border).PaddingLeft(1),
		BorderFocus:  s.Border(lipgloss.NormalBorder(), false, false, false, true).BorderForeground(th.BorderFocus).PaddingLeft(1),
		Divider:      s.Foreground(th.Border),
		DividerFocus: s.Foreground(th.BorderFocus),
	}
}

// statusStyle colours a status by its category.
func (s styles) statusStyle(c domain.StatusCategory) lipgloss.Style {
	switch c {
	case domain.CategoryInProgress:
		return lipgloss.NewStyle().Foreground(s.th.InProgress)
	case domain.CategoryDone:
		return lipgloss.NewStyle().Foreground(s.th.Done)
	}
	return lipgloss.NewStyle().Foreground(s.th.ToDo)
}

// roleStyle colours a commenter role.
func (s styles) roleStyle(r domain.Role) lipgloss.Style {
	switch r {
	case domain.RoleMe:
		return lipgloss.NewStyle().Foreground(s.th.Me)
	case domain.RoleInternal:
		return lipgloss.NewStyle().Foreground(s.th.Internal)
	case domain.RolePO:
		return lipgloss.NewStyle().Foreground(s.th.PO)
	}
	return lipgloss.NewStyle().Foreground(s.th.Unknown)
}
