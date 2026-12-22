package domain

import (
	"regexp"
	"strings"
	"time"
)

// Longer summaries are cut at a word.
const maxBranchSummary = 50

// Letters a plain ASCII filter would drop from Dutch, German or French words.
var unaccent = strings.NewReplacer(
	"à", "a", "á", "a", "â", "a", "ä", "a", "ã", "a", "å", "a",
	"è", "e", "é", "e", "ê", "e", "ë", "e",
	"ì", "i", "í", "i", "î", "i", "ï", "i",
	"ò", "o", "ó", "o", "ô", "o", "ö", "o", "õ", "o", "ø", "o",
	"ù", "u", "ú", "u", "û", "u", "ü", "u",
	"ç", "c", "ñ", "n", "ß", "ss", "'", "", "’", "",
)

// Branch names get pasted into a shell, so Jira's text only adds letters,
// digits, "-" and "_".

// "202612_WEB-12"
func KeyBranch(is Issue, now time.Time) string {
	return now.Format("200601") + "_" + keepSafe(is.Key)
}

// Who a subtask is for: "BE - ", "GO test - ", "fe:". A dash needs a space on
// either side, so "Go live", "Go-live" and "PO-nummer" keep their first word.
var reRolePrefix = regexp.MustCompile(`(?i)^\s*(?:BE|FE|GO|PO)(?:\s+test)?(?:\s*:|\s+[-–—]|\s*[-–—]\s)\s*`)

// "202612_validate-postcodes", without a role prefix; "" when the summary has no usable letters.
func NameBranch(is Issue, now time.Time) string {
	name := slug(reRolePrefix.ReplaceAllString(is.Summary, ""))
	if name == "" {
		return ""
	}
	return now.Format("200601") + "_" + name
}

func keepSafe(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' || r == '_' {
			return r
		}
		return -1
	}, s)
}

func slug(s string) string {
	words := strings.FieldsFunc(unaccent.Replace(strings.ToLower(s)), func(r rune) bool {
		return (r < 'a' || r > 'z') && (r < '0' || r > '9')
	})
	out := ""
	for _, w := range words {
		if out == "" {
			out = w[:min(len(w), maxBranchSummary)]
			continue
		}
		if len(out)+1+len(w) > maxBranchSummary {
			break
		}
		out += "-" + w
	}
	return out
}
