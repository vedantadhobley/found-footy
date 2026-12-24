// Match existing rendered players to public files in the same search page.
package twitter

import (
	"context"
	"mime"
	"net/http"
	"strconv"

	"github.com/mxschmitt/playwright-go"

	"github.com/vedantadhobley/found-footy/internal/contract/discovery"
)

// Bound optional driver reads independently of the number of scrolls. The
// driver returns a whole decoded body, so also check its size after decoding.
const (
	maxAttachmentPages     = 8
	maxAttachmentPageBytes = 4 << 20
	maxAttachmentScanBytes = 8 << 20
)

// timelineAttachments lives only until the search page closes. The evidence
// collector's mutex guards the handles, never the driver call to read them.
type timelineAttachments struct {
	pages    []attachmentPage
	overflow bool
}

type attachmentPage struct {
	response playwright.Response
	finished bool
}

// observe receives only recognized timeline responses, never player traffic.
func (a *timelineAttachments) observe(r playwright.Response, headers map[string]string) {
	if r.Status() != http.StatusOK || headers["content-type"] == "" {
		return
	}
	kind, _, err := mime.ParseMediaType(headers["content-type"])
	if err != nil || kind != "application/json" {
		return
	}
	if frame := r.Frame(); frame == nil || frame.ParentFrame() != nil {
		return
	}
	if len(a.pages) >= maxAttachmentPages {
		a.overflow = true
		return
	}
	a.pages = append(a.pages, attachmentPage{response: r})
}

// finish joins by SDK request identity; pagination can reuse a URL.
func (a *timelineAttachments) finish(req playwright.Request) {
	for i, p := range a.pages {
		if p.response.Request() == req {
			a.pages[i].finished = true
			return
		}
	}
}

// completedPages never waits for a pending response or tries to refetch one.
func (c *searchEvidenceCollector) completedPages() []playwright.Response {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.attachments.overflow {
		return nil
	}
	var pages []playwright.Response
	for _, p := range c.attachments.pages {
		if p.finished {
			pages = append(pages, p.response)
		}
	}
	return pages
}

// attachmentMatches is keyed by already-admitted DOM post, not by CDN asset
// or page position. An observed duplicate disqualifies that ID for this scan.
type attachmentMatches map[string]*attachmentMatch

type attachmentMatch struct {
	index    int
	seen     bool
	url      string
	duration float64
}

// matchAttachments does not nominate posts. Filters, prior sightings, the time
// floor and direct DOM evidence all take precedence over this optional join.
func (c *searchEvidenceCollector) matchAttachments(ctx context.Context, videos []VideoRef, media []mediaObservation) attachmentMatches {
	if c.attachments == nil || len(videos) != len(media) || ctx.Err() != nil || c.upstreamFailed() {
		return nil
	}
	matches := make(attachmentMatches)
	for i, v := range videos {
		m := media[i]
		if m.attachment != "root" || (m.source != "blob" && m.source != "object" && m.source != "missing") {
			continue
		}
		id := discovery.TwitterTweetID(v.TweetURL)
		if id != "" && v.VideoPageURL == discovery.TwitterTweetURL(id) {
			matches[id] = &attachmentMatch{index: i}
		}
	}
	if len(matches) == 0 {
		return nil
	}
	remaining := maxAttachmentScanBytes
	for _, response := range c.completedPages() {
		if ctx.Err() != nil || c.upstreamFailed() {
			return nil
		}
		if length := response.Headers()["content-length"]; length != "" {
			n, err := strconv.ParseUint(length, 10, 64)
			if err != nil || n > uint64(min(remaining, maxAttachmentPageBytes)) {
				return nil
			}
		}
		body, err := response.Body()
		valid := err == nil && len(body) <= min(remaining, maxAttachmentPageBytes) && matches.readPage(body, videos)
		remaining -= len(body)
		clear(body)
		if !valid {
			return nil
		}
	}
	return matches
}

// apply changes only the pre-existing media fields after final scan classification.
func (matches attachmentMatches) apply(videos []VideoRef) int {
	n := 0
	for _, match := range matches {
		if match.url != "" {
			v := &videos[match.index]
			v.VideoPageURL, v.DurationSeconds = match.url, match.duration
			n++
		}
	}
	return n
}
