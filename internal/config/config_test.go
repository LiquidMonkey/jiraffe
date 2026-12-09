package config

import (
	"strings"
	"testing"
)

func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestLoad(t *testing.T) {
	cfg, err := Load(env(map[string]string{
		EnvURL:   "https://example.atlassian.net/",
		EnvEmail: "me@example.com",
		EnvToken: " tok ",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.BaseURL != "https://example.atlassian.net" || cfg.Token != "tok" {
		t.Errorf("cfg = %+v", cfg)
	}
}

func TestLoadErrors(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		want string
	}{
		{"all missing", map[string]string{}, "JIRA_API_TOKEN, JIRA_EMAIL, JIRA_URL"},
		{"token missing", map[string]string{EnvURL: "https://x.atlassian.net", EnvEmail: "a@b.c"}, "missing environment variable(s): JIRA_API_TOKEN"},
		{"http url", map[string]string{EnvURL: "http://x.atlassian.net", EnvEmail: "a@b.c", EnvToken: "t"}, "must be an https URL"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Load(env(tt.env))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("err = %v, want containing %q", err, tt.want)
			}
		})
	}
}
