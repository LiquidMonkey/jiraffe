package jira

import "strings"

// Every string from Jira passes through here before it reaches the rest of
// jiraffe: anyone who can edit an issue controls it. Drops ESC (no ANSI/OSC
// clipboard writes, title changes, hidden hyperlinks), other C0 controls
// except newline and tab, DEL, and C1, which some terminals also obey.
func sanitize(s string) string {
	if strings.IndexFunc(s, isControl) < 0 {
		return s
	}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.Map(func(r rune) rune {
		if isControl(r) {
			return -1
		}
		return r
	}, s)
}

// For non-Jira text that reaches the terminal, such as token command
// error output.
func Sanitize(s string) string { return sanitize(s) }

func isControl(r rune) bool {
	switch {
	case r == '\n' || r == '\t':
		return false
	case r < 0x20, r == 0x7f:
		return true
	case r >= 0x80 && r <= 0x9f:
		return true
	}
	return false
}
