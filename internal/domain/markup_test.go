package domain

import "testing"

func TestPlainText(t *testing.T) {
	tests := []struct {
		name, in, want string
	}{
		{"empty", "", ""},
		{"plain stays", "Just text.", "Just text."},
		{"heading", "h2. Steps\nDo this", "Steps\nDo this"},
		{"crlf", "a\r\nb", "a\nb"},
		{"bullets", "* one\n** nested\n# numbered\n- dash", "• one\n  • nested\n• numbered\n• dash"},
		{"bold", "this is *important* now", "this is important now"},
		{"bold at line start", "*Note:* read", "Note: read"},
		{"asterisk math untouched", "2 * 3 * 4", "2 * 3 * 4"},
		{"link with text", "see [docs|https://example.com/a]", "see docs (https://example.com/a)"},
		{"bare link", "see [https://example.com]", "see https://example.com"},
		{"mention", "ping [~accountid:5570:abc] please", "ping @someone please"},
		{"mention of a known user", "ping [~accountid:5570:known] please", "ping @Sam Bakker please"},
		{"image", "!screenshot.png|thumbnail! below", "[image: screenshot.png] below"},
		{"monospace", "run {{drush cr}} first", "run drush cr first"},
		{"noformat block", "{noformat}\nerror 500\n{noformat}", "error 500"},
		{"code with lang", "{code:php}\n$a = 1;\n{code}", "$a = 1;"},
		{"quote", "{quote}said so{quote}", "said so"},
		{"color", "{color:#ff0000}red{color}", "red"},
		{"collapse blank lines", "a\n\n\n\nb", "a\n\nb"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := PlainText(tt.in, map[string]string{"5570:known": "Sam Bakker"}); got != tt.want {
				t.Errorf("PlainText(%q)\n got %q\nwant %q", tt.in, got, tt.want)
			}
		})
	}
}
