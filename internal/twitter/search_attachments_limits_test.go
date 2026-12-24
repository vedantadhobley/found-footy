// Regression checks for the boundaries between extraction, failure and accounting.
package twitter

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestTimelineAttachmentStop preserves partial results but never enriches a failed scan.
func TestTimelineAttachmentStop(t *testing.T) {
	for _, tc := range []struct {
		name                   string
		status                 int
		quota, transport, late bool
	}{
		{"401", 401, false, false, false},
		{"403", 403, false, false, false},
		{"429", 429, false, false, false},
		{"503", 503, false, false, false},
		{"transport", 0, false, true, false},
		{"quota", 0, true, false, false},
		{"late refusal", 429, false, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newAttachmentResponse()
			b := newAttachmentBrowser(r)
			switch {
			case tc.late:
				r.onRead = func() { b.page.respond(tc.status) }
			case tc.quota:
				b.page.exhaustOnScroll = true
			case tc.transport:
				b.page.transportFailure = true
			default:
				b.page.statuses = []int{tc.status}
			}
			result, n := b.search(t)
			require.Zero(t, n)
			require.Equal(t, tc.late, r.reads > 0)
			require.Equal(t, "unavailable", result.Status)
			require.Equal(t, mediaPage, result.Videos[0].VideoPageURL)
			require.Equal(t, tc.quota || tc.status == 401 || tc.status == 403 || tc.status == 429, result.Evidence.AccountStopped)
		})
	}
}

// TestTimelineAttachmentReadBounds proves that optional reads do not turn into
// retries, extra candidates or failed scans on unsupported browser responses.
func TestTimelineAttachmentReadBounds(t *testing.T) {
	for _, tc := range []struct {
		name  string
		setup func(*attachmentBrowser, *attachmentResponse)
		reads int
	}{
		{"unfinished", func(b *attachmentBrowser, _ *attachmentResponse) { b.unfinished = true }, 0},
		{"no frame", func(_ *attachmentBrowser, r *attachmentResponse) { r.frame = nil }, 0},
		{"embedded", func(_ *attachmentBrowser, r *attachmentResponse) { r.frame = &redirectFrame{parent: &redirectFrame{}} }, 0},
		{"non json", func(_ *attachmentBrowser, r *attachmentResponse) { r.headers["content-type"] = "text/html" }, 0},
		{"other host", func(_ *attachmentBrowser, r *attachmentResponse) {
			r.request.url = "https://example.com/i/api/graphql/test/SearchTimeline"
		}, 0},
		{"large declaration", func(_ *attachmentBrowser, r *attachmentResponse) { r.headers["content-length"] = "4194305" }, 0},
		{"large body", func(_ *attachmentBrowser, r *attachmentResponse) {
			r.payload += strings.Repeat(" ", maxAttachmentPageBytes)
		}, 1},
		{"missing body", func(_ *attachmentBrowser, r *attachmentResponse) { r.readErr = errors.New("private-payload") }, 1},
		{"duplicate", func(b *attachmentBrowser, _ *attachmentResponse) {
			b.responses = append(b.responses, newAttachmentResponse())
		}, 1},
		{"conflicting duplicate", func(b *attachmentBrowser, _ *attachmentResponse) {
			conflict := newAttachmentResponse()
			conflict.payload = strings.ReplaceAll(conflict.payload, mediaMP4, mediaMP4+"5")
			b.responses = append(b.responses, conflict)
		}, 1},
		{"excess pages", func(b *attachmentBrowser, _ *attachmentResponse) {
			for range maxAttachmentPages {
				b.responses = append(b.responses, newAttachmentResponse())
			}
		}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newAttachmentResponse()
			b := newAttachmentBrowser(r)
			tc.setup(b, r)
			result, n := b.search(t)
			require.Equal(t, tc.reads, r.reads)
			require.Zero(t, n)
			require.Equal(t, "success", result.Status)
			require.Equal(t, mediaPage, result.Videos[0].VideoPageURL)
		})
	}
}

// TestTimelineAttachmentDOMPrecedence requires explicit root ownership and never
// rewrites a previously validated DOM source, even with a higher bitrate.
func TestTimelineAttachmentDOMPrecedence(t *testing.T) {
	for _, tc := range []struct{ name, attachment, source, src string }{
		{"multiple", "multiple", "ambiguous", ""},
		{"quote", "wrapper", "blob", ""},
		{"placeholder", "no_video", "missing", ""},
		{"signed source", "root", "cdn", mediaMP4 + "&signature=private"},
		{"direct source", "root", "cdn", mediaMP4 + "8"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newAttachmentResponse()
			b := newAttachmentBrowser(r)
			for i := range b.page.Batches[0].Tweets {
				row := &b.page.Batches[0].Tweets[i]
				row.AttachmentKind, row.SourceKind, row.VideoSrc = tc.attachment, tc.source, tc.src
			}
			result, n := b.search(t)
			require.Zero(t, r.reads)
			require.Zero(t, n)
			want := mediaPage
			if tc.name == "direct source" {
				want = tc.src
			}
			require.Equal(t, want, result.Videos[0].VideoPageURL)
		})
	}
}

// TestTimelineAttachmentCancellation prevents even local driver reads after cancellation.
func TestTimelineAttachmentCancellation(t *testing.T) {
	r := newAttachmentResponse()
	c := searchEvidenceCollector{attachments: &timelineAttachments{}}
	p := &accountingPage{}
	c.observe(p)
	p.response(r)
	p.finished(r.request)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	matches := c.matchAttachments(ctx, []VideoRef{{TweetURL: mediaTweet, VideoPageURL: mediaPage}}, []mediaObservation{{attachment: "root", source: "blob"}})
	require.Empty(t, matches)
	require.Zero(t, r.reads)
}

// TestTimelineAttachmentMissingDuration does not invent a duration from a DOM label.
func TestTimelineAttachmentMissingDuration(t *testing.T) {
	r := newAttachmentResponse()
	r.payload = strings.ReplaceAll(r.payload, `"duration_millis":12500,`, "")
	result, n := newAttachmentBrowser(r).search(t)
	require.Equal(t, 1, n)
	require.Equal(t, mediaMP4, result.Videos[0].VideoPageURL)
	require.Zero(t, result.Videos[0].DurationSeconds)
}
