// The search-page memory boundary must not become a general request filter.
package twitter

import (
	"errors"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestPlaybackFile limits interception to playback file paths on the exact CDN.
func TestPlaybackFile(t *testing.T) {
	for _, raw := range []string{
		mediaMP4, "https://video.twimg.com/a/segment.M4S?tag=4",
		"https://video.twimg.com/a/init.mp4", "https://video.twimg.com/a/audio.aac",
		"https://video.twimg.com/clip.webm", "https://video.twimg.com/clip.ts",
	} {
		require.True(t, playbackFile.MatchString(raw), raw)
	}
	for _, raw := range []string{
		accountingTimelineURL, mediaTweet, "https://x.com/home", "https://pbs.twimg.com/clip.mp4",
		"https://video.twimg.com/a.jpeg?name=test.mp4", "https://video.twimg.com/v.m3u8",
		"https://video.twimg.com/manifest.mpd", "https://video.twimg.com/a.ts/index.json",
		"https://video.twimg.com.example.org/v.mp4", "https://video.twimg.com@example.org/v.mp4",
	} {
		require.False(t, playbackFile.MatchString(raw), raw)
	}
}

// TestSearchPlaybackSetupError must not turn failed setup into an empty feed or leak driver details.
func TestSearchPlaybackSetupError(t *testing.T) {
	r := newAttachmentResponse()
	b := newAttachmentBrowser(r)
	b.page.routeErr = errors.New("private driver payload")
	s := guardedService(t, syntheticPermit(t), b, true)
	w := guardedPOST(s, "/search")
	require.Equal(t, http.StatusBadGateway, w.Code)
	require.Contains(t, w.Body.String(), "navigation_failed")
	require.NotContains(t, w.Body.String(), "private driver payload")
	require.False(t, s.accountStopped())
	require.Zero(t, r.reads)
}
