// API search contracts normalize historical tweet identities and reject unsafe durable receipt shapes.
package discovery_test

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/vedantadhobley/found-footy/internal/contract/discovery"
)

// TestTwitterTweetIdentityUnifiesHistoricalURLs prevents alias/domain changes from adding support.
func TestTwitterTweetIdentityUnifiesHistoricalURLs(t *testing.T) {
	const id = "2124580610182389773"
	for _, raw := range []string{
		"https://x.com/i/status/" + id, "https://twitter.com/author/status/" + id + "?s=46",
		"http://mobile.twitter.com/author/status/" + id + "#video", "https://WWW.X.COM/author/status/" + id + "/",
	} {
		require.Equal(t, id, discovery.TwitterTweetID(raw), raw)
	}
	for _, raw := range []string{
		"https://x.com.evil.invalid/i/status/" + id, "https://x.com@other.invalid/i/status/" + id,
		"https://user@x.com/i/status/" + id, "https://x.com:444/i/status/" + id,
		"https://x.com/i/status/0000000000000000000", "https://x.com/i/status/123", "https://x.com/i/status/" + id + "/photo/1",
		"https://espn.com/video/clip/_/id/50561972",
	} {
		require.Empty(t, discovery.TwitterTweetID(raw), raw)
	}
	require.Equal(t, "https://x.com/i/status/"+id, discovery.TwitterTweetURL(id))
	require.Empty(t, discovery.TwitterTweetURL("0000000000000000000"))
}

// twitterContractState is a complete safe snapshot without provider credentials or delivery locators.
func twitterContractState() discovery.TwitterAPISearchState {
	return discovery.TwitterAPISearchState{
		Version: 1, Revision: 1, OwnerRunID: "run", AccountID: strings.Repeat("a", 64), Query: "goal filter:videos", QueryType: "Latest",
		EarliestTweetAt: time.Date(2026, 11, 22, 12, 0, 0, 0, time.UTC), MaxRequests: 165,
		Policy: discovery.TwitterAPISearchPolicy{MaxAttempts: 15, MaxUnavailableAttempts: 15, AttemptSpacing: time.Minute, MaxPages: 10, MaxPageAttempts: 3, RequestTimeout: 35 * time.Second, RequestInterval: 6 * time.Second},
	}
}

// TestTwitterAPIDurableContractRejectsCorruption prevents stored cursor/policy changes from becoming silent searches.
func TestTwitterAPIDurableContractRejectsCorruption(t *testing.T) {
	require.NoError(t, twitterContractState().Validate())
	for _, mutate := range []func(*discovery.TwitterAPISearchState){
		func(s *discovery.TwitterAPISearchState) { s.QueryType = "Top" },
		func(s *discovery.TwitterAPISearchState) { s.AccountID = "credential" },
		func(s *discovery.TwitterAPISearchState) {
			s.Cursor = strings.Repeat("x", discovery.TwitterAPICursorLimit+1)
		},
		func(s *discovery.TwitterAPISearchState) { s.Policy.MaxPages = 11 },
		func(s *discovery.TwitterAPISearchState) { s.Policy.MaxPageAttempts = 4 },
		func(s *discovery.TwitterAPISearchState) { s.Policy.MaxDuration = -time.Second },
		func(s *discovery.TwitterAPISearchState) { s.RequestsMade = s.MaxRequests + 1 },
		func(s *discovery.TwitterAPISearchState) { s.Revision = 0 },
	} {
		s := twitterContractState()
		mutate(&s)
		require.Error(t, s.Validate())
	}
}

// TestTwitterAPIReceiptRequiresCanonicalCandidateEvidence prevents durable receipts from carrying signed or cross-cycle data.
func TestTwitterAPIReceiptRequiresCanonicalCandidateEvidence(t *testing.T) {
	s := twitterContractState()
	url := discovery.TwitterTweetURL("2124580610182389773")
	s.Receipt = &discovery.TwitterAPIPageReceipt{
		ReceivedAt: s.EarliestTweetAt, TweetsParsed: 1, VideoTweetIDs: []string{"2124580610182389773"},
		Candidates: []discovery.CandidateEvidence{{EventID: uuid.New(), FixtureID: 42, SearchAttempt: 1, Query: s.Query, TweetURL: url, VideoPageURL: url}},
	}
	require.NoError(t, s.Validate())
	s.Receipt.Candidates[0].VideoPageURL = "https://video.twimg.com/signed.mp4?token=private"
	require.Error(t, s.Validate())
	s.Receipt.Candidates[0].VideoPageURL = url
	s.Receipt.Candidates[0].SearchAttempt = 2
	require.Error(t, s.Validate())
	s.Receipt.Candidates[0].SearchAttempt = 1
	s.Receipt.Candidates[0].Query = "changed query"
	require.Error(t, s.Validate())
}
