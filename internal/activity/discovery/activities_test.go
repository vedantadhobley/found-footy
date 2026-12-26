// Search activity tests for classified browser results and transport errors.
package discovery

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"go.temporal.io/sdk/temporal"

	discoverycontract "github.com/vedantadhobley/found-footy/internal/contract/discovery"
	twittercontract "github.com/vedantadhobley/found-footy/internal/contract/twittersearch"
	"github.com/vedantadhobley/found-footy/internal/infra/twitter"
)

type fakeSearchClient struct {
	out *twitter.SearchResponse
	err error
}

// TestSearchTweetsRequiresExactOwnedTarget keeps a failed operation lookup
// from dropping down to the existing event-only or shared target.
func TestSearchTweetsRequiresExactOwnedTarget(t *testing.T) {
	client := &capturedWindowClient{}
	owner := discoverycontract.NaturalBrowserOwner(uuid.New())
	in := SearchTweetsInput{EventID: owner.EventID, WorkflowID: owner.WorkflowID, Query: "goal",
		InstanceAddr: "legacy", RequireEventTarget: true, ContainerID: "original"}
	a := Activities{Twitter: client, OwnedBrowserTarget: func(_ context.Context, got discoverycontract.BrowserOwner, id string) (string, error) {
		require.Equal(t, owner, got)
		if id != "original" {
			return "", errors.New("stale target")
		}
		return "http://owned:8888", nil
	}}
	_, err := a.SearchTweets(t.Context(), in)
	require.NoError(t, err)
	require.Equal(t, "http://owned:8888", client.target)
	require.True(t, client.request.RequireEventTarget)
	require.False(t, client.request.AllowSharedMedia)
	in.AllowSharedMedia = true
	_, err = a.SearchTweets(t.Context(), in)
	require.Error(t, err)
	in.Window = &twittercontract.SearchWindow{EarliestTweetAt: time.Unix(1, 0)}
	_, err = a.SearchTweets(t.Context(), in)
	require.NoError(t, err)
	require.True(t, client.request.AllowSharedMedia)
	for _, id := range []string{"", "replacement"} {
		*client = capturedWindowClient{}
		in.ContainerID = id
		_, err = a.SearchTweets(t.Context(), in)
		require.Error(t, err)
		require.Empty(t, client.request.Query)
	}
}

// capturedWindowClient checks the activity's shared request, not a second wire DTO.
type capturedWindowClient struct {
	request twitter.SearchRequest
	target  string
}

// Search records the request without touching a browser or shared X quota.
func (f *capturedWindowClient) Search(_ context.Context, target string, req twitter.SearchRequest) (*twitter.SearchResponse, error) {
	f.request = req
	f.target = target
	return &twitter.SearchResponse{ResultState: twittercontract.ResultRendered, Window: req.Window}, nil
}

// TestSearchTweetsVerifiesEachFleetAttempt rejects stale targets even after
// one successful search. An unavailable verifier must never route to static.
func TestSearchTweetsVerifiesEachFleetAttempt(t *testing.T) {
	client := &capturedWindowClient{}
	a := &Activities{Twitter: client}
	in := SearchTweetsInput{EventID: uuid.New(), InstanceAddr: "recorded", Query: "goal", RequireEventTarget: true}
	_, err := a.SearchTweets(t.Context(), in)
	require.Error(t, err)
	require.Empty(t, client.request.Query)
	var target string
	var inspectErr error
	a.BrowserTarget = func(_ context.Context, id uuid.UUID, recorded string) (string, error) {
		require.Equal(t, in.EventID, id)
		require.Equal(t, in.InstanceAddr, recorded)
		return target, inspectErr
	}
	_, err = a.SearchTweets(t.Context(), in)
	require.Error(t, err)
	require.Empty(t, client.request.Query)
	target = "http://verified:8888"
	_, err = a.SearchTweets(t.Context(), in)
	require.NoError(t, err)
	require.Equal(t, target, client.target)
	require.True(t, client.request.RequireEventTarget)
	*client = capturedWindowClient{}
	inspectErr = errors.New("different session")
	_, err = a.SearchTweets(t.Context(), in)
	require.ErrorIs(t, err, inspectErr)
	require.Empty(t, client.request.Query)
	in.InstanceAddr = ""
	_, err = a.SearchTweets(t.Context(), in)
	require.Error(t, err)
	require.Empty(t, client.request.Query)
	in.RequireEventTarget = false
	_, err = a.SearchTweets(t.Context(), in)
	require.NoError(t, err)
	require.Empty(t, client.target)
	require.Equal(t, in.Query, client.request.Query)
}

// TestSearchTweetsBoundsBrowserMedia guards the last boundary before Temporal
// records the result, including candidates from a partially failed search.
func TestSearchTweetsBoundsBrowserMedia(t *testing.T) {
	const tweet = "https://x.com/example/status/1790000000000000001"
	const page = "https://x.com/i/status/1790000000000000001"
	const file = "https://video.twimg.com/amplify_video/123/vid/avc1/1280x720/clip.mp4"
	for _, tc := range []struct{ input, want string }{
		{file, file}, {page, page}, {file + "?signature=private", page}, {"https://other.invalid/file.mp4", page},
	} {
		a := &Activities{Twitter: fakeSearchClient{out: &twitter.SearchResponse{
			ResultState: twittercontract.ResultUpstreamError, Count: 1,
			Videos: []twitter.VideoRef{{TweetURL: tweet, VideoPageURL: tc.input}},
		}}}
		got, err := a.SearchTweets(t.Context(), SearchTweetsInput{Query: "goal"})
		require.NoError(t, err)
		require.Equal(t, twittercontract.ResultUpstreamError, got.ResultState)
		require.Equal(t, []twitter.VideoRef{{TweetURL: tweet, VideoPageURL: tc.want}}, got.Videos)
	}
}

