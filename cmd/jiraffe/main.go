// Command jiraffe shows a Jira board as a digest in the terminal.
//
// Usage:
//
//	jiraffe [--sprint <name|id>] [--plain [--all]] <board-id>
//	jiraffe --glyphs
//	jiraffe --init-config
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
	"github.com/LiquidMonkey/jiraffe/internal/ui"
)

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
		fmt.Fprintln(fs.Output(), "usage: jiraffe [--sprint <name|id>] [--plain [--all]] <board-id>\n       jiraffe --glyphs\n       jiraffe --init-config")
		fs.PrintDefaults()
	}
	plain := fs.Bool("plain", false, "print issues as a plain table instead of starting the TUI")
	all := fs.Bool("all", false, "with --plain: include finished issues")
	sprint := fs.String("sprint", "", "scrum boards: show this sprint, by id or (part of its) name; default the active sprint, else the next future one")
	glyphs := fs.Bool("glyphs", false, "show the glyphs jiraffe uses, to check whether your font has them")
	initConfig := fs.Bool("init-config", false, "write a config file with every setting at its default, then exit; never overwrites")
	if err := fs.Parse(args); err != nil {
		return err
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
	if fs.NArg() != 1 {
		fs.Usage()
		return errors.New("expected exactly one board id")
	}
	boardID, err := strconv.Atoi(fs.Arg(0))
	if err != nil || boardID <= 0 {
		return fmt.Errorf("board id must be a positive number, got %q", fs.Arg(0))
	}

	cfg, err := config.Load(getenv, os.ReadFile)
	if err != nil {
		return err
	}
	client := jira.New(cfg.BaseURL, cfg.Email, cfg.Token, nil)

	src := source.New(client, boardID, *sprint, cfg)
	if *plain {
		return printPlain(context.Background(), src, *all, cfg.NerdFont, stdout)
	}
	opener := browser.Opener{Configured: cfg.Browser, Env: browser.SystemEnv()}
	var assign func(issueKey, accountID string) error
	if cfg.AllowAssign {
		assign = func(issueKey, accountID string) error {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			return client.AssignIssue(ctx, issueKey, accountID)
		}
	}
	var transitions func(issueKey string) ([]domain.Transition, error)
	var transition func(issueKey, transitionID string) error
	if cfg.AllowTransition {
		transitions = func(issueKey string) ([]domain.Transition, error) {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			return client.Transitions(ctx, issueKey)
		}
		transition = func(issueKey, transitionID string) error {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			return client.TransitionIssue(ctx, issueKey, transitionID)
		}
	}
	// One local state file holds the recent boards and seen times; with
	// both settings off jiraffe neither reads nor writes it.
	var history ui.History
	if cfg.RecentBoards || cfg.TrackChanges {
		history = store.NewHistory(store.New(store.Path(getenv)), boardID, cfg.RecentBoards, cfg.TrackChanges)
	}
	opts := ui.Options{
		Open: func(issueKey string) error {
			return opener.Open(cfg.BaseURL + "/browse/" + url.PathEscape(issueKey))
		},
		// The browser's own Jira login authorizes the download, so the
		// API token never leaves jiraffe.
		NerdFont: cfg.NerdFont,
		Assign:   assign,
		// Transitions and Transition are set together, or not at all.
		Transitions: transitions,
		Transition:  transition,
		History:     history,
		OpenAttachment: func(a domain.Attachment) error {
			return opener.Open(jira.AttachmentURL(cfg.BaseURL, a))
		},
	}
	_, err = tea.NewProgram(ui.New(boardID, src, opts)).Run()
	return err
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
