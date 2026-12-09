package jira

import (
	"testing"

	"github.com/LiquidMonkey/jiraffe/internal/domain"
)

func TestAttachmentURL(t *testing.T) {
	const base = "https://example.atlassian.net"
	tests := map[string]string{
		"image/png":       base + "/rest/api/2/attachment/thumbnail/10057?width=10000&height=10000",
		"image/jpeg":      base + "/rest/api/2/attachment/thumbnail/10057?width=10000&height=10000",
		"image/gif":       base + "/rest/api/2/attachment/content/10057",
		"application/pdf": base + "/rest/api/2/attachment/content/10057",
		"":                base + "/rest/api/2/attachment/content/10057",
	}
	for mime, want := range tests {
		got := AttachmentURL(base, domain.Attachment{ID: "10057", MimeType: mime})
		if got != want {
			t.Errorf("%s: got %q, want %q", mime, got, want)
		}
	}
}
