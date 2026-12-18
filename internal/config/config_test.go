package config

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/LiquidMonkey/jiraffe/internal/domain"
	"github.com/LiquidMonkey/jiraffe/internal/keymap"
)

func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

// files serves file contents by path; other paths do not exist.
func files(m map[string]string) func(string) ([]byte, error) {
	return func(p string) ([]byte, error) {
		s, ok := m[p]
		if !ok {
			return nil, fs.ErrNotExist
		}
		return []byte(s), nil
	}
}

const cfgPath = "/home/u/.config/jiraffe/config.yaml"

var baseEnv = map[string]string{"HOME": "/home/u", EnvToken: " tok "}

func with(extra map[string]string) map[string]string {
	m := map[string]string{}
	for k, v := range baseEnv {
		m[k] = v
	}
	for k, v := range extra {
		m[k] = v
	}
	return m
}

func TestLoadEnvOnlyUsesDefaults(t *testing.T) {
	cfg, err := Load(env(with(map[string]string{EnvURL: "https://example.atlassian.net/", EnvEmail: "me@example.com"})), files(nil))
	if err != nil {
		t.Fatal(err)
	}
	want := Config{
		BaseURL:               "https://example.atlassian.net",
		Email:                 "me@example.com",
		Token:                 "tok",
		InternalGroupPrefixes: []string{"flink-"},
		POGroups:              []string{"flink-product-owner"},
		StaleDays:             5,
		RecentBoards:          true,
		TrackChanges:          true,
		RefreshSummary:        true,
		Theme:                 "ansi",
		Layout:                "auto",
		Keys:                  keymap.Defaults(),
	}
	if !reflect.DeepEqual(cfg, want) {
		t.Errorf("cfg = %+v\nwant  %+v", cfg, want)
	}
}

func TestLoadFileWithEnvOverride(t *testing.T) {
	file := `url: https://file.atlassian.net
email: file@example.com
internal_group_prefixes: [acme-]
po_groups: [acme-po, client-po]
stale_days: 3
browser: [wslview]
nerd_font: true
allow_edits: [assign, status]
`
	cfg, err := Load(env(with(map[string]string{EnvEmail: "env@example.com"})), files(map[string]string{cfgPath: file}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.BaseURL != "https://file.atlassian.net" || cfg.Email != "env@example.com" || cfg.StaleDays != 3 || !cfg.NerdFont || !cfg.AllowAssign || !cfg.AllowTransition || !reflect.DeepEqual(cfg.Browser, []string{"wslview"}) ||
		!reflect.DeepEqual(cfg.InternalGroupPrefixes, []string{"acme-"}) || !reflect.DeepEqual(cfg.POGroups, []string{"acme-po", "client-po"}) {
		t.Errorf("cfg = %+v", cfg)
	}
}

func TestPath(t *testing.T) {
	tests := []struct {
		env  map[string]string
		want string
	}{
		{map[string]string{"HOME": "/home/u"}, "/home/u/.config/jiraffe/config.yaml"},
		{map[string]string{"HOME": "/home/u", "XDG_CONFIG_HOME": "/xdg"}, "/xdg/jiraffe/config.yaml"},
		{map[string]string{"HOME": "/home/u", EnvConfig: "/tmp/j.yaml"}, "/tmp/j.yaml"},
	}
	for _, tt := range tests {
		if got := Path(env(tt.env)); got != tt.want {
			t.Errorf("Path(%v) = %q, want %q", tt.env, got, tt.want)
		}
	}
}

func TestLoadErrors(t *testing.T) {
	okEnv := with(map[string]string{EnvURL: "https://x.atlassian.net", EnvEmail: "a@b.c"})
	tests := []struct {
		name  string
		env   map[string]string
		files map[string]string
		want  string
	}{
		{"all missing", map[string]string{"HOME": "/home/u"}, nil, "JIRA_API_TOKEN (or token_command in " + cfgPath + "), JIRA_EMAIL (or email in"},
		{"http url", with(map[string]string{EnvURL: "http://x.atlassian.net", EnvEmail: "a@b.c"}), nil, "must be an https URL"},
		{"token in file rejected", okEnv, map[string]string{cfgPath: "token: abc\n"}, "field token not found"},
		{"bad yaml", okEnv, map[string]string{cfgPath: "url: [\n"}, "parse " + cfgPath},
		{"stale_days zero", okEnv, map[string]string{cfgPath: "stale_days: 0\n"}, "stale_days must be at least 1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Load(env(tt.env), files(tt.files))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("err = %v, want containing %q", err, tt.want)
			}
		})
	}
}

