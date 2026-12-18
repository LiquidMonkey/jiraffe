// Command jiraffe shows a Jira board as a digest in the terminal.
//
// Usage:
//
//	jiraffe [--sprint <name|id>] [--plain [--all]] <board-id>
//	jiraffe                      start screen: recent boards, board search
//	jiraffe --glyphs
//	jiraffe --init-config
//	jiraffe --version
//
// Requires JIRA_API_TOKEN in the environment. JIRA_URL and JIRA_EMAIL come
// from the environment or ~/.config/jiraffe/config.yaml.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"runtime/debug"
	"strconv"
	"text/tabwriter"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/LiquidMonkey/jiraffe/internal/browser"
	"github.com/LiquidMonkey/jiraffe/internal/config"
	"github.com/LiquidMonkey/jiraffe/internal/domain"
	"github.com/LiquidMonkey/jiraffe/internal/jira"
	"github.com/LiquidMonkey/jiraffe/internal/source"
	"github.com/LiquidMonkey/jiraffe/internal/store"
	"github.com/LiquidMonkey/jiraffe/internal/tokencmd"
	"github.com/LiquidMonkey/jiraffe/internal/ui"
)

// version is set by the release build (GoReleaser ldflags, -X main.version).
var version = ""

// buildVersion is the release version, else the module version that
// go install recorded, else "dev" for a local build.
func buildVersion() string {
	if version != "" {
		return version
	}
	if bi, ok := debug.ReadBuildInfo(); ok && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
		return bi.Main.Version
	}
	return "dev"
}

func main() {
	if err := run(os.Args[1:], os.Getenv, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "jiraffe:", err)
		os.Exit(1)
	}
}

func run(args []string, getenv func(string) string, stdout io.Writer) error {
	fs := flag.NewFlagSet("jiraffe", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), "usage: jiraffe [--sprint <name|id>] [--plain [--all]] <board-id>\n       jiraffe                (start screen: recent boards, board search)\n       jiraffe --glyphs\n       jiraffe --init-config\n       jiraffe --version")
		fs.PrintDefaults()
	}
	plain := fs.Bool("plain", false, "print issues as a plain table instead of starting the TUI")
	all := fs.Bool("all", false, "with --plain: include finished issues")
	sprint := fs.String("sprint", "", "scrum boards: show this sprint, by id or (part of its) name; default the active sprint, else the next future one")
	glyphs := fs.Bool("glyphs", false, "show the glyphs jiraffe uses, to check whether your font has them")
	showVersion := fs.Bool("version", false, "print the jiraffe version, then exit")
	initConfig := fs.Bool("init-config", false, "write a config file with every setting at its default, then exit; never overwrites")
	pos, err := parseAnywhere(fs, args)
	if err != nil {
		return err
	}
	if *showVersion {
		fmt.Fprintln(stdout, "jiraffe", buildVersion())
		return nil
	}
	if *initConfig {
		path, err := config.Init(getenv)
		if err != nil {
			return err
		}
		fmt.Fprintf(stdout, "wrote %s: set url and email, then change what you need\n", path)
		return nil
	}
	if *glyphs {
		return printGlyphs(stdout)
	}
	boardID, err := boardArg(fs, pos, *plain, *sprint)
	if err != nil {
		return err
	}

	cfg, err := config.Load(getenv, os.ReadFile)
	// A config jiraffe cannot start with opens the setup screen, which
	// explains what to set; r there loads the config again.
	for err != nil && !*plain {
		var se *config.SetupError
		if !errors.As(err, &se) {
			return err
		}
		retry, serr := runSetup(se, getenv)
		if serr != nil || !retry {
			return serr
		}
		cfg, err = config.Load(getenv, os.ReadFile)
	}
	if err != nil {
		return err
	}
	client, token := newClient(cfg)

	if *plain {
		return printPlain(context.Background(), source.New(client, boardID, *sprint, cfg), *all, cfg.NerdFont, stdout)
	}
	if err := ui.SetTheme(cfg.Theme); err != nil {
		return err
	}
	opener := browser.Opener{Configured: cfg.Browser, Env: browser.SystemEnv()}
	opts := ui.Options{
		Layout:  cfg.Layout,
		GroupBy: cfg.GroupBy,
		Keys:    cfg.Keys,

		RefreshSummary: cfg.RefreshSummary,
		LoadHint:       func(err error) string { return loadHint(err, config.Path(getenv)) },
		Open: func(issueKey string) error {
			return opener.Open(cfg.BaseURL + "/browse/" + url.PathEscape(issueKey))
		},
		NerdFont: cfg.NerdFont,
		// The browser's own Jira login authorizes the download, so the
		// API token never leaves jiraffe.
		OpenAttachment: func(a domain.Attachment) error {
			return opener.Open(jira.AttachmentURL(cfg.BaseURL, a))
		},
	}
	addEdits(&opts, cfg, client)
	launch := newLauncher(cfg, client, getenv, boardID, *sprint)
	// Fetch the token while the UI starts; the first Jira request waits
	// for this run instead of starting its own.
	go func() { _, _ = token(context.Background()) }()
	_, err = tea.NewProgram(ui.NewRoot(launch, opts, boardID)).Run()
	return err
}

