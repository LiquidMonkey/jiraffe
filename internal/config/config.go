// Package config loads jiraffe's settings from an optional YAML file and the
// environment.
//
// The API token is deliberately read from the environment only, never from
// the file: fill it per process from a password manager, e.g.
//
//	JIRA_API_TOKEN="$(pass-cli item view ... --field ...)" jiraffe 128
package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"path/filepath"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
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

// DefaultStaleDays is how long an issue may sit in an active status before
// it is flagged as stale.
const DefaultStaleDays = 5

// Config holds everything jiraffe needs.
type Config struct {
	BaseURL string // e.g. https://example.atlassian.net, no trailing slash
	Email   string
	Token   string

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
	// AllowAssign enables one of jiraffe's two writes: assigning an issue
	// to yourself. Off by default, so jiraffe stays read-only.
	AllowAssign bool
	// AllowTransition enables the other write: changing an issue's status
	// through a workflow transition. Off by default.
	AllowTransition bool
}

// fileConfig is the YAML file's shape. Unknown keys are rejected, so a
// token pasted into the file fails loudly instead of being used.
type fileConfig struct {
	URL                   string   `yaml:"url"`
	Email                 string   `yaml:"email"`
	InternalGroupPrefixes []string `yaml:"internal_group_prefixes"`
	POGroups              []string `yaml:"po_groups"`
	StaleDays             *int     `yaml:"stale_days"`
	Browser               []string `yaml:"browser"`
	NerdFont              bool     `yaml:"nerd_font"`
	AllowAssign           bool     `yaml:"allow_assign"`
	AllowTransition       bool     `yaml:"allow_transition"`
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

// Load reads the optional config file through readFile (os.ReadFile in
// production), applies environment overrides through getenv (os.Getenv),
// and reports every missing or invalid setting at once.
func Load(getenv func(string) string, readFile func(string) ([]byte, error)) (Config, error) {
	path := Path(getenv)
	var fc fileConfig
	raw, err := readFile(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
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
		InternalGroupPrefixes: orDefault(fc.InternalGroupPrefixes, DefaultInternalGroupPrefixes),
		POGroups:              orDefault(fc.POGroups, DefaultPOGroups),
		StaleDays:             DefaultStaleDays,
		Browser:               fc.Browser,
		NerdFont:              fc.NerdFont,
		AllowAssign:           fc.AllowAssign,
		AllowTransition:       fc.AllowTransition,
	}
	cfg.BaseURL = strings.TrimRight(cfg.BaseURL, "/")
	if fc.StaleDays != nil {
		cfg.StaleDays = *fc.StaleDays
	}

	var missing []string
	if cfg.BaseURL == "" {
		missing = append(missing, EnvURL+" (or url in "+path+")")
	}
	if cfg.Email == "" {
		missing = append(missing, EnvEmail+" (or email in "+path+")")
	}
	if cfg.Token == "" {
		missing = append(missing, EnvToken)
	}
	if len(missing) > 0 {
		slices.Sort(missing)
		return Config{}, fmt.Errorf("missing setting(s): %s", strings.Join(missing, ", "))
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
