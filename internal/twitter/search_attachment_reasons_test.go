// Verify bounded diagnostics for optional attachment matching without live requests.
package twitter

import (
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestAttachmentOutcomes checks the final decision, never raw input or an
// intermediate variant. An unrelated root and a DOM-only row must stay separate.
func TestAttachmentOutcomes(t *testing.T) {
	for _, tc := range []struct{ want, old, replacement string }{
		{"matched", "", ""},
		{"no_entry", "tweet-" + attachmentID, "tweet-1790000000000000003"},
		{"post_mismatch", `"id_str":"` + attachmentID, `"id_str":"1790000000000000003`},
		{"unsupported_post", `"Tweet"`, `"TweetUnavailable"`},
		{"promoted", `"tweet_results"`, `"promotedMetadata":{},"tweet_results"`},
		{"quote", `"legacy"`, `"quoted_status_result":{},"legacy"`},
		{"repost", `"extended_entities"`, `"retweeted_status_result":{},"extended_entities"`},
		{"no_media", `"extended_entities"`, `"unknown"`},
		{"multiple_media", `"media":[`, `"media":[{},`},
		{"not_video", `"type":"video"`, `"type":"animated_gif"`},
		{"foreign_owner", `"video_info"`, `"source_status_id":1790000000000000003,"video_info"`},
		{"invalid_duration", "12500", "-1"},
		{"no_mp4", "video/mp4", "video/other"},
		{"unsupported_url", "https://video.twimg.com/", "https://example.com/"},
	} {
		t.Run(tc.want, func(t *testing.T) {
			r := newAttachmentResponse()
			if tc.old != "" {
				r.payload = strings.ReplaceAll(r.payload, tc.old, tc.replacement)
				require.NotEqual(t, attachmentJSON(), r.payload)
			}
			c := searchEvidenceCollector{attachments: &timelineAttachments{pages: []attachmentPage{{response: r, finished: true}}}}
			other := "https://x.com/i/status/1790000000000000004"
			videos := []VideoRef{
				{TweetURL: mediaTweet, VideoPageURL: mediaPage},
				{TweetURL: other, VideoPageURL: other},
				{TweetURL: mediaTweet, VideoPageURL: mediaMP4},
			}
			media := []mediaObservation{
				{attachment: "root", source: "blob"},
				{attachment: "root", source: "object"},
				{attachment: "root", source: "direct"},
			}
			matches := c.matchAttachments(t.Context(), videos, media)
			require.Equal(t, tc.want, media[0].outcome)
			require.Equal(t, "no_entry", media[1].outcome)
			require.Empty(t, media[2].outcome)
			if tc.want == "matched" {
				require.Equal(t, 1, matches.apply(videos))
				require.Equal(t, mediaMP4, videos[0].VideoPageURL)
			} else {
				require.Zero(t, matches.apply(videos))
				require.Equal(t, mediaPage, videos[0].VideoPageURL)
			}
			require.Equal(t, other, videos[1].VideoPageURL)
			require.Equal(t, mediaMP4, videos[2].VideoPageURL)
		})
	}
}

// TestAttachmentSkippedReads distinguishes ineligible evidence from a page
// whose contents were inspected and lacked the requested post.
func TestAttachmentSkippedReads(t *testing.T) {
	for _, want := range []string{"no_completed_page", "page_limit", "interrupted", "invalid_permalink"} {
		t.Run(want, func(t *testing.T) {
			r := newAttachmentResponse()
			c := searchEvidenceCollector{attachments: &timelineAttachments{
				pages:    []attachmentPage{{response: r, finished: want != "no_completed_page"}},
				overflow: want == "page_limit",
			}}
			c.stopped = func() bool { return want == "interrupted" }
			videos := []VideoRef{{TweetURL: mediaTweet, VideoPageURL: mediaPage}}
			if want == "invalid_permalink" {
				videos[0].VideoPageURL = "private-payload"
			}
			media := []mediaObservation{{attachment: "root", source: "missing"}}
			require.Empty(t, c.matchAttachments(t.Context(), videos, media))
			require.Equal(t, want, media[0].outcome)
			require.Zero(t, r.reads)
		})
	}
}

// TestAttachmentScanFailures checks that invalidating a complete scan cannot
// leave a misleading successful match or leak a driver error into its counters.
func TestAttachmentScanFailures(t *testing.T) {
	for _, tc := range []struct {
		want  string
		setup func(*attachmentResponse)
	}{
		{"duplicate", func(_ *attachmentResponse) {}},
		{"read_error", func(r *attachmentResponse) { r.readErr = errors.New("private-payload") }},
		{"invalid_length", func(r *attachmentResponse) { r.headers["content-length"] = "private-payload" }},
		{"oversize", func(r *attachmentResponse) { r.headers["content-length"] = "4194305" }},
		{"decode_error", func(r *attachmentResponse) { r.payload = "private-payload" }},
		{"response_errors", func(r *attachmentResponse) { r.payload = `{"errors":["private-payload"]}` }},
		{"missing_instructions", func(r *attachmentResponse) { r.payload = `{"data":{}}` }},
	} {
		t.Run(tc.want, func(t *testing.T) {
			first, second := newAttachmentResponse(), newAttachmentResponse()
			tc.setup(second)
			c := searchEvidenceCollector{attachments: &timelineAttachments{pages: []attachmentPage{
				{response: first, finished: true}, {response: second, finished: true},
			}}}
			videos := []VideoRef{{TweetURL: mediaTweet, VideoPageURL: mediaPage}}
			media := []mediaObservation{{attachment: "root", source: "blob"}}
			matches := c.matchAttachments(t.Context(), videos, media)
			require.Equal(t, 1, first.reads)
			require.Equal(t, tc.want, media[0].outcome)
			require.Zero(t, matches.apply(videos))
			require.Equal(t, mediaPage, videos[0].VideoPageURL)
		})
	}
}
