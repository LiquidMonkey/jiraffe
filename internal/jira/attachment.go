package jira

import (
	"net/url"

	"github.com/LiquidMonkey/jiraffe/internal/domain"
)

// viewableImages are the image types Jira's media service renders inline.
// GIF is left out: the thumbnail service drops the animation.
var viewableImages = map[string]bool{
	"image/png":  true,
	"image/jpeg": true,
	"image/webp": true,
	"image/bmp":  true,
}

// AttachmentURL returns the browser URL for an attachment on the site at
// baseURL. The content endpoint always answers with "Content-Disposition:
// attachment", so browsers download the file. For images it uses the
// thumbnail endpoint instead: asked for a size larger than any screenshot,
// it returns the original resolution inline, so the browser shows it.
func AttachmentURL(baseURL string, a domain.Attachment) string {
	id := url.PathEscape(a.ID)
	if viewableImages[a.MimeType] {
		return baseURL + "/rest/api/2/attachment/thumbnail/" + id + "?width=10000&height=10000"
	}
	return baseURL + "/rest/api/2/attachment/content/" + id
}
