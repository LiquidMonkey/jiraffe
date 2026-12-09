// Command jiraffe shows a Jira board as a digest in the terminal.
//
// Usage:
//
//	jiraffe [--plain [--all]] <board-id>
//
// Requires JIRA_URL, JIRA_EMAIL and JIRA_API_TOKEN in the environment.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"text/tabwriter"

	tea "charm.land/bubbletea/v2"

	"github.com/LiquidMonkey/jiraffe/internal/config"
	"github.com/LiquidMonkey/jiraffe/internal/jira"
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
		fmt.Fprintln(fs.Output(), "usage: jiraffe [--plain [--all]] <board-id>")
		fs.PrintDefaults()
	}
	plain := fs.Bool("plain", false, "print issues as a plain table instead of starting the TUI")
	all := fs.Bool("all", false, "with --plain: include finished issues")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		fs.Usage()
		return errors.New("expected exactly one board id")
	}
	boardID, err := strconv.Atoi(fs.Arg(0))
	if err != nil || boardID <= 0 {
		return fmt.Errorf("board id must be a positive number, got %q", fs.Arg(0))
	}

	cfg, err := config.Load(getenv)
	if err != nil {
		return err
	}
	client := jira.New(cfg.BaseURL, cfg.Email, cfg.Token, nil)

	src := newSource(client, boardID)
	if *plain {
		return printPlain(context.Background(), src, *all, stdout)
	}
	_, err = tea.NewProgram(ui.New(boardID, src)).Run()
	return err
}

func printPlain(ctx context.Context, src *source, includeDone bool, out io.Writer) error {
	b, err := src.Board(ctx, includeDone)
	if err != nil {
		return err
	}

	tw := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "KEY\tSTATUS\tASSIGNEE\tSUMMARY")
	for _, is := range b.Issues {
		assignee := is.Assignee
		if assignee == "" {
			assignee = "-"
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", is.Key, is.Status, assignee, is.Summary)
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	if b.Total > len(b.Issues) {
		fmt.Fprintf(out, "\nshowing the first %d of %d issues\n", len(b.Issues), b.Total)
	}
	return nil
}
