package domain

import (
	"regexp"
	"strings"
)

// Jira wiki markup patterns, in the order PlainText applies them.
var (
	reHeading   = regexp.MustCompile(`(?m)^h[1-6]\.\s*`)
	reBlockTag  = regexp.MustCompile(`\{(?:code|noformat|quote|panel)(?::[^}]*)?\}`)
	reColor     = regexp.MustCompile(`\{color(?::[^}]*)?\}`)
	reMonospace = regexp.MustCompile(`\{\{(.+?)\}\}`)
	reImage     = regexp.MustCompile(`!([^!\s|]+)(?:\|[^!]*)?!`)
	reLinkText  = regexp.MustCompile(`\[([^\]|]+)\|([^\]]+)\]`)
	reLinkBare  = regexp.MustCompile(`\[((?:https?|mailto):[^\]]+)\]`)
	reMention   = regexp.MustCompile(`\[~(?:accountid:)?[^\]]+\]`)
	reBullet    = regexp.MustCompile(`(?m)^[ \t]*([*#-]+)[ \t]+`)
	reBold      = regexp.MustCompile(`(^|[\s(])\*(\S(?:[^*\n]*\S)?)\*`)
	reBlankRuns = regexp.MustCompile(`\n{3,}`)
)

// PlainText converts Jira wiki markup to readable plain text for a terminal.
// It handles the markup seen on real boards (headings, lists, links, images,
// mentions, {noformat}/{code}/{quote} blocks, {{monospace}}, *bold*) and
// leaves anything else as-is rather than guessing.
func PlainText(wiki string) string {
	s := strings.ReplaceAll(wiki, "\r\n", "\n")

	s = reHeading.ReplaceAllString(s, "")
	s = reBlockTag.ReplaceAllString(s, "")
	s = reColor.ReplaceAllString(s, "")
	s = reMonospace.ReplaceAllString(s, "$1")
	s = reImage.ReplaceAllString(s, "[image: $1]")
	s = reLinkText.ReplaceAllString(s, "$1 ($2)")
	s = reLinkBare.ReplaceAllString(s, "$1")
	s = reMention.ReplaceAllString(s, "@someone")
	s = reBullet.ReplaceAllStringFunc(s, bullet)
	s = reBold.ReplaceAllString(s, "$1$2")

	s = reBlankRuns.ReplaceAllString(s, "\n\n")
	return strings.TrimSpace(s)
}

// bullet turns "* ", "** ", "# " into an indented "• ".
func bullet(m string) string {
	marks := strings.TrimSpace(m)
	depth := len(marks)
	return strings.Repeat("  ", depth-1) + "• "
}
