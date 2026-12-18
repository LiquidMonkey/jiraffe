// Package config loads jiraffe's settings from an optional YAML file and the
// environment.
//
// The API token itself is never read from the file. It comes from the
// environment (JIRA_API_TOKEN), or from token_command: a command that asks
// a password manager for it, run by package tokencmd once jiraffe is up.
package config

import (
	"bytes"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/LiquidMonkey/jiraffe/internal/domain"
	"github.com/LiquidMonkey/jiraffe/internal/keymap"
)

// Environment variable names.
const (
	EnvURL   = "JIRA_URL"
	EnvEmail = "JIRA_EMAIL"
	EnvToken = "JIRA_API_TOKEN"
	// EnvConfig overrides the config file path.
	EnvConfig = "JIRAFFE_CONFIG"
)

// Defaults for settings the file may leave out.
var (
	DefaultInternalGroupPrefixes = []string{"flink-"}
	DefaultPOGroups              = []string{"flink-product-owner"}
)

// DefaultFile is the config file --init-config writes: every key with its
// default value, so a user changes settings instead of looking them up.
//
//go:embed default.yaml
var DefaultFile []byte

// Edits jiraffe may write to Jira, as named in allow_edits.
const (
	EditAssign = "assign"
	EditStatus = "status"
)

var knownEdits = []string{EditAssign, EditStatus}

// Themes are the values of the theme setting, default first. The UI
// package defines the same names (ui.ThemeNames); a test keeps them equal.
var Themes = []string{"ansi", "catppuccin-latte", "catppuccin-frappe", "catppuccin-macchiato", "catppuccin-mocha"}

// Layouts are the values of the layout setting, default first:
//
//	auto      split when wide, portrait when narrow and tall, else one pane
//	split     list and details side by side whenever there is room
//	portrait  details below the list whenever there is room
//	single    one pane at a time
var Layouts = []string{"auto", "split", "portrait", "single"}

// DefaultStaleDays is how long an issue may sit in an active status before
// it is flagged as stale.
const DefaultStaleDays = 5

// Config holds everything jiraffe needs.
type Config struct {
	BaseURL string // e.g. https://example.atlassian.net, no trailing slash
	Email   string
	// Token is JIRA_API_TOKEN. When it is empty, TokenCommand is the
	// command that prints the token (docs/adr/0015-token-command.md).
	Token        string
	TokenCommand string

	// InternalGroupPrefixes marks a Jira user as an internal colleague when
	// one of their groups starts with any of these.
	InternalGroupPrefixes []string
	// POGroups marks a Jira user as product owner; checked before the
	// internal prefixes. Users matching neither are treated as PO too.
	POGroups []string
	// StaleDays flags issues in an active status for this many days or more.
	StaleDays int
	// Browser is the command that opens issue URLs, e.g. ["wslview"]; the
	// URL replaces "{url}" or is appended. Empty means auto-detect.
	Browser []string
	// NerdFont draws Nerd Font glyphs; off by default, since without the
	// font they render as boxes.
	NerdFont bool
	// AllowAssign (allow_edits: [assign]) enables assigning an issue to
	// yourself. Off by default, so jiraffe stays read-only.
	AllowAssign bool
	// AllowTransition (allow_edits: [status]) enables changing an issue's
	// status through a workflow transition. Off by default.
	AllowTransition bool
	// RecentBoards remembers opened boards for the start screen;
	// TrackChanges marks issues changed since you last saw them. Both on
	// by default; both off means jiraffe writes no state file.
	RecentBoards bool
	TrackChanges bool
	// RefreshSummary lists what changed after a refresh (R) in a popup.
	// On by default.
	RefreshSummary bool
	// Theme names the colour theme (one of Themes); Layout how the list
	// and details share the screen (one of Layouts).
	Theme  string
	Layout string
	// GroupBy is how a board groups its issues when it opens for the
	// first time; a board remembers the grouping you last chose on it.
	GroupBy domain.GroupBy
	// Keys holds every rebindable action's keys: the defaults with the
	// file's keybinding block laid over them.
	Keys keymap.Map
}

