package ui

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/LiquidMonkey/jiraffe/internal/config"
)

func setupScreen(t *testing.T, s Setup, msgs ...tea.Msg) (Setup, tea.Cmd) {
	t.Helper()
	var cmd tea.Cmd
	var m tea.Model = s
	for _, msg := range msgs {
		m, cmd = m.Update(msg)
	}
	return m.(Setup), cmd
}

func TestSetupExplainsMissingSettings(t *testing.T) {
	var wrote int
	se := &config.SetupError{Path: "/home/u/.config/jiraffe/config.yaml", NoFile: true, Missing: []string{config.SettingToken, config.SettingEmail, config.SettingURL}}
	s := NewSetup(se, func() (string, error) { wrote++; return se.Path, nil }, "nvim -p")
	s, _ = setupScreen(t, s, tea.WindowSizeMsg{Width: 100, Height: 40})
	screen := ansi.Strip(s.content())
	for _, want := range []string{"not created yet", "url: your Jira Cloud site", "email:", "API token", "token_command", "JIRA_API_TOKEN", "i create the config file"} {
		if !strings.Contains(screen, want) {
			t.Errorf("setup screen missing %q:\n%s", want, screen)
		}
	}
	if strings.Contains(screen, "e edit") {
		t.Error("e must wait until the file exists")
	}

	s, _ = setupScreen(t, s, press("i"))
	screen = ansi.Strip(s.content())
	if wrote != 1 || !strings.Contains(screen, "wrote "+se.Path) || !strings.Contains(screen, "e edit it in nvim") {
		t.Errorf("after i: wrote=%d\n%s", wrote, screen)
	}
	if _, cmd := setupScreen(t, s, press("e")); cmd == nil {
		t.Error("e must start the editor")
	}

	s, cmd := setupScreen(t, s, press("r"))
	if !s.Retry || cmd == nil {
		t.Errorf("r: retry=%v cmd=%v, want a retry and quit", s.Retry, cmd)
	}
}

func TestSetupShowsFileProblem(t *testing.T) {
	se := &config.SetupError{Path: "/c.yaml", Err: errors.New("/c.yaml: unknown theme \"neon\"")}
	s := NewSetup(se, nil, "")
	screen := ansi.Strip(s.content())
	if !strings.Contains(screen, "has a problem") || !strings.Contains(screen, `unknown theme "neon"`) || strings.Contains(screen, "e edit") {
		t.Errorf("screen:\n%s", screen)
	}
	if s, cmd := setupScreen(t, s, press("q")); s.Retry || cmd == nil {
		t.Errorf("q: retry=%v cmd=%v, want quit without retry", s.Retry, cmd)
	}
}