func TestEmptyFileIsFine(t *testing.T) {
	_, err := Load(env(with(map[string]string{EnvURL: "https://x.atlassian.net", EnvEmail: "a@b.c"})), files(map[string]string{cfgPath: ""}))
	if err != nil {
		t.Fatal(err)
	}
}

func TestAllowEdits(t *testing.T) {
	base := "url: https://x.atlassian.net\nemail: a@example.com\n"
	load := func(extra string) (Config, error) {
		return Load(env(with(nil)), files(map[string]string{cfgPath: base + extra}))
	}
	cfg, err := load("allow_edits: [status]\n")
	if err != nil || cfg.AllowAssign || !cfg.AllowTransition {
		t.Errorf("[status]: cfg=%+v err=%v", cfg, err)
	}
	cfg, err = load("")
	if err != nil || cfg.AllowAssign || cfg.AllowTransition {
		t.Errorf("no allow_edits must allow nothing: cfg=%+v err=%v", cfg, err)
	}
	if _, err := load("allow_edits: [asign]\n"); err == nil || !strings.Contains(err.Error(), `unknown edit "asign"`) {
		t.Errorf("typo: err = %v", err)
	}
	if _, err := load("allow_assign: true\n"); err == nil || !strings.Contains(err.Error(), "use allow_edits: [assign]") {
		t.Errorf("old setting: err = %v", err)
	}
}

// The file --init-config writes must parse, and must hold the same values
// the code uses when a key is left out.
func TestDefaultFileMatchesDefaults(t *testing.T) {
	file := strings.Replace(string(DefaultFile), `url: ""`, `url: "https://x.atlassian.net"`, 1)
	file = strings.Replace(file, `email: ""`, `email: "a@example.com"`, 1)
	fromFile, err := Load(env(with(nil)), files(map[string]string{cfgPath: file}))
	if err != nil {
		t.Fatal(err)
	}
	empty := "url: https://x.atlassian.net\nemail: a@example.com\n"
	fromCode, err := Load(env(with(nil)), files(map[string]string{cfgPath: empty}))
	if err != nil {
		t.Fatal(err)
	}
	fromFile.Browser, fromCode.Browser = nil, nil // [] and nil both mean auto-detect
	if !reflect.DeepEqual(fromFile, fromCode) {
		t.Errorf("default.yaml %+v\ncode defaults %+v", fromFile, fromCode)
	}
}

func TestMissingSettingsHintInit(t *testing.T) {
	_, err := Load(env(map[string]string{"HOME": "/home/u", EnvToken: "t"}), files(nil))
	if err == nil || !strings.Contains(err.Error(), "jiraffe --init-config") {
		t.Errorf("err = %v, want the --init-config hint when no file exists", err)
	}
}

func TestInit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "config.yaml")
	getenv := func(k string) string {
		if k == EnvConfig {
			return path
		}
		return ""
	}
	got, err := Init(getenv)
	if err != nil || got != path {
		t.Fatalf("Init = %q, %v", got, err)
	}
	raw, err := os.ReadFile(path)
	if err != nil || string(raw) != string(DefaultFile) {
		t.Errorf("written file differs from DefaultFile (err %v)", err)
	}
	if fi, _ := os.Stat(path); fi.Mode().Perm() != 0o600 {
		t.Errorf("mode = %v, want 0600", fi.Mode().Perm())
	}
	os.WriteFile(path, []byte("mine"), 0o600)
	if _, err := Init(getenv); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Errorf("second Init: err = %v, want a refusal", err)
	}
	if raw, _ := os.ReadFile(path); string(raw) != "mine" {
		t.Error("Init overwrote an existing file")
	}
}

func TestHistorySettings(t *testing.T) {
	base := "url: https://x.atlassian.net\nemail: a@example.com\n"
	cfg, err := Load(env(with(nil)), files(map[string]string{cfgPath: base + "recent_boards: false\ntrack_changes: false\n"}))
	if err != nil || cfg.RecentBoards || cfg.TrackChanges {
		t.Errorf("cfg=%+v err=%v, want both off", cfg, err)
	}
}

func TestThemeAndLayout(t *testing.T) {
	base := "url: https://x.atlassian.net\nemail: a@example.com\n"
	cfg, err := Load(env(with(nil)), files(map[string]string{cfgPath: base + "theme: catppuccin-mocha\nlayout: portrait\n"}))
	if err != nil || cfg.Theme != "catppuccin-mocha" || cfg.Layout != "portrait" {
		t.Fatalf("cfg = %+v, err %v", cfg, err)
	}
	for _, bad := range []string{"theme: dracula\n", "layout: tiles\n"} {
		_, err := Load(env(with(nil)), files(map[string]string{cfgPath: base + bad}))
		if err == nil || !strings.Contains(err.Error(), "want one of") {
			t.Errorf("%q: err = %v, want the list of values", bad, err)
		}
	}
}

