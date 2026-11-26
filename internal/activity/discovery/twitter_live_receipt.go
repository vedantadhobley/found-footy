// Live receipts retain boundary witnesses and raw returned-item counts before candidate filtering.
package discovery

import (
	"fmt"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	discoverycontract "github.com/vedantadhobley/found-footy/internal/contract/discovery"
	"github.com/vedantadhobley/found-footy/internal/infra/twitterapi"
)

// twitterLiveTweetTextLimit bounds each optional text field so a full receipt remains a safe Temporal payload.
const twitterLiveTweetTextLimit = 1024

// twitterLiveReceipt reuses canonical evidence validation but never uses old/known-post retrieval shortcuts.
func twitterLiveReceipt(page twitterapi.Page, state discoverycontract.TwitterLiveSearchState, eventID uuid.UUID, fixtureID int64, now time.Time) (*discoverycontract.TwitterLivePageReceipt, error) {
	window := state.ActiveWindow()
	if window == nil {
		return nil, fmt.Errorf("twitter live-search receipt has no active window")
	}
	rawCount := page.RawReturnedCount
	if rawCount == 0 && len(page.Tweets) > 0 {
		// Existing in-process test sources predate the adapter's explicit raw count.
		rawCount = len(page.Tweets)
	}
	if rawCount < len(page.Tweets) || rawCount > 100 {
		return nil, fmt.Errorf("invalid Twitter live-search returned-item count")
	}
	floor := window.Lower
	if state.EarliestTweetAt.After(floor) {
		floor = state.EarliestTweetAt
	}
	legacy, err := twitterAPIReceipt(page, discoverycontract.TwitterAPISearchState{
		Query: window.Query, EarliestTweetAt: floor, CompletedAttempts: window.Ordinal - 1,
		Cursor: window.Cursor,
	}, eventID, fixtureID, now)
	if err != nil {
		return nil, err
	}
	if page.HasNextPage {
		digest := discoverycontract.TwitterLiveCursorHash(page.NextCursor)
		for _, previous := range window.SeenCursorHashes {
			if previous == digest {
				return nil, fmt.Errorf("invalid Twitter live-search receipt cursor loop")
			}
		}
	}
	legacy.ReachedFloor = false
	receipt := &discoverycontract.TwitterLivePageReceipt{
		WindowOrdinal: window.Ordinal, Page: *legacy, RawReturnedCount: rawCount, BoundsValid: true,
	}
	eligible := make(map[string]bool, len(page.Tweets))
	for _, tweet := range page.Tweets {
		receipt.Witnesses = append(receipt.Witnesses, discoverycontract.TwitterLiveTweetWitness{ID: tweet.ID, CreatedAt: tweet.CreatedAt})
		inside := !tweet.CreatedAt.Before(window.Lower) && tweet.CreatedAt.Before(window.Upper)
		if !inside {
			receipt.BoundsValid = false
		}
		if inside && !tweet.CreatedAt.Before(state.EarliestTweetAt) {
			eligible[tweet.ID] = true
		}
	}
	receipt.Page.Candidates = nil
	for _, candidate := range legacy.Candidates {
		if eligible[discoverycontract.TwitterTweetID(candidate.TweetURL)] {
			candidate.TweetText = twitterLiveText(candidate.TweetText)
			receipt.Page.Candidates = append(receipt.Page.Candidates, candidate)
		}
	}
	return receipt, nil
}

// twitterLiveText bounds optional provenance without dropping footage or splitting a UTF-8 rune.
func twitterLiveText(text string) string {
	text = twitterAPIText(text)
	if len(text) > twitterLiveTweetTextLimit {
		text = text[:twitterLiveTweetTextLimit]
		for !utf8.ValidString(text) {
			text = text[:len(text)-1]
		}
	}
	return text
}