// loadHint says how to fix a board load that failed on the credentials.
func loadHint(err error, path string) string {
	switch {
	case errors.Is(err, tokencmd.ErrCommand):
		return "token_command in " + path + " did not hand over a token. Run it in a terminal to see what it says, unlock your password manager if it is locked, then press R."
	case errors.Is(err, jira.ErrUnauthorized):
		return "Check email in " + path + " (or JIRA_EMAIL) and that the token belongs to that account. A revoked or expired token needs a new one: https://id.atlassian.com/manage-profile/security/api-tokens"
	}
	return ""
}

// runSetup shows the setup screen for a config jiraffe cannot start with;
// retry reports that the user asked to check the config again.
func runSetup(se *config.SetupError, getenv func(string) string) (retry bool, err error) {
	editor := getenv("VISUAL")
	if editor == "" {
		editor = getenv("EDITOR")
	}
	setup := ui.NewSetup(se, func() (string, error) { return config.Init(getenv) }, editor)
	m, err := tea.NewProgram(setup).Run()
	if err != nil {
		return false, err
	}
	return m.(ui.Setup).Retry, nil
}

// JIRA_API_TOKEN wins over token_command (docs/adr/0015, 0016).
func newClient(cfg config.Config) (*jira.Client, jira.TokenSource) {
	if cfg.Token != "" {
		token := func(context.Context) (string, error) { return cfg.Token, nil }
		return jira.NewWithTokenSource(cfg.BaseURL, cfg.Email, token, nil), token
	}
	token, forget := tokencmd.Cached(tokencmd.Command(cfg.TokenCommand))
	client := jira.NewWithTokenSource(cfg.BaseURL, cfg.Email, token, nil)
	// Without this, R after a 401 resends the cached bad token.
	client.OnRejected(forget)
	return client, token
}

// jiraTimeout bounds each Jira call made from the TUI.
const jiraTimeout = 30 * time.Second

// jiraCtx is the context for one Jira call from the TUI.
func jiraCtx() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), jiraTimeout)
}

// boardArg reads the optional board id. No board id means the start
// screen, except for --plain, which prints one board and so needs its id.
func boardArg(fs *flag.FlagSet, pos []string, plain bool, sprint string) (int, error) {
	switch {
	case len(pos) > 1:
		fs.Usage()
		return 0, errors.New("expected one board id")
	case len(pos) == 1:
		boardID, err := strconv.Atoi(pos[0])
		if err != nil || boardID <= 0 {
			return 0, fmt.Errorf("board id must be a positive number, got %q", pos[0])
		}
		return boardID, nil
	case plain:
		fs.Usage()
		return 0, errors.New("--plain needs a board id")
	case sprint != "":
		return 0, errors.New("--sprint needs a board id")
	}
	return 0, nil
}

// addEdits sets the writes allow_edits enables; the rest stay nil, which
// hides them in the edit menu.
func addEdits(opts *ui.Options, cfg config.Config, client *jira.Client) {
	if cfg.AllowAssign {
		opts.Assign = func(issueKey, accountID string) error {
			ctx, cancel := jiraCtx()
			defer cancel()
			return client.AssignIssue(ctx, issueKey, accountID)
		}
	}
	if !cfg.AllowTransition {
		return
	}
	// Transitions and Transition are set together, or not at all.
	opts.Transitions = func(issueKey string) ([]domain.Transition, error) {
		ctx, cancel := jiraCtx()
		defer cancel()
		return client.Transitions(ctx, issueKey)
	}
	opts.Transition = func(issueKey, transitionID string) error {
		ctx, cancel := jiraCtx()
		defer cancel()
		return client.TransitionIssue(ctx, issueKey, transitionID)
	}
}

