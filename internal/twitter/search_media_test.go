// Browser media tests use synthetic DOM observations and no account or live feed.
package twitter

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/mxschmitt/playwright-go"
	"github.com/stretchr/testify/require"

	twittercontract "github.com/vedantadhobley/found-footy/internal/contract/twittersearch"
)

// TestRootBeforePlaceholder keeps real player evidence while failing closed
// if the same article later exposes a different ownership context.
func TestRootBeforePlaceholder(t *testing.T) {
	for _, tc := range []struct {
		kind    string
		matched int
	}{
		{"no_video", 1}, {"multiple", 0}, {"context", 0}, {"time", 0}, {"foreign_status", 0},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			b := newAttachmentBrowser(newAttachmentResponse())
			rows := b.page.Batches[0].Tweets
			rows[1].AttachmentKind, rows[1].SourceKind = tc.kind, "missing"
			b.page.Batches = []windowBatch{{Tweets: rows[:1]}, {Tweets: rows[1:]}, {}}
			out, n := b.search(t)
			require.Equal(t, tc.matched, n)
			require.Equal(t, tc.matched, out.Media.PreservedRoots)
			require.Equal(t, tc.matched, out.Media.Outcomes["matched"])
		})
	}
}

// TestRecheckAtSeenStop allows a file from the third known post, never a
// second permalink, a fourth post, or a change to the stop decision.
func TestRecheckAtSeenStop(t *testing.T) {
	for _, tc := range []struct {
		name, recheck string
		unfinished    bool
		want          int
	}{
		{"resolved", mediaTweet, false, 1}, {"still absent", mediaTweet, true, 0},
		{"different spelling", mediaPage, false, 0}, {"terminal", "", false, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newAttachmentResponse()
			b := newAttachmentBrowser(r)
			b.unfinished = tc.unfinished
			row := b.page.Batches[0].Tweets[0]
			first, second, later := row, row, row
			first.TweetURL = mediaTweet + "2"
			second.TweetURL = mediaTweet + "3"
			later.TweetURL = mediaTweet + "4"
			b.page.Batches[0].Tweets = []extractedTweet{first, second, row, later}
			s := guardedService(t, syntheticPermit(t), b, true)
			s.consecutiveSeenStop = 3
			raw, err := json.Marshal(SearchRequest{Query: "fixture", Window: &twittercontract.SearchWindow{EarliestTweetAt: time.Unix(1, 0), AllowSeenStop: true},
				ExcludeURLs: []string{first.TweetURL, second.TweetURL, row.TweetURL}, RecheckURLs: []string{tc.recheck}})
			require.NoError(t, err)
			mux := http.NewServeMux()
			s.RegisterHandlers(mux)
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/search", bytes.NewReader(raw)))
			require.Equal(t, http.StatusOK, w.Code)
			var result SearchResponse
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &result))
			require.Equal(t, stopConsecutiveSeen, result.StopReason)
			require.Equal(t, 3, result.TweetsParsed)
			require.Len(t, result.Videos, tc.want)
			require.Equal(t, tc.want, result.Media.Resolved)
			if tc.recheck == mediaTweet {
				require.Equal(t, 1, result.Media.Rechecked)
			} else {
				require.Zero(t, result.Media.Rechecked)
			}
			if tc.want == 1 {
				require.Equal(t, mediaMP4, result.Videos[0].VideoPageURL)
			}
		})
	}
}

const (
	mediaTweet = "https://x.com/example/status/1790000000000000001"
	mediaPage  = "https://x.com/i/status/1790000000000000001"
	mediaMP4   = "https://video.twimg.com/amplify_video/123/vid/avc1/1280x720/clip.mp4?tag=12"
)

