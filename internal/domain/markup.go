package domain

import (
	"regexp"
	"slices"
	"strings"
)

var (
	reHeading   = regexp.MustCompile(`(?m)^h[1-6]\.\s*`)
	reBlockTag  = regexp.MustCompile(`\{(?:code|noformat|quote|panel)(?::[^}]*)?\}`)
	reColor     = regexp.MustCompile(`\{color(?::[^}]*)?\}`)
	reMonospace = regexp.MustCompile(`\{\{(.+?)\}\}`)
	reImage     = regexp.MustCompile(`!([^!\s|]+)(?:\|[^!]*)?!`)
	reLinkText  = regexp.MustCompile(`\[([^\]|]+)\|([^\]]+)\]`)
	reLinkBare  = regexp.MustCompile(`\[((?:https?|mailto):[^\]]+)\]`)
	reMention   = regexp.MustCompile(`\[~(?:accountid:)?([^\]]+)\]`)
	reBullet    = regexp.MustCompile(`(?m)^[ \t]*([*#-]+)[ \t]+`)
	reBold      = regexp.MustCompile(`(^|[\s(])\*(\S(?:[^*\n]*\S)?)\*`)
	reBlankRuns = regexp.MustCompile(`\n{3,}`)
)

// wiki is raw Jira markup.
func Mentions(wiki, accountID string) bool {
	return slices.Contains(mentioned(wiki), accountID)
}

func mentioned(wiki string) []string {
	var ids []string
	for _, m := range reMention.FindAllStringSubmatch(wiki, -1) {
		ids = append(ids, m[1])
	}
	return ids
}

// Handles only markup seen on real boards (headings, lists, links, images,
// mentions, {noformat}/{code}/{quote}, {{monospace}}, *bold*); anything else
// stays as-is rather than guessing. names maps accountIds to the name a
// mention shows; an unknown one (or nil names) shows as "@someone".
func PlainText(wiki string, names map[string]string) string {
	s := strings.ReplaceAll(wiki, "\r\n", "\n")

	s = reHeading.ReplaceAllString(s, "")
	s = reBlockTag.ReplaceAllString(s, "")
	s = reColor.ReplaceAllString(s, "")
	s = reMonospace.ReplaceAllString(s, "$1")
	s = reImage.ReplaceAllString(s, "[image: $1]")
	s = reLinkText.ReplaceAllString(s, "$1 ($2)")
	s = reLinkBare.ReplaceAllString(s, "$1")
	s = reMention.ReplaceAllStringFunc(s, func(m string) string {
		if name := names[reMention.FindStringSubmatch(m)[1]]; name != "" {
			return "@" + name
		}
		return "@someone"
	})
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
