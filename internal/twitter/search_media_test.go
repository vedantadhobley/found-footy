// Browser media tests use synthetic DOM observations and no account or live feed.
package twitter

import (
	"os"
	"testing"

	"github.com/mxschmitt/playwright-go"
	"github.com/stretchr/testify/require"

	twittercontract "github.com/vedantadhobley/found-footy/internal/contract/twittersearch"
)

const (
	mediaTweet = "https://x.com/example/status/1790000000000000001"
	mediaPage  = "https://x.com/i/status/1790000000000000001"
	mediaMP4   = "https://video.twimg.com/amplify_video/123/vid/avc1/1280x720/clip.mp4?tag=12"
)

// TestBrowserRenditionHydration preserves scroll accounting and first approved
// evidence. Only a result owned by this scan may gain a direct rendition.
func TestBrowserRenditionHydration(t *testing.T) {
	tweet := extractedTweet{TweetURL: mediaTweet, HasVideo: true, DurationSeconds: 30}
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
			got, _, _, stats, err := s.scrollAndExtract(t.Context(), page, nil, 3, nil, nil)
			require.NoError(t, err)
			require.Len(t, got, 1)
			require.Equal(t, mediaTweet, got[0].TweetURL)
			require.Equal(t, tc.want, got[0].VideoPageURL)
			require.Equal(t, tc.seconds, got[0].DurationSeconds)
			require.Equal(t, searchStats{tweetsParsed: 1, videoTweets: 1}, stats)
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
	const link = `<a href="` + mediaTweet + `"><time datetime="2026-12-19T00:00:00Z"></time></a>`
	const video = `<video preload="none" src="` + mediaMP4 + `"></video>`
	for _, tc := range []struct{ name, body, want string }{
		{"direct", link + video, mediaMP4},
		{"source", link + `<video preload="none"><source src="` + mediaMP4 + `"></video>`, mediaMP4},
		{"quoted video", link + `<div role="link">` + video + `</div>`, mediaPage},
		{"nested article", link + `<article>` + video + `</article>`, mediaPage},
		{"multiple", link + video + video, mediaPage},
		{"no root time", `<a href="` + mediaTweet + `"></a>` + video, mediaPage},
		{"another status", link + `<a href="` + mediaTweet + `2"></a>` + video, mediaPage},
		{"repost", link + `<div data-testid="socialContext"></div>` + video, mediaPage},
		{"blob", link + `<video src="blob:https://x.com/opaque"></video>`, mediaPage},
		{"signature", link + `<video src="` + mediaMP4 + `&amp;signature=private"></video>`, mediaPage},
		{"poster", link + `<video poster="` + mediaMP4 + `"></video>`, mediaPage},
	} {
		t.Run(tc.name, func(t *testing.T) {
			html := `<meta http-equiv="Content-Security-Policy" content="default-src 'none'"><article data-testid="tweet">` + tc.body + `</article>`
			require.NoError(t, page.SetContent(html))
			s := Service{maxScrolls: 1, consecutiveSeenStop: 3}
			window := &twittercontract.SearchWindow{EarliestTweetAt: windowAnchor()}
			got, _, _, _, err := s.scrollAndExtract(t.Context(), page, nil, 0, window, nil)
			require.NoError(t, err)
			require.Len(t, got, 1)
			require.Equal(t, tc.want, got[0].VideoPageURL)
		})
	}
}
