package jira

import (
	"net/url"

	"github.com/LiquidMonkey/jiraffe/internal/domain"
)

// Types the thumbnail service renders inline. GIF is left out: the
// thumbnail drops the animation.
var viewableImages = map[string]bool{
	"image/png":  true,
	"image/jpeg": true,
	"image/webp": true,
	"image/bmp":  true,
}

// Built from the configured site, never a URL from Jira. The content
// endpoint always answers "Content-Disposition: attachment", so browsers
// download. For images the thumbnail endpoint, asked for a size larger than
// any screenshot, returns the original resolution inline.
func AttachmentURL(baseURL string, a domain.Attachment) string {
	id := url.PathEscape(a.ID)
	if viewableImages[a.MimeType] {
		return baseURL + "/rest/api/2/attachment/thumbnail/" + id + "?width=10000&height=10000"
	}
	return baseURL + "/rest/api/2/attachment/content/" + id
}
