package jira

import "strings"

// sanitize removes characters that a terminal would interpret instead of
// print: ESC (so no ANSI/OSC sequences such as clipboard writes, title
// changes or hidden hyperlinks), all other C0 controls except newline and
// tab, DEL, and the C1 range, which some terminals also treat as controls.
// Every string that comes from Jira passes through here before it reaches
// the rest of jiraffe, because anyone who can edit an issue controls it.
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

// Sanitize is sanitize for text from outside Jira that reaches the
// terminal too, such as a token command's error output.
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
