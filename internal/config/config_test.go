package config

import (
	"io/fs"
	"reflect"
	"strings"
	"testing"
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
allow_assign: true
allow_transition: true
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
		{"all missing", map[string]string{"HOME": "/home/u"}, nil, "JIRA_API_TOKEN, JIRA_EMAIL (or email in"},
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
