// Timeline accounting observes existing Playwright events without routing, per-request I/O or waits.
package twitter

import (
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/mxschmitt/playwright-go"

	"github.com/vedantadhobley/found-footy/internal/contract/discovery"
	twittercontract "github.com/vedantadhobley/found-footy/internal/contract/twittersearch"
	"github.com/vedantadhobley/found-footy/internal/observability/vocabulary"
)

// timelineAccountingCollector retains at most MaxTimelineRecords SDK request
// references. Totals continue beyond the detail cap; unmatched events make
// truncation or missing request observations explicit rather than inventing IDs.
type timelineAccountingCollector struct {
	mu      sync.Mutex
	started time.Time
	totals  twittercontract.TimelineAccounting
	indices map[playwright.Request]int
}

// newTimelineAccounting creates a scan identity independent of query and account.
func newTimelineAccounting() *timelineAccountingCollector {
	started := time.Now()
	return &timelineAccountingCollector{
		started: started,
		totals:  twittercontract.TimelineAccounting{ScanID: uuid.NewString(), StartedAt: started.UTC()},
		indices: make(map[playwright.Request]int),
	}
}

// request observes the existing dispatch event, not proof that X received or charged it.
func (c *timelineAccountingCollector) request(request playwright.Request) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, exists := c.indices[request]; exists {
		return
	}
	c.totals.Requests++
	if len(c.totals.Records) >= twittercontract.MaxTimelineRecords {
		c.totals.DroppedRecords++
		return
	}
	c.indices[request] = len(c.totals.Records)
	c.totals.Records = append(c.totals.Records, twittercontract.TimelineRequestRecord{
		Sequence: c.totals.Requests, StartedMS: time.Since(c.started).Milliseconds(),
	})
}

// response reads only initializer-backed SDK values; it never requests a body or extra headers.
func (c *timelineAccountingCollector) response(response playwright.Response) {
	request := response.Request()
	status, headers := response.Status(), response.Headers()
	c.mu.Lock()
	defer c.mu.Unlock()
	index, matched := c.indices[request]
	if matched && c.totals.Records[index].ResponseMS != nil {
		return
	}
	c.totals.Responses++
	if status == 429 {
		c.totals.RateLimited++
	}
	if status >= 500 && status <= 599 {
		c.totals.ServerErrors++
	}
	if !matched {
		c.totals.UnmatchedEvents++
		return
	}
	ms := time.Since(c.started).Milliseconds()
	record := &c.totals.Records[index]
	record.ResponseMS, record.Status = &ms, status
	record.RateLimitLimit = quotaInteger(headers["x-rate-limit-limit"])
	record.RateLimitRemain = quotaInteger(headers["x-rate-limit-remaining"])
	record.RateLimitReset = quotaInteger(headers["x-rate-limit-reset"])
}

// end distinguishes response-body completion from transport failure, including failure after headers.
func (c *timelineAccountingCollector) end(request playwright.Request, failed bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	index, matched := c.indices[request]
	if matched && c.totals.Records[index].EndedMS != nil {
		return
	}
	if failed {
		c.totals.Failed++
	} else {
		c.totals.Finished++
	}
	if !matched {
		c.totals.UnmatchedEvents++
		return
	}
	ms := time.Since(c.started).Milliseconds()
	record := &c.totals.Records[index]
	record.EndedMS, record.Failed = &ms, failed
}

// snapshot copies bounded state without waiting for outstanding requests or changing search behavior.
func (c *timelineAccountingCollector) snapshot() *twittercontract.TimelineAccounting {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := c.totals
	out.ObservedAt = time.Now().UTC()
	out.Records = append([]twittercontract.TimelineRequestRecord(nil), c.totals.Records...)
	return &out
}

// quotaInteger preserves missing, malformed, negative and overflowing header values as unknown.
func quotaInteger(raw string) *int64 {
	value, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || value < 0 {
		return nil
	}
	return &value
}