// fileConfig is the YAML file's shape. Unknown keys are rejected, so a
// token pasted into the file fails loudly instead of being used.
type fileConfig struct {
	URL                   string   `yaml:"url"`
	Email                 string   `yaml:"email"`
	TokenCommand          string   `yaml:"token_command"`
	InternalGroupPrefixes []string `yaml:"internal_group_prefixes"`
	POGroups              []string `yaml:"po_groups"`
	StaleDays             *int     `yaml:"stale_days"`
	Browser               []string `yaml:"browser"`
	NerdFont              bool     `yaml:"nerd_font"`
	AllowEdits            []string `yaml:"allow_edits"`
	RecentBoards          *bool    `yaml:"recent_boards"`
	TrackChanges          *bool    `yaml:"track_changes"`
	RefreshSummary        *bool    `yaml:"refresh_summary"`
	Theme                 string   `yaml:"theme"`
	Layout                string   `yaml:"layout"`
	GroupBy               string   `yaml:"group_by"`
	// Keybinding maps context → action → keys; actions left out keep
	// their default.
	Keybinding map[string]map[string]keyList `yaml:"keybinding"`
	// LegacyAllowAssign is the setting allow_edits replaced; it is only
	// read to point at the new one.
	LegacyAllowAssign *bool `yaml:"allow_assign"`
}

// keyList is an action's keys: one key (o) or a list ([o, O]).
type keyList []string

func (k *keyList) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		*k = keyList{n.Value}
		return nil
	}
	var list []string
	if err := n.Decode(&list); err != nil {
		return err
	}
	*k = list
	return nil
}

// Path returns the config file path: $JIRAFFE_CONFIG, else
// $XDG_CONFIG_HOME/jiraffe/config.yaml, else ~/.config/jiraffe/config.yaml.
func Path(getenv func(string) string) string {
	if p := getenv(EnvConfig); p != "" {
		return p
	}
	base := getenv("XDG_CONFIG_HOME")
	if base == "" {
		base = filepath.Join(getenv("HOME"), ".config")
	}
	return filepath.Join(base, "jiraffe", "config.yaml")
}

// Settings a SetupError can name as missing.
const (
	SettingURL   = "url"
	SettingEmail = "email"
	SettingToken = "token"
)

// SetupError is a config that jiraffe cannot start with: settings missing
// (Missing, in SettingURL, SettingEmail, SettingToken) or a file that does
// not read or check out (Err). The UI turns it into a setup screen.
type SetupError struct {
	Path    string
	NoFile  bool // no config file at Path
	Missing []string
	Err     error
}

func (e *SetupError) Error() string {
	if e.Err != nil {
		return e.Err.Error()
	}
	names := map[string]string{
		SettingURL:   EnvURL + " (or url in " + e.Path + ")",
		SettingEmail: EnvEmail + " (or email in " + e.Path + ")",
		SettingToken: EnvToken + " (or token_command in " + e.Path + ")",
	}
	var missing []string
	for _, m := range e.Missing {
		missing = append(missing, names[m])
	}
	slices.Sort(missing)
	hint := ""
	if e.NoFile {
		hint = "; run jiraffe --init-config to create " + e.Path
	}
	return fmt.Sprintf("missing setting(s): %s%s", strings.Join(missing, ", "), hint)
}

func (e *SetupError) Unwrap() error { return e.Err }

// Load reads the optional config file through readFile (os.ReadFile in
// production), applies environment overrides through getenv (os.Getenv),
// and reports every missing or invalid setting at once.
// Every error is a *SetupError.
func Load(getenv func(string) string, readFile func(string) ([]byte, error)) (Config, error) {
	cfg, err := load(getenv, readFile)
	var se *SetupError
	if err != nil && !errors.As(err, &se) {
		err = &SetupError{Path: Path(getenv), Err: err}
	}
	return cfg, err
}

