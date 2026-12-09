// Package config loads jiraffe's settings from the environment.
//
// The API token is deliberately read from the environment only, never from a
// file: fill it per process from a password manager, e.g.
//
//	JIRA_API_TOKEN="$(pass-cli item view ... --field ...)" jiraffe 128
package config

import (
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
)

// Environment variable names.
const (
	EnvURL   = "JIRA_URL"
	EnvEmail = "JIRA_EMAIL"
	EnvToken = "JIRA_API_TOKEN"
)

// Config holds everything needed to talk to Jira.
type Config struct {
	BaseURL string // e.g. https://example.atlassian.net, no trailing slash
	Email   string
	Token   string
}

// Load reads the config through getenv (os.Getenv in production) and reports
// every missing or invalid variable at once.
func Load(getenv func(string) string) (Config, error) {
	cfg := Config{
		BaseURL: strings.TrimRight(strings.TrimSpace(getenv(EnvURL)), "/"),
		Email:   strings.TrimSpace(getenv(EnvEmail)),
		Token:   strings.TrimSpace(getenv(EnvToken)),
	}

	var missing []string
	for name, val := range map[string]string{EnvURL: cfg.BaseURL, EnvEmail: cfg.Email, EnvToken: cfg.Token} {
		if val == "" {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		slices.Sort(missing)
		return Config{}, fmt.Errorf("missing environment variable(s): %s", strings.Join(missing, ", "))
	}

	u, err := url.Parse(cfg.BaseURL)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return Config{}, errors.New(EnvURL + " must be an https URL, e.g. https://example.atlassian.net")
	}
	return cfg, nil
}