// mediaObservation retains no URLs or post identifiers. Only allowlisted
// values can become keys in the browser diagnostic.
type mediaObservation struct {
	source, attachment, outcome string
	preservedRoot, recheck      bool
}

// eligibleRoot excludes untrusted direct sources and ambiguous players.
func (m mediaObservation) eligibleRoot() bool {
	return m.attachment == "root" && (m.source == "blob" || m.source == "object" || m.source == "missing")
}

// observe keeps a proven root through player unmount, not contradictory evidence.
func (m *mediaObservation) observe(next mediaObservation) {
	if m.eligibleRoot() && next.attachment == "no_video" && next.source == "missing" {
		m.preservedRoot = true
		return
	}
	next.recheck, next.preservedRoot = m.recheck, m.preservedRoot
	*m = next
}

// mediaObservation records why a permalink survived without changing the
// decision made by the rendition validator.
func (t extractedTweet) mediaObservation(direct bool) mediaObservation {
	m := mediaObservation{source: "unknown", attachment: "unknown"}
	switch t.AttachmentKind {
	case "root", "no_video", "multiple", "context", "time", "wrapper", "foreign_status":
		m.attachment = t.AttachmentKind
	}
	switch t.SourceKind {
	case "missing", "ambiguous", "multiple", "object", "blob", "mismatch", "playlist", "cdn", "other":
		m.source = t.SourceKind
	}
	if direct {
		m.source = "direct"
	} else if t.VideoSrc != "" && m.source != "playlist" {
		m.source = "url_rejected"
	}
	return m
}

// finalizeMedia emits every new sighting, but only successful file upgrades
// for already-owned permalinks. Keep diagnostics even for ignored repeats.
func (stats *searchStats) finalizeMedia(videos []VideoRef, usable, reportMedia bool) []VideoRef {
	d := &twittercontract.MediaDiagnostics{Outcomes: make(map[string]int)}
	stats.diagnostics = d
	out := videos[:0]
	for i, m := range stats.media {
		if reportMedia && !discovery.ValidBrowserPermalink(videos[i].TweetURL) {
			// One malformed rendered link must not invalidate the entire scan.
			d.Outcomes[attachmentInvalidPermalink]++
			continue
		}
		reason := m.outcome
		switch {
		case (reason == attachmentMatched || reason == attachmentShared) && !usable:
			reason = attachmentInterrupted
		case reason != "":
		case m.source == "direct":
			reason = "direct"
		case m.attachment == "no_video":
			reason = "placeholder"
		case m.attachment != "root":
			reason = "ambiguous_root"
		default:
			reason = "unsupported_source"
		}
		d.Outcomes[reason]++
		if m.preservedRoot {
			d.PreservedRoots++
		}
		if m.recheck {
			d.Rechecked++
			if !usable || (reason != attachmentMatched && reason != attachmentShared && reason != "direct") {
				continue
			}
			d.Resolved++
		}
		v := videos[i]
		if reportMedia {
			if v.Media == nil || !usable {
				v.Media = &discovery.BrowserMedia{}
			}
			v.Media.Decision = reason
		}
		out = append(out, v)
	}
	return out
}

// emitTimelineAccounting keeps diagnostics when the caller disconnects. The browser summary
// is authoritative for this snapshot; client/history copies share ScanID and must not be added again.
func (s *Service) emitTimelineAccounting(c *searchEvidenceCollector, stats searchStats) {
	if s.auditEmit != nil {
		sources, attachments := make(map[string]int), make(map[string]int)
		for _, m := range stats.media {
			sources[m.source]++
			attachments[m.attachment]++
		}
		s.auditEmit(string(vocabulary.ActionTwitterTimelineMeasured), map[string]any{
			"module": vocabulary.ModuleInfraTwitter, "timeline": c.accounting.snapshot(),
			"media_sources": sources, "media_attachments": attachments,
			"media":            stats.diagnostics,
			"attachment_mp4s":  stats.attachmentMP4s,
			"playback_blocked": c.playbackBlocked.Load(),
			"playback_errors":  c.playbackErrors.Load(),
		})
	}
}