// TestBrowserRenditionHydration preserves scroll accounting and first approved
// evidence. Only a result owned by this scan may gain a direct rendition.
func TestBrowserRenditionHydration(t *testing.T) {
	tweet := extractedTweet{TweetURL: mediaTweet, HasVideo: true, DurationSeconds: 30, SourceKind: "missing", AttachmentKind: "root"}
	ready := tweet
	ready.VideoSrc, ready.DurationSeconds = mediaMP4, 12.5
	changed := ready
	changed.VideoSrc += "3"
	changed.DurationSeconds = 18
	promoted := ready
	promoted.IsPromoted = true
	other := ready
	other.TweetURL = mediaPage
	signed := ready
	signed.VideoSrc += "&signature=private"
	for _, tc := range []struct {
		name    string
		rows    []extractedTweet
		want    string
		seconds float64
	}{
		{"late hydration", []extractedTweet{tweet, ready, changed}, mediaMP4, 12.5},
		{"different permalink", []extractedTweet{tweet, other}, mediaPage, 30},
		{"promoted", []extractedTweet{tweet, promoted}, mediaPage, 30},
		{"signed", []extractedTweet{tweet, signed}, mediaPage, 30},
		{"first direct wins", []extractedTweet{ready, changed}, mediaMP4, 12.5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			page := &windowPage{}
			for _, row := range tc.rows {
				page.Batches = append(page.Batches, windowBatch{Tweets: []extractedTweet{row}})
			}
			s := Service{maxScrolls: len(page.Batches), consecutiveSeenStop: 3}
			got, _, _, stats, err := s.scrollAndExtract(t.Context(), page, nil, nil, 3, nil, nil)
			require.NoError(t, err)
			require.Len(t, got, 1)
			require.Equal(t, mediaTweet, got[0].TweetURL)
			require.Equal(t, tc.want, got[0].VideoPageURL)
			require.Equal(t, tc.seconds, got[0].DurationSeconds)
			require.Equal(t, 1, stats.tweetsParsed)
			require.Equal(t, 1, stats.videoTweets)
			wantSource := "missing"
			if tc.want == mediaMP4 {
				wantSource = "direct"
			} else if tc.name == "signed" {
				wantSource = "url_rejected"
			}
			require.Equal(t, []mediaObservation{{source: wantSource, attachment: "root"}}, stats.media)
		})
	}
}

// TestFirefoxPublicRenditionDOM exercises the deployed JS, not a mock of its
// output. Use only the disposable offline image, with no cookie/profile mount.
func TestFirefoxPublicRenditionDOM(t *testing.T) {
	if testing.Short() || os.Getenv("FF089_DISPOSABLE_BROWSER") != "1" {
		t.Skip("requires the network-isolated Firefox image")
	}
	pw, err := playwright.Run()
	require.NoError(t, err)
	defer func() { require.NoError(t, pw.Stop()) }()
	browser, err := pw.Firefox.Launch(playwright.BrowserTypeLaunchOptions{Headless: playwright.Bool(true)})
	require.NoError(t, err)
	defer func() { require.NoError(t, browser.Close()) }()
	page, err := browser.NewPage()
	require.NoError(t, err)
	t.Run("completed timeline attachment", func(t *testing.T) {
		checkFirefoxTimeline(t, page)
	})
	const link = `<a href="` + mediaTweet + `"><time datetime="2026-12-19T00:00:00Z"></time></a>`
	const video = `<video preload="none" src="` + mediaMP4 + `"></video>`
	for _, tc := range []struct{ name, body, want, source, attachment string }{
		{"direct", link + video, mediaMP4, "direct", "root"},
		{"source", link + `<video preload="none"><source src="` + mediaMP4 + `"></video>`, mediaMP4, "direct", "root"},
		{"quoted video", link + `<div role="link">` + video + `</div>`, mediaPage, "cdn", "wrapper"},
		{"nested article", link + `<article>` + video + `</article>`, mediaPage, "cdn", "context"},
		{"multiple", link + video + video, mediaPage, "ambiguous", "multiple"},
		{"no root time", `<a href="` + mediaTweet + `"></a>` + video, mediaPage, "cdn", "time"},
		{"another status", link + `<a href="` + mediaTweet + `2"></a>` + video, mediaPage, "cdn", "foreign_status"},
		{"repost", link + `<div data-testid="socialContext"></div>` + video, mediaPage, "cdn", "context"},
		{"blob", link + `<video src="blob:https://x.com/opaque"></video>`, mediaPage, "blob", "root"},
		{"signature", link + `<video src="` + mediaMP4 + `&amp;signature=private"></video>`, mediaPage, "url_rejected", "root"},
		{"poster", link + `<video poster="` + mediaMP4 + `"></video>`, mediaPage, "missing", "root"},
		{"placeholder", link + `<div data-testid="videoPlayer"></div>`, mediaPage, "missing", "no_video"},
		{"playlist", link + `<video preload="none" src="https://video.twimg.com/sample.m3u8"></video>`, mediaPage, "playlist", "root"},
		{"quoted blob", link + `<div role="link"><video src="blob:https://x.com/opaque"></video></div>`, mediaPage, "blob", "wrapper"},
		{"multiple sources", link + `<video><source src="a"><source src="b"></video>`, mediaPage, "multiple", "root"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			html := `<meta http-equiv="Content-Security-Policy" content="default-src 'none'"><article data-testid="tweet">` + tc.body + `</article>`
			require.NoError(t, page.SetContent(html))
			s := Service{maxScrolls: 1, consecutiveSeenStop: 3}
			window := &twittercontract.SearchWindow{EarliestTweetAt: windowAnchor()}
			got, _, _, stats, err := s.scrollAndExtract(t.Context(), page, nil, nil, 0, window, nil)
			require.NoError(t, err)
			require.Len(t, got, 1)
			require.Equal(t, tc.want, got[0].VideoPageURL)
			require.Equal(t, []mediaObservation{{source: tc.source, attachment: tc.attachment}}, stats.media)
		})
	}
}

