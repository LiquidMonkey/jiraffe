package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/LiquidMonkey/jiraffe/internal/config"
	"github.com/LiquidMonkey/jiraffe/internal/jira"
	"github.com/LiquidMonkey/jiraffe/internal/store"
	"github.com/LiquidMonkey/jiraffe/internal/tokencmd"
)

func TestParseAnywhere(t *testing.T) {
	for _, args := range [][]string{
		{"--plain", "--all", "112"},
		{"112", "--plain", "--all"},
		{"--plain", "112", "--all"},
	} {
		fs := flag.NewFlagSet("t", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		plain := fs.Bool("plain", false, "")
		all := fs.Bool("all", false, "")
		pos, err := parseAnywhere(fs, args)
		if err != nil || !*plain || !*all || !reflect.DeepEqual(pos, []string{"112"}) {
			t.Errorf("%v: pos=%v plain=%v all=%v err=%v", args, pos, *plain, *all, err)
		}
	}
}

func TestVersionFlag(t *testing.T) {
	var out strings.Builder
	version = "v1.2.3"
	defer func() { version = "" }()
	if err := run([]string{"--version"}, func(string) string { return "" }, &out); err != nil || out.String() != "jiraffe v1.2.3\n" {
		t.Errorf("out = %q, err = %v", out.String(), err)
	}
}

func TestLoadHint(t *testing.T) {
	wrapped := fmt.Errorf("current user: %w", jira.ErrUnauthorized)
	if h := loadHint(wrapped, "/c.yaml"); !strings.Contains(h, "email in /c.yaml") {
		t.Errorf("401 hint = %q", h)
	}
	_, cmdErr := tokencmd.Command("exit 4")(context.Background())
	if h := loadHint(fmt.Errorf("current user: %w", cmdErr), "/c.yaml"); !strings.Contains(h, "token_command in /c.yaml") {
		t.Errorf("token_command hint = %q", h)
	}
	if h := loadHint(errors.New("timeout"), "/c.yaml"); h != "" {
		t.Errorf("other errors get no hint, got %q", h)
	}
}

// The time a password manager takes to unlock must not count as load time.
func TestCountsWaitForTheTokenWithoutALimit(t *testing.T) {
	requests := 0
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { requests++ }))
	defer srv.Close()
	locked := errors.New("locked")
	token := func(ctx context.Context) (string, error) {
		if _, limited := ctx.Deadline(); limited {
			t.Error("waiting for the token has the board load's limit")
		}
		return "", locked
	}
	client := jira.NewWithTokenSource(srv.URL, "me@example.com", token, nil)
	count := boardCounts(config.Config{}, client, token, store.New(filepath.Join(t.TempDir(), "state.json")))
	if _, err := count(1); !errors.Is(err, locked) || requests != 0 {
		t.Errorf("err = %v after %d requests, want the token error and none", err, requests)
	}
}
