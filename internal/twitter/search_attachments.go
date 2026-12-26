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

// Diagnostics are candidate counts, never provider values or driver errors.
const (
	attachmentInterrupted      = "interrupted"
	attachmentPageLimit        = "page_limit"
	attachmentNoCompletedPage  = "no_completed_page"
	attachmentInvalidLength    = "invalid_length"
	attachmentOversize         = "oversize"
	attachmentReadError        = "read_error"
	attachmentInvalidPermalink = "invalid_permalink"
	attachmentNoEntry          = "no_entry"
)

// timelineAttachments lives only until the search page closes. The evidence
// collector's mutex guards the handles, never the driver call to read them.
type timelineAttachments struct {
	pages       []attachmentPage
	overflow    bool
	allowShared bool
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
func (c *searchEvidenceCollector) completedPages() ([]playwright.Response, string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.attachments.overflow {
		return nil, attachmentPageLimit
	}
	var pages []playwright.Response
	for _, p := range c.attachments.pages {
		if p.finished {
			pages = append(pages, p.response)
		}
	}
	if len(pages) == 0 {
		return nil, attachmentNoCompletedPage
	}
	return pages, ""
}

// attachmentMatches is keyed by already-admitted DOM post, not by CDN asset
// or page position. An observed duplicate disqualifies that ID for this scan.
type attachmentMatches map[string]*attachmentMatch

type attachmentMatch struct {
	index    int
	seen     bool
	outcome  string
	url      string
	duration float64
	media    *discovery.BrowserMedia
}

// matchAttachments does not nominate posts. Filters, prior sightings, the time
// floor and direct DOM evidence all take precedence over this optional join.
func (c *searchEvidenceCollector) matchAttachments(ctx context.Context, videos []VideoRef, media []mediaObservation) attachmentMatches {
	if c.attachments == nil || len(videos) != len(media) {
		return nil
	}
	matches := make(attachmentMatches)
	for i, v := range videos {
		m := media[i]
		if !m.eligibleRoot() {
			continue
		}
		id := discovery.TwitterTweetID(v.TweetURL)
		if id == "" || v.VideoPageURL != discovery.TwitterTweetURL(id) {
			media[i].outcome = attachmentInvalidPermalink
			continue
		}
		match := &attachmentMatch{index: i, outcome: attachmentNoEntry}
		if c.attachments.allowShared {
			match.media = &discovery.BrowserMedia{}
		}
		matches[id] = match
	}
	if len(matches) == 0 {
		return nil
	}
	// A bad page invalidates the whole join, including earlier matches.
	failure := c.readAttachments(ctx, matches, videos)
	for _, match := range matches {
		if failure != "" {
			media[match.index].outcome = failure
		} else {
			media[match.index].outcome = match.outcome
		}
	}
	if failure != "" {
		return nil
	}
	return matches
}

// readAttachments returns a bounded reason if the scan cannot safely use its pages.
func (c *searchEvidenceCollector) readAttachments(ctx context.Context, matches attachmentMatches, videos []VideoRef) string {
	if ctx.Err() != nil || c.upstreamFailed() {
		return attachmentInterrupted
	}
	pages, failure := c.completedPages()
	if failure != "" {
		return failure
	}
	remaining := maxAttachmentScanBytes
	for _, response := range pages {
		if ctx.Err() != nil || c.upstreamFailed() {
			return attachmentInterrupted
		}
		limit := min(remaining, maxAttachmentPageBytes)
		if length := response.Headers()["content-length"]; length != "" {
			n, err := strconv.ParseUint(length, 10, 64)
			if err != nil {
				return attachmentInvalidLength
			}
			if n > uint64(limit) {
				return attachmentOversize
			}
		}
		body, err := response.Body()
		switch {
		case err != nil:
			failure = attachmentReadError
		case len(body) > limit:
			failure = attachmentOversize
		default:
			failure = matches.readPage(body, videos)
		}
		remaining -= len(body)
		clear(body)
		if failure != "" {
			return failure
		}
	}
	return ""
}

// apply transfers trusted attribution only after the entire scan is usable.
func (matches attachmentMatches) apply(videos []VideoRef) int {
	n := 0
	for _, match := range matches {
		v := &videos[match.index]
		v.Media = match.media
		if match.url != "" {
			v.VideoPageURL, v.DurationSeconds = match.url, match.duration
			n++
		}
	}
	return n
}