// newLauncher wires the start screen and board opening to Jira and the
// local state file.
func newLauncher(cfg config.Config, client *jira.Client, getenv func(string) string, boardID int, sprint string) ui.Launcher {
	// One local state file holds the recent boards and seen times; with
	// both settings off jiraffe neither reads nor writes it.
	var state *store.Store
	if cfg.RecentBoards || cfg.TrackChanges {
		state = store.New(store.Path(getenv))
	}
	launch := ui.Launcher{
		Open: func(id, sprintID int) (ui.Source, ui.History) {
			// --sprint picks a sprint of the board named on the command
			// line only; a sprint picked on the start screen wins.
			sp := ""
			if id == boardID && sprintID == 0 {
				sp = sprint
			}
			var h ui.History
			if state != nil {
				h = store.NewHistory(state, id, cfg.RecentBoards, cfg.TrackChanges)
			}
			return source.New(client, id, sp, cfg).AtSprint(sprintID), h
		},
		Sprints: func(id int) ([]ui.SprintRef, error) {
			ctx, cancel := jiraCtx()
			defer cancel()
			info, err := client.Board(ctx, id)
			if err != nil || !info.Scrum {
				return nil, err
			}
			open, err := client.OpenSprints(ctx, id)
			out := make([]ui.SprintRef, len(open))
			for i, sp := range open {
				out[i] = ui.SprintRef{ID: sp.ID, Name: sp.Name, Active: sp.Active}
			}
			return out, err
		},
		Search: func(query string) ([]ui.BoardRef, error) {
			ctx, cancel := jiraCtx()
			defer cancel()
			found, err := client.SearchBoards(ctx, query)
			out := make([]ui.BoardRef, len(found))
			for i, b := range found {
				out[i] = ui.BoardRef{ID: b.ID, Name: b.Name, Scrum: b.Scrum, Project: b.Project}
			}
			return out, err
		},
	}
	if state != nil && cfg.RecentBoards {
		launch.Recent = func() ([]ui.BoardRef, error) {
			recent, err := state.Recent()
			out := make([]ui.BoardRef, len(recent))
			for i, b := range recent {
				out[i] = ui.BoardRef{ID: b.ID, Name: b.Name, LastOpened: b.LastOpened}
			}
			return out, err
		}
		launch.Forget = state.Forget
	}
	return launch
}

// parseAnywhere parses flags before and after positional arguments, so
// "jiraffe 112 --plain" works like "jiraffe --plain 112". The flag package
// alone stops at the first positional argument.
func parseAnywhere(fs *flag.FlagSet, args []string) ([]string, error) {
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		args = fs.Args()
		if len(args) == 0 {
			return pos, nil
		}
		pos = append(pos, args[0])
		args = args[1:]
	}
}

// printGlyphs shows every glyph in both versions, so users can see in their
// own terminal whether the Nerd Font ones render.
func printGlyphs(out io.Writer) error {
	tw := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "NERD FONT\tPLAIN\tMEANING")
	for _, g := range ui.Glyphs {
		fmt.Fprintf(tw, "%s\t%s\t%s\n", g.Nerd, g.Plain, g.Name)
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	_, err := fmt.Fprintln(out, "\nIf the NERD FONT column shows boxes or nothing, leave nerd_font off.\nIf it shows an hourglass, set nerd_font: true in the config file.")
	return err
}

func printPlain(ctx context.Context, src *source.Source, includeDone, nerd bool, out io.Writer) error {
	b, err := src.Board(ctx, includeDone)
	if err != nil {
		return err
	}

	now := time.Now()
	tw := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "!\tKEY\tSTATUS\tSIGNAL\tASSIGNEE\tSUMMARY")
	for _, is := range b.Issues {
		a := domain.Assess(is, b.Me, b.StaleDays, now)
		needed := ""
		if a.Needed {
			needed = "!"
		}
		assignee := is.Assignee
		if assignee == "" {
			assignee = "-"
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\n", needed, is.Key, is.Status, ui.SignalText(a, is.Checklist, now, nerd), assignee, is.Summary)
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	if b.Total > len(b.Issues) {
		fmt.Fprintf(out, "\nshowing the first %d of %d issues\n", len(b.Issues), b.Total)
	}
	return nil
}
