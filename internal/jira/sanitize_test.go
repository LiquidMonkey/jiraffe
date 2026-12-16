package jira

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

func TestSanitize(t *testing.T) {
	tests := map[string]string{
		"plain text":                     "plain text",
		"keeps\nnewlines\tand tabs":      "keeps\nnewlines\tand tabs",
		"crlf\r\nline":                   "crlf\nline",
		"title\x1b]0;PWNED\x07":          "title]0;PWNED",
		"clip\x1b]52;c;ZXZpbA==\x07":     "clip]52;c;ZXZpbA==",
		"clear\x1b[2J":                   "clear[2J",
		"c1\u009b31m":                    "c131m",
		"del\x7f":                        "del",
		"unicode ✅ é ⏳ stays":            "unicode ✅ é ⏳ stays",
		"bell\x07 backspace\x08 nul\x00": "bell backspace nul",
	}
	for in, want := range tests {
		if got := sanitize(in); got != want {
			t.Errorf("sanitize(%q) = %q, want %q", in, got, want)
		}
	}
}

// Every Jira string must be sanitized at the boundary: the client is the
// only place jiraffe reads untrusted text from.
func TestClientSanitizesEverything(t *testing.T) {
	const esc = "\x1b]52;c;ZXZpbA==\x07"
	c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		e := `\u001b]52;c;ZXZpbA==\u0007`
		switch {
		case strings.HasSuffix(r.URL.Path, "/issue"):
			w.Write([]byte(`{"total":1,"issues":[{"key":"A-1` + e + `","fields":{
				"summary":"s` + e + `","description":"d` + e + `",
				"status":{"id":"1","name":"st` + e + `","statusCategory":{"key":"new"}},
				"assignee":{"accountId":"a","displayName":"as` + e + `"},
				"parent":{"key":"P-1","fields":{"summary":"p` + e + `"}},
				"attachment":[{"id":"1","filename":"f` + e + `","mimeType":"m` + e + `"}],
				"comment":{"total":1,"comments":[{"author":{"accountId":"x","displayName":"au` + e + `"},"body":"b` + e + `"}]}}}]}`))
		case strings.HasSuffix(r.URL.Path, "/comment"):
			w.Write([]byte(`{"total":1,"comments":[{"author":{"displayName":"au` + e + `"},"body":"b` + e + `"}]}`))
		case strings.HasSuffix(r.URL.Path, "/configuration"):
			w.Write([]byte(`{"columnConfig":{"columns":[{"name":"col` + e + `","statuses":[]}]}}`))
		case strings.HasSuffix(r.URL.Path, "/sprint"):
			w.Write([]byte(`{"values":[{"id":1,"name":"sp` + e + `"}]}`))
		case strings.HasSuffix(r.URL.Path, "/board/1"):
			w.Write([]byte(`{"name":"bo` + e + `","type":"scrum"}`))
		case strings.HasSuffix(r.URL.Path, "/board/2"):
			w.WriteHeader(http.StatusBadRequest)
			w.Write([]byte(`{"errorMessages":["err` + e + `"]}`))
		}
	})
	ctx := context.Background()
	var got []string

	res, err := c.Issues(ctx, Scope{BoardID: 1})
	if err != nil {
		t.Fatal(err)
	}
	is := res.Issues[0]
	got = append(got, is.Key, is.Summary, is.Description, is.Status, is.Assignee, is.Parent+is.Epic, is.Comments[0].AuthorName, is.Comments[0].Body,
		is.Attachments[0].Filename, is.Attachments[0].MimeType)
	comments, _ := c.Comments(ctx, "A-1")
	got = append(got, comments[0].AuthorName, comments[0].Body)
	cols, _ := c.Columns(ctx, 1)
	sprints, _ := c.OpenSprints(ctx, 1)
	sp := sprints[0]
	info, _ := c.Board(ctx, 1)
	_, boardErr := c.Board(ctx, 2)
	got = append(got, cols[0].Name, sp.Name, info.Name, boardErr.Error())

	for _, s := range got {
		if strings.ContainsAny(s, "\x1b\x07") || strings.Contains(s, esc) {
			t.Errorf("unsanitized value: %q", s)
		}
	}
}
