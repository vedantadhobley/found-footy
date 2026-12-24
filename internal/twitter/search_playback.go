// Search pages need player identity, not the bytes Firefox preloads while paused.
package twitter

import (
	"errors"
	"net/http"
	"regexp"

	"github.com/mxschmitt/playwright-go"
)

// Match the path, never a file name inside a query. Keep manifests, posters
// and timeline JSON available. Segment requests can be fetch/XHR, not media.
var playbackFile = regexp.MustCompile(`(?i)^https://video\.twimg\.com/[^?#]*\.(mp4|m4s|ts|webm|m4a|aac)([?#]|$)`)

// prepareSearch installs a page-local rule before navigation. Passive
// observations remain independent; verification never uses this setup.
func (c *searchEvidenceCollector) prepareSearch(page playwright.Page) error {
	c.observe(page)
	if c.attachments == nil {
		return nil
	}
	if err := page.Route(playbackFile, c.declinePlayback); err != nil {
		return errors.New("cannot install search playback rule")
	}
	return nil
}

// declinePlayback never retries a request or exposes the CDN URL. Closing
// the page can race an outstanding abort, so count only acknowledged stops.
func (c *searchEvidenceCollector) declinePlayback(route playwright.Route) {
	if route.Request().Method() != http.MethodGet {
		_ = route.Fallback()
		return
	}
	if err := route.Abort("blockedbyclient"); err != nil {
		c.playbackErrors.Add(1)
		return
	}
	c.playbackBlocked.Add(1)
}
