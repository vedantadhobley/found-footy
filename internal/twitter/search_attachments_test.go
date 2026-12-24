// Synthetic delivery of browser timeline events through the guarded handler.
package twitter

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/mxschmitt/playwright-go"
	"github.com/stretchr/testify/require"
)

const attachmentID = "1790000000000000001"

// attachmentJSON includes tempting untrusted variants, an unrelated post
// and arbitrary payload content that must not enter any response or log.
func attachmentJSON() string {
	return fmt.Sprintf(`{"data":{"search_by_raw_query":{"search_timeline":{"timeline":{"instructions":[{"entries":[
 {"entryId":"tweet-1790000000000000002","content":{}},
 {"entryId":"tweet-%[1]s","content":{"itemContent":{"tweet_results":{"result":{
 "__typename":"Tweet","rest_id":"%[1]s","legacy":{"id_str":"%[1]s","full_text":"private-payload",
 "extended_entities":{"media":[{"type":"video","source_status_id_str":"%[1]s",
 "video_info":{"duration_millis":12500,"variants":[
 {"content_type":"video/mp4","bitrate":50,"url":"%[2]s3"},
 {"content_type":"video/mp4","bitrate":300,"url":"%[2]s&signature=private"},
 {"content_type":"application/x-mpegURL","bitrate":400,"url":"%[2]s4"},
 {"content_type":"video/mp4","bitrate":200,"url":"%[2]s"}
 ]}}]}}}}}}}] }]}}}}}`, attachmentID, mediaMP4)
}

// attachmentResponse simulates reading an existing completed response, not a request.
type attachmentResponse struct {
	accountingResponse
	payload string
	frame   playwright.Frame
	reads   int
	readErr error
	onRead  func()
}

// Frame keeps embedded responses separate from the main search document.
func (r *attachmentResponse) Frame() playwright.Frame { return r.frame }

// Body hands over a fresh byte slice, as Playwright does.
func (r *attachmentResponse) Body() ([]byte, error) {
	r.reads++
	if r.onRead != nil {
		r.onRead()
	}
	return []byte(r.payload), r.readErr
}

// newAttachmentResponse creates distinct request identities even with matching URLs.
func newAttachmentResponse() *attachmentResponse {
	return &attachmentResponse{accountingResponse: accountingResponse{
		request: &accountingRequest{url: accountingTimelineURL}, status: http.StatusOK,
		headers: map[string]string{"content-type": "application/json; charset=utf-8", "x-rate-limit-remaining": "40"},
	}, payload: attachmentJSON(), frame: &redirectFrame{}}
}

// attachmentBrowser sends only synthetic page callbacks, never using an account.
type attachmentBrowser struct {
	fakeBrowser
	page       *interruptedPage
	responses  []*attachmentResponse
	unfinished bool
}

// Navigate preserves listener order and emulates Playwright's completion signal.
func (b *attachmentBrowser) Navigate(_ context.Context, _ string, _ time.Duration, observe func(playwright.Page) error) (playwright.Page, error) {
	if err := observe(b.page); err != nil {
		return nil, err
	}
	for _, r := range b.responses {
		b.page.observers.request(r.request)
		b.page.observers.response(r)
		if !b.unfinished {
			b.page.observers.finished(r.request)
		}
	}
	return b.page, nil
}

// newAttachmentBrowser starts from one rendered root player with no public DOM URL.
func newAttachmentBrowser(r *attachmentResponse) *attachmentBrowser {
	row := extractedTweet{TweetURL: mediaTweet, HasVideo: true, AttachmentKind: "root", SourceKind: "blob", DurationSeconds: 45}
	batches := append(windowFeed(time.Minute, row, row).Batches, windowBatch{})
	p := &interruptedPage{windowHTTPPage: windowHTTPPage{windowPage: windowPage{Batches: batches}}}
	return &attachmentBrowser{page: p, responses: []*attachmentResponse{r}}
}

// search checks that body content and sensitive URL data cannot escape via HTTP or audit.
func (b *attachmentBrowser) search(t *testing.T) (SearchResponse, int) {
	t.Helper()
	s := guardedService(t, syntheticPermit(t), b, true)
	var audit strings.Builder
	upgrades := -1
	s.auditEmit = func(_ string, fields map[string]any) {
		if n, ok := fields["attachment_mp4s"].(int); ok {
			upgrades = n
		}
		require.NoError(t, json.NewEncoder(&audit).Encode(fields))
	}
	w := guardedPOST(s, "/search")
	require.Equal(t, http.StatusOK, w.Code)
	for _, private := range []string{"private-payload", "signature=private", "private-cursor"} {
		require.NotContains(t, w.Body.String(), private)
		require.NotContains(t, audit.String(), private)
	}
	require.NotContains(t, audit.String(), mediaMP4)
	var out SearchResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &out))
	require.True(t, b.page.closed)
	require.Len(t, out.Videos, 1)
	require.Equal(t, mediaTweet, out.Videos[0].TweetURL)
	return out, upgrades
}

// TestBrowserTimelineAttachment pins one same-scan upgrade without changing search accounting.
func TestBrowserTimelineAttachment(t *testing.T) {
	r := newAttachmentResponse()
	result, n := newAttachmentBrowser(r).search(t)
	require.Equal(t, 1, n)
	require.Equal(t, 1, r.reads)
	require.Equal(t, 1, result.TweetsParsed)
	require.Equal(t, 1, result.Evidence.Timeline.Requests)
	require.Equal(t, mediaMP4, result.Videos[0].VideoPageURL)
	require.Equal(t, 12.5, result.Videos[0].DurationSeconds)
}

// TestBrowserTimelineAttachmentFallback protects against unsafe ownership and partial evidence.
func TestBrowserTimelineAttachmentFallback(t *testing.T) {
	for _, tc := range []struct{ name, old, new string }{
		{"foreign entry", "tweet-" + attachmentID, "tweet-1790000000000000003"},
		{"foreign post", `"rest_id":"` + attachmentID, `"rest_id":"1790000000000000003`},
		{"legacy mismatch", `"id_str":"` + attachmentID, `"id_str":"1790000000000000003`},
		{"other owner", `"source_status_id_str":"` + attachmentID, `"source_status_id_str":"1790000000000000003`},
		{"numeric owner", `"video_info"`, `"source_status_id":1790000000000000003,"video_info"`},
		{"promoted", `"tweet_results"`, `"promotedMetadata":{},"tweet_results"`},
		{"repost", `"extended_entities"`, `"retweeted_status_result":{},"extended_entities"`},
		{"quoted", `"legacy"`, `"quoted_status_result":{},"legacy"`},
		{"gif", `"type":"video"`, `"type":"animated_gif"`},
		{"multiple", `"media":[`, `"media":[{},`},
		{"unavailable", `"Tweet"`, `"TweetUnavailable"`},
		{"bad duration", "12500", "-1"},
		{"semantic error", `"data"`, `"errors":[{}],"data"`},
		{"malformed", `"data"`, `}`},
		{"unsupported", "https://video.twimg.com/", "https://example.com/"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newAttachmentResponse()
			r.payload = strings.ReplaceAll(r.payload, tc.old, tc.new)
			require.NotEqual(t, attachmentJSON(), r.payload)
			out, n := newAttachmentBrowser(r).search(t)
			require.Zero(t, n)
			require.Equal(t, "success", out.Status)
			require.Equal(t, mediaPage, out.Videos[0].VideoPageURL)
			require.Equal(t, 45.0, out.Videos[0].DurationSeconds)
		})
	}
}