// checkFirefoxTimeline exercises real driver response handles. Every request
// is fulfilled locally or aborted; the test image must also have no network.
func checkFirefoxTimeline(t *testing.T, page playwright.Page) {
	t.Helper()
	c := searchEvidenceCollector{attachments: &timelineAttachments{}, accounting: newTimelineAccounting()}
	const start = "https://x.com/search"
	require.NoError(t, page.Route("**/*", func(route playwright.Route) {
		switch route.Request().URL() {
		case start:
			_ = route.Fulfill(playwright.RouteFulfillOptions{
				ContentType: playwright.String("text/html"), Body: "<html><body></body></html>",
			})
		case accountingTimelineURL:
			_ = route.Fulfill(playwright.RouteFulfillOptions{
				ContentType: playwright.String("application/json"), Body: attachmentJSON(),
			})
		default:
			_ = route.Abort()
		}
	}))
	// Install the actual page rule last, ahead of the offline catch-all.
	require.NoError(t, c.prepareSearch(page))
	_, err := page.Goto(start)
	require.NoError(t, err)
	_, err = page.Evaluate(`async url => {
		await Promise.all([url, "https://video.twimg.com/v/seg/1.m4s?tag=2"].map(
			u => fetch(u, {mode:"no-cors"}).catch(() => null)));
	}`, mediaMP4)
	require.NoError(t, err)
	require.Eventually(t, func() bool { return c.playbackBlocked.Load() == 2 }, time.Second, time.Millisecond)
	require.Zero(t, c.playbackErrors.Load())
	require.False(t, c.upstreamFailed())
	_, err = page.ExpectRequestFinished(func() error {
		_, fetchErr := page.Evaluate(`url => fetch(url).then(r => r.ok)`, accountingTimelineURL)
		return fetchErr
	}, playwright.PageExpectRequestFinishedOptions{
		Predicate: func(r playwright.Request) bool { return r.URL() == accountingTimelineURL },
		Timeout:   playwright.Float(3000),
	})
	require.NoError(t, err)
	require.Equal(t, 1, c.accounting.snapshot().Requests)
	videos := []VideoRef{{TweetURL: mediaTweet, VideoPageURL: mediaPage}}
	matches := c.matchAttachments(t.Context(), videos, []mediaObservation{{attachment: "root", source: "blob"}})
	require.Equal(t, 1, matches.apply(videos))
	require.Equal(t, mediaMP4, videos[0].VideoPageURL)
	require.Equal(t, 12.5, videos[0].DurationSeconds)
}

// TestBrowserMediaAccounting keeps page-controlled strings out of diagnostic keys.
func TestBrowserMediaAccounting(t *testing.T) {
	untrusted := extractedTweet{AttachmentKind: mediaTweet, SourceKind: mediaMP4}
	blob := extractedTweet{AttachmentKind: "wrapper", SourceKind: "blob"}
	stats := searchStats{media: []mediaObservation{untrusted.mediaObservation(false), blob.mediaObservation(false), blob.mediaObservation(false)}}
	var summary map[string]any
	s := Service{auditEmit: func(_ string, fields map[string]any) { summary = fields }}
	s.emitTimelineAccounting(&searchEvidenceCollector{accounting: newTimelineAccounting()}, stats)
	require.Equal(t, map[string]int{"unknown": 1, "blob": 2}, summary["media_sources"])
	require.Equal(t, map[string]int{"unknown": 1, "wrapper": 2}, summary["media_attachments"])
}
