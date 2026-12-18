package ui

import (
	"os/exec"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/LiquidMonkey/jiraffe/internal/config"
)

// Setup is the screen jiraffe shows instead of the boards when the config
// cannot start it (*config.SetupError): what is missing or wrong, how to
// fix it, and keys to create the config file, edit it and check again.
type Setup struct {
	err *config.SetupError
	// initConfig writes the default config file (config.Init) and returns
	// its path.
	initConfig func() (string, error)
	// editor is $VISUAL or $EDITOR, split into words; empty hides e.
	editor        []string
	status        string
	width, height int
	// Retry is set when the user asked to check the config again; the
	// program then quits so main can load the config anew.
	Retry bool
}

// NewSetup returns the setup screen for err. editor is the editor command
// ($VISUAL, else $EDITOR), "" when there is none.
func NewSetup(err *config.SetupError, initConfig func() (string, error), editor string) Setup {
	return Setup{err: err, initConfig: initConfig, editor: strings.Fields(editor)}
}

// editorDoneMsg reports that the editor closed.
type editorDoneMsg struct{ err error }

// Init does nothing: the screen waits for a key.
func (s Setup) Init() tea.Cmd { return nil }

// Update handles one message.
func (s Setup) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		s.width, s.height = msg.Width, msg.Height
	case editorDoneMsg:
		s.status = "editor closed: press r to check the config"
		if msg.err != nil {
			s.status = "editor: " + msg.err.Error()
		}
	case tea.KeyPressMsg:
		return s.handleKey(msg)
	}
	return s, nil
}

func (s Setup) handleKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "q", "ctrl+c", "esc":
		return s, tea.Quit
	case "r":
		s.Retry = true
		return s, tea.Quit
	case "i":
		if !s.err.NoFile {
			return s, nil
		}
		path, err := s.initConfig()
		if err != nil {
			s.status = err.Error()
			return s, nil
		}
		s.err.NoFile = false
		s.status = "wrote " + path + ": fill in the settings above, then press r"
	case "e":
		if len(s.editor) == 0 || s.err.NoFile {
			return s, nil
		}
		args := append(s.editor[1:len(s.editor):len(s.editor)], s.err.Path)
		cmd := exec.Command(s.editor[0], args...)
		return s, tea.ExecProcess(cmd, func(err error) tea.Msg { return editorDoneMsg{err} })
	}
	return s, nil
}

// View draws the screen.
func (s Setup) View() tea.View {
	v := tea.NewView(s.content())
	v.AltScreen = true
	v.WindowTitle = "jiraffe · setup"
	return v
}

func (s Setup) content() string {
	width := s.width
	if width <= 0 {
		width = 80
	}
	wrap := lipgloss.NewStyle().Width(max(20, width-4)).PaddingLeft(2)
	var b strings.Builder
	line := func(text string) { b.WriteString(wrap.Render(text) + "\n") }

	b.WriteString(st.Badge.Render(" jiraffe ") + " " + st.Title.Render("setup") + "\n\n")
	file := s.err.Path
	if s.err.NoFile {
		file += st.Faint.Render(" (not created yet)")
	}
	line(st.Faint.Render("Config file: ") + file)
	b.WriteString("\n")

	if s.err.Err != nil {
		b.WriteString(st.Section.Render("The config file has a problem") + "\n")
		line(st.Needed.Render(s.err.Err.Error()))
		b.WriteString("\n")
		line("Fix it in the file, then press r. Every setting with its default is in the README and in jiraffe --init-config.")
	} else {
		b.WriteString(st.Section.Render("jiraffe needs a few settings first") + "\n\n")
		for _, m := range s.err.Missing {
			for _, l := range missingHelp(m) {
				line(l)
			}
			b.WriteString("\n")
		}
		if s.err.NoFile {
			line("Press i to create the config file with every setting at its default, then fill these in.")
		} else {
			line("Set these in the config file, then press r.")
		}
	}

	b.WriteString("\n")
	if s.status != "" {
		line(st.Status.Render(s.status))
		b.WriteString("\n")
	}
	line(s.keyLine())
	return b.String()
}

// missingHelp explains a missing setting and where to get it.
func missingHelp(setting string) []string {
	key := func(k string) string { return st.Key.Bold(true).Render(k) }
	switch setting {
	case config.SettingURL:
		return []string{key("url") + ": your Jira Cloud site, e.g. https://example.atlassian.net " + st.Faint.Render("(or JIRA_URL)")}
	case config.SettingEmail:
		return []string{key("email") + ": the email you log in to Atlassian with " + st.Faint.Render("(or JIRA_EMAIL)")}
	}
	return []string{
		key("API token") + ": create one at https://id.atlassian.com/manage-profile/security/api-tokens and keep it in your password manager. Then set " + key("token_command") + " to a command that prints it, for example:",
		st.Faint.Render(`  token_command: op read "op://Work/Jira/credential"                  # 1Password`),
		st.Faint.Render(`  token_command: pass-cli item view --item-title "Jira" --field token  # Proton Pass`),
		st.Faint.Render(`  token_command: bw get password jira                                 # Bitwarden`),
		"Or set " + key("JIRA_API_TOKEN") + " when starting jiraffe.",
	}
}

// keyLine lists the keys that work now.
func (s Setup) keyLine() string {
	k := func(key, what string) string { return st.HelpKey.Bold(true).Render(key) + " " + st.Faint.Render(what) }
	var keys []string
	switch {
	case s.err.NoFile:
		keys = append(keys, k("i", "create the config file"))
	case len(s.editor) > 0:
		keys = append(keys, k("e", "edit it in "+s.editor[0]))
	}
	keys = append(keys, k("r", "check again"), k("q", "quit"))
	return strings.Join(keys, "   ")
}