func load(getenv func(string) string, readFile func(string) ([]byte, error)) (Config, error) {
	path := Path(getenv)
	var fc fileConfig
	raw, err := readFile(path)
	noFile := errors.Is(err, fs.ErrNotExist)
	switch {
	case noFile:
		// No file: environment and defaults only.
	case err != nil:
		return Config{}, fmt.Errorf("read %s: %w", path, err)
	default:
		dec := yaml.NewDecoder(bytes.NewReader(raw))
		dec.KnownFields(true)
		// An empty file yields io.EOF: treat it like no settings.
		if err := dec.Decode(&fc); err != nil && !errors.Is(err, io.EOF) {
			return Config{}, fmt.Errorf("parse %s: %w", path, err)
		}
	}

	cfg := Config{
		BaseURL:               firstNonEmpty(getenv(EnvURL), fc.URL),
		Email:                 firstNonEmpty(getenv(EnvEmail), fc.Email),
		Token:                 strings.TrimSpace(getenv(EnvToken)),
		TokenCommand:          strings.TrimSpace(fc.TokenCommand),
		InternalGroupPrefixes: orDefault(fc.InternalGroupPrefixes, DefaultInternalGroupPrefixes),
		POGroups:              orDefault(fc.POGroups, DefaultPOGroups),
		StaleDays:             DefaultStaleDays,
		Browser:               fc.Browser,
		NerdFont:              fc.NerdFont,
		RecentBoards:          fc.RecentBoards == nil || *fc.RecentBoards,
		TrackChanges:          fc.TrackChanges == nil || *fc.TrackChanges,
		RefreshSummary:        fc.RefreshSummary == nil || *fc.RefreshSummary,
		Theme:                 firstNonEmpty(fc.Theme, Themes[0]),
		Layout:                firstNonEmpty(fc.Layout, Layouts[0]),
	}
	if !slices.Contains(Themes, cfg.Theme) {
		return Config{}, fmt.Errorf("%s: unknown theme %q, want one of: %s", path, cfg.Theme, strings.Join(Themes, ", "))
	}
	if !slices.Contains(Layouts, cfg.Layout) {
		return Config{}, fmt.Errorf("%s: unknown layout %q, want one of: %s", path, cfg.Layout, strings.Join(Layouts, ", "))
	}
	if fc.GroupBy != "" {
		g, ok := domain.ParseGroupBy(fc.GroupBy)
		if !ok {
			return Config{}, fmt.Errorf("%s: unknown group_by %q, want one of: %s", path, fc.GroupBy, strings.Join(domain.GroupByNames(), ", "))
		}
		cfg.GroupBy = g
	}
	overrides := keymap.Map{}
	for ctx, actions := range fc.Keybinding {
		overrides[ctx] = map[string][]string{}
		for action, keys := range actions {
			overrides[ctx][action] = keys
		}
	}
	if cfg.Keys, err = keymap.Resolve(overrides); err != nil {
		return Config{}, fmt.Errorf("%s: %w", path, err)
	}
	if fc.LegacyAllowAssign != nil {
		return Config{}, fmt.Errorf("%s: allow_assign was replaced by allow_edits: use allow_edits: [assign]", path)
	}
	for _, e := range fc.AllowEdits {
		switch e {
		case EditAssign:
			cfg.AllowAssign = true
		case EditStatus:
			cfg.AllowTransition = true
		default:
			return Config{}, fmt.Errorf("%s: unknown edit %q in allow_edits, want any of: %s", path, e, strings.Join(knownEdits, ", "))
		}
	}
	cfg.BaseURL = strings.TrimRight(cfg.BaseURL, "/")
	if fc.StaleDays != nil {
		cfg.StaleDays = *fc.StaleDays
	}

	var missing []string
	if cfg.BaseURL == "" {
		missing = append(missing, SettingURL)
	}
	if cfg.Email == "" {
		missing = append(missing, SettingEmail)
	}
	if cfg.Token == "" && cfg.TokenCommand == "" {
		missing = append(missing, SettingToken)
	}
	if len(missing) > 0 {
		return Config{}, &SetupError{Path: path, NoFile: noFile, Missing: missing}
	}

	u, err := url.Parse(cfg.BaseURL)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return Config{}, errors.New("jira url must be an https URL, e.g. https://example.atlassian.net")
	}
	if cfg.StaleDays < 1 {
		return Config{}, errors.New("stale_days must be at least 1")
	}
	return cfg, nil
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v = strings.TrimSpace(v); v != "" {
			return v
		}
	}
	return ""
}

func orDefault(vals, def []string) []string {
	if len(vals) == 0 {
		return slices.Clone(def)
	}
	return vals
}

// Init writes DefaultFile to the config path, creating its directory. It
// never overwrites: an existing file is an error. It returns the path.
func Init(getenv func(string) string) (string, error) {
	path := Path(getenv)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return "", err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, fs.ErrExist) {
		return "", fmt.Errorf("%s already exists; edit it, or move it away first", path)
	}
	if err != nil {
		return "", err
	}
	if _, err := f.Write(DefaultFile); err != nil {
		f.Close()
		return "", err
	}
	return path, f.Close()
}
