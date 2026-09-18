// Scroll regressions distinguish initially incomplete articles from handled video candidates.
package twitter

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	twittercontract "github.com/vedantadhobley/found-footy/internal/contract/twittersearch"
)

// TestSearchHydrationRecoversWithoutDuplicateHandling exercises both fixed and legacy callers.
func TestSearchHydrationRecoversWithoutDuplicateHandling(t *testing.T) {
	video := func(id int) extractedTweet { return windowTweet(id, 0) }
	incomplete := video(1)
	incomplete.HasVideo = false
	old := windowTweet(99, -4*time.Minute)
	old.HasVideo = false
	unclocked := incomplete
	unclocked.Datetime = ""
	older := incomplete
	older.Datetime = old.Datetime
	ad := old
	ad.TweetURL, ad.IsPromoted = windowURL(1), true
	hydratedAd := ad
	hydratedAd.HasVideo = true
	truncated := incomplete
	truncated.TweetURL = "https://x.com/user/status/123"
	hydratedTruncated := truncated
	hydratedTruncated.HasVideo = true

	for _, tc := range []struct {
		name           string
		batches        [][]extractedTweet
		excluded       []int
		want           []int
		stop           string
		parsed, videos int
	}{
		{"later_video", [][]extractedTweet{{incomplete, video(2)}, {video(1), video(1), video(2), old}}, nil, []int{2, 1}, stopAge, 3, 2},
		{"same_batch_update", [][]extractedTweet{{incomplete, video(1), video(1), old}}, nil, []int{1}, stopAge, 2, 1},
		{"known_only_once", [][]extractedTweet{{incomplete}, {video(1), video(1), video(1), video(2), old}}, []int{1}, []int{2}, stopAge, 3, 2},
		{"three_distinct_known", [][]extractedTweet{{incomplete, video(2)}, {video(1), video(1), video(2), video(3), video(4)}}, []int{1, 2, 3}, nil, stopConsecutiveSeen, 3, 3},
		{"hydrated_new_resets_streak", [][]extractedTweet{{video(2), video(3), incomplete}, {video(2), video(3), video(1), video(4), video(5), old}}, []int{2, 3, 4, 5}, []int{1}, stopAge, 6, 5},
		{"unresolved_stays_bounded", [][]extractedTweet{{incomplete, incomplete}, {incomplete, incomplete}}, nil, nil, stopMaxScrolls, 1, 0},
		{"promoted_stays_filtered", [][]extractedTweet{{ad}, {hydratedAd, video(2), old}}, nil, []int{2}, stopAge, 3, 2},
		{"later_time_still_stops_before_video_filter", [][]extractedTweet{{unclocked}, {older, video(2)}}, nil, nil, stopAge, 1, 0},
		{"truncated_id_stays_filtered", [][]extractedTweet{{truncated}, {hydratedTruncated, old}}, nil, nil, stopAge, 2, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, mode := range []string{"fixed", "legacy"} {
				t.Run(mode, func(t *testing.T) {
					var batches []windowBatch
					for _, tweets := range tc.batches {
						batches = append(batches, windowBatch{At: windowAnchor().Add(time.Minute), Tweets: tweets})
					}
					page := &windowPage{Batches: batches, KeepTimestamps: mode == "fixed"}
					var window *twittercontract.SearchWindow
					if mode == "fixed" {
						window = &twittercontract.SearchWindow{EarliestTweetAt: windowAnchor().Add(-3 * time.Minute), AllowSeenStop: true}
					}
					var excluded []string
					for _, id := range tc.excluded {
						excluded = append(excluded, windowURL(id))
					}
					service := &Service{maxScrolls: len(batches), consecutiveSeenStop: 3}
					videos, stop, scrolls, stats, err := service.scrollAndExtract(context.Background(), page, normalizeExcludeIDs(excluded), 3, window)
					require.NoError(t, err)
					require.Equal(t, tc.stop, stop)
					require.LessOrEqual(t, scrolls, len(batches))
					require.Equal(t, tc.parsed, stats.tweetsParsed)
					require.Equal(t, tc.videos, stats.videoTweets)
					var got, want []string
					for _, v := range videos {
						got = append(got, v.TweetURL)
					}
					for _, id := range tc.want {
						want = append(want, windowURL(id))
					}
					require.Equal(t, want, got)
				})
			}
		})
	}
}