// TestSearchTweetsFixedWindowDoesNotAddRelativeDefault pins the activity/client boundary.
func TestSearchTweetsFixedWindowDoesNotAddRelativeDefault(t *testing.T) {
	client := &capturedWindowClient{}
	activities := &Activities{Twitter: client}
	window := &twittercontract.SearchWindow{EarliestTweetAt: time.Date(2026, 9, 9, 20, 0, 0, 0, time.UTC)}
	_, err := activities.SearchTweets(context.Background(), SearchTweetsInput{Query: "goal", Window: window})
	require.NoError(t, err)
	require.Zero(t, client.request.MaxAgeMinutes)
	require.Equal(t, window, client.request.Window)
	_, err = activities.SearchTweets(context.Background(), SearchTweetsInput{Query: "goal", Window: window, MaxAgeMinutes: 3})
	require.Error(t, err)
	_, err = activities.SearchTweets(context.Background(), SearchTweetsInput{Query: "goal"})
	require.NoError(t, err)
	require.Nil(t, client.request.Window)
	require.Equal(t, 3, client.request.MaxAgeMinutes)
}

func (f fakeSearchClient) Search(
	context.Context, string, twitter.SearchRequest,
) (*twitter.SearchResponse, error) {
	return f.out, f.err
}

func TestSearchTweetsReturnsClassifiedServiceErrorAsRetryableDetails(t *testing.T) {
	activities := &Activities{Twitter: fakeSearchClient{err: &twitter.SearchError{
		StatusCode: 503, ErrorClass: "auth_expired",
		ResultState: twittercontract.ResultLogin,
		Evidence: twittercontract.SearchEvidence{
			FinalURL: "https://x.com/i/flow/login",
		},
	}}}
	_, err := activities.SearchTweets(context.Background(), SearchTweetsInput{Query: "goal"})
	var applicationErr *temporal.ApplicationError
	if !errors.As(err, &applicationErr) {
		t.Fatalf("SearchTweets error = %T %v, want ApplicationError", err, err)
	}
	if applicationErr.Type() != SearchUnavailableErrorType || applicationErr.NonRetryable() {
		t.Fatalf("application error = type %q nonretryable=%t",
			applicationErr.Type(), applicationErr.NonRetryable())
	}
	var out SearchTweetsOutput
	if err := applicationErr.Details(&out); err != nil {
		t.Fatalf("decode details: %v", err)
	}
	if out.ResultState != twittercontract.ResultLogin ||
		out.Evidence.FinalURL != "https://x.com/i/flow/login" {
		t.Fatalf("output = %+v", out)
	}
}

func TestSearchTweetsReturnsTransportError(t *testing.T) {
	activities := &Activities{Twitter: fakeSearchClient{err: errors.New("connection refused")}}
	if _, err := activities.SearchTweets(
		context.Background(), SearchTweetsInput{Query: "goal"},
	); err == nil {
		t.Fatal("SearchTweets transport error = nil")
	}
}

// TestSearchTweetsPreservesUnavailableCandidates keeps usable evidence separate
// from scan success without turning an HTTP-200 page result into an activity retry.
func TestSearchTweetsPreservesUnavailableCandidates(t *testing.T) {
	response := &twitter.SearchResponse{
		ResultState: twittercontract.ResultUpstreamError,
		Videos:      []twitter.VideoRef{{TweetURL: "https://x.com/u/status/1111111111111111111"}},
		Count:       1, StopReason: "upstream_error", Scrolls: 2,
		InitialArticles: 3, TweetsParsed: 4, VideoTweets: 1,
		Evidence: twittercontract.SearchEvidence{TimelineSeen: true, TimelineStatus: 429},
	}
	activities := &Activities{Twitter: fakeSearchClient{out: response}}
	out, err := activities.SearchTweets(context.Background(), SearchTweetsInput{Query: "goal"})
	require.NoError(t, err)
	require.Equal(t, response.Videos, out.Videos)
	require.Equal(t, response.ResultState, out.ResultState)
	require.False(t, out.ResultState.Usable())
	require.Equal(t, response.Evidence, out.Evidence)
	require.Equal(t, 1, out.Count)
	require.Equal(t, "upstream_error", out.StopReason)
	require.Equal(t, 2, out.Scrolls)
	require.Equal(t, 3, out.InitialArticles)
	require.Equal(t, 4, out.TweetsParsed)
	require.Equal(t, 1, out.VideoTweets)
}

func TestGetDiscoveryConfigDefaultsUnavailableBudgetToSearchBudget(t *testing.T) {
	out, err := (&Activities{MaxAttempts: 7}).GetDiscoveryConfig(
		context.Background(), GetDiscoveryConfigInput{},
	)
	if err != nil {
		t.Fatalf("GetDiscoveryConfig: %v", err)
	}
	if out.MaxUnavailableAttempts != 7 {
		t.Fatalf("MaxUnavailableAttempts = %d, want 7", out.MaxUnavailableAttempts)
	}
	if out.MaxHamming != 12 || out.MinRunFrames != 30 || out.MaxGapFrames != 3 {
		t.Fatalf("primary dedup = %d/%d/%d, want 12/30/3",
			out.MaxHamming, out.MinRunFrames, out.MaxGapFrames)
	}
	if out.LongMaxHamming != 16 || out.LongMinRunFrames != 50 || out.LongMaxGapFrames != 5 {
		t.Fatalf("long dedup = %d/%d/%d, want 16/50/5",
			out.LongMaxHamming, out.LongMinRunFrames, out.LongMaxGapFrames)
	}
}