func TestGroupBy(t *testing.T) {
	base := "url: https://x.atlassian.net\nemail: a@example.com\n"
	cfg, err := Load(env(with(nil)), files(map[string]string{cfgPath: base + "group_by: parent\n"}))
	if err != nil || cfg.GroupBy != domain.ByParent {
		t.Fatalf("GroupBy = %v, err %v, want parent", cfg.GroupBy, err)
	}
	_, err = Load(env(with(nil)), files(map[string]string{cfgPath: base + "group_by: swimlane\n"}))
	if err == nil || !strings.Contains(err.Error(), "column, parent, epic, assignee") {
		t.Errorf("err = %v, want the list of groupings", err)
	}
}

func TestKeybinding(t *testing.T) {
	base := "url: https://x.atlassian.net\nemail: a@example.com\n"
	cfg, err := Load(env(with(nil)), files(map[string]string{cfgPath: base +
		"keybinding:\n  board:\n    page_down: f\n    bottom: [G, end]\n  group_menu:\n    assignee: u\n"}))
	if err != nil {
		t.Fatal(err)
	}
	if got := cfg.Keys[keymap.Board][keymap.PageDown]; !reflect.DeepEqual(got, []string{"f"}) {
		t.Errorf("page_down = %v, want [f] (a single key without a list)", got)
	}
	if got := cfg.Keys[keymap.Board][keymap.Bottom]; !reflect.DeepEqual(got, []string{"G", "end"}) {
		t.Errorf("bottom = %v", got)
	}
	if got := cfg.Keys[keymap.Board][keymap.Quit]; !reflect.DeepEqual(got, []string{"q"}) {
		t.Errorf("quit = %v, want the default", got)
	}

	for in, want := range map[string]string{
		"keybinding:\n  board:\n    jump: x\n":     `unknown action "jump"`,
		"keybinding:\n  board:\n    fold_all: g\n": `"g" is bound to both fold_all and group_menu`,
		"keybinding:\n  board:\n    up: []\n":      "needs at least one key",
		"keybinding:\n  board:\n    up: {k: 1}\n":  "parse",
	} {
		_, err := Load(env(with(nil)), files(map[string]string{cfgPath: base + in}))
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: err = %v, want %q", in, err, want)
		}
	}
}

// token_command stands in for JIRA_API_TOKEN; the environment still wins.
func TestTokenCommand(t *testing.T) {
	file := map[string]string{cfgPath: "url: https://x.atlassian.net\nemail: a@b.c\ntoken_command: ' op read \"op://Work/Jira/credential\" '\n"}
	cfg, err := Load(env(map[string]string{"HOME": "/home/u"}), files(file))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Token != "" || cfg.TokenCommand != `op read "op://Work/Jira/credential"` {
		t.Errorf("token = %q, command = %q", cfg.Token, cfg.TokenCommand)
	}
	if cfg, _ = Load(env(with(nil)), files(file)); cfg.Token != "tok" {
		t.Errorf("token = %q, want JIRA_API_TOKEN when both are set", cfg.Token)
	}
	_, err = Load(env(map[string]string{"HOME": "/home/u"}), files(map[string]string{cfgPath: "url: https://x.atlassian.net\nemail: a@b.c\n"}))
	if err == nil || !strings.Contains(err.Error(), "JIRA_API_TOKEN (or token_command in") {
		t.Errorf("err = %v, want both ways named", err)
	}
}

// Every Load error is a SetupError, so the UI can show a setup screen.
func TestLoadErrorsAreSetupErrors(t *testing.T) {
	_, err := Load(env(map[string]string{"HOME": "/home/u"}), files(nil))
	var se *SetupError
	if !errors.As(err, &se) || !se.NoFile || !reflect.DeepEqual(se.Missing, []string{SettingURL, SettingEmail, SettingToken}) || se.Path != cfgPath {
		t.Fatalf("err = %#v", err)
	}
	_, err = Load(env(with(nil)), files(map[string]string{cfgPath: "url: https://x.atlassian.net\nemail: a@b.c\ntheme: neon\n"}))
	if !errors.As(err, &se) || se.Err == nil || len(se.Missing) > 0 || !strings.Contains(se.Error(), "unknown theme") {
		t.Fatalf("err = %#v", err)
	}
}
