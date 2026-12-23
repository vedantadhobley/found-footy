// Tests for the fixture-independent Twitter maintenance activity.
package twittermaintenance

import (
	"context"
	"errors"
	"strings"
	"testing"

	"go.temporal.io/sdk/temporal"

	discoverycontract "github.com/vedantadhobley/found-footy/internal/contract/discovery"
	twittercontract "github.com/vedantadhobley/found-footy/internal/contract/twittersearch"
	twitterinfra "github.com/vedantadhobley/found-footy/internal/infra/twitter"
)

type fakeTwitter struct {
	verifyErr   error
	searchOut   *twitterinfra.SearchResponse
	searchErr   error
	verifyCalls int
	searchCalls int
}

func (f *fakeTwitter) Verify(context.Context) error {
	f.verifyCalls++
	return f.verifyErr
}
func (f *fakeTwitter) Search(
	context.Context, string, twitterinfra.SearchRequest,
) (*twitterinfra.SearchResponse, error) {
	f.searchCalls++
	return f.searchOut, f.searchErr
}

// TestSessionMaintenanceNeverSearches distinguishes a verified login from a healthy feed.
func TestSessionMaintenanceNeverSearches(t *testing.T) {
	for _, query := range []string{"", "  "} {
		fake := &fakeTwitter{searchErr: errors.New("unexpected search")}
		acts := &Activities{Twitter: fake, TwitterMode: discoverycontract.TwitterFirefox}
		out, err := acts.RunTwitterMaintenance(context.Background(), RunTwitterMaintenanceInput{Query: query})
		if err != nil || fake.verifyCalls != 1 || fake.searchCalls != 0 ||
			out.Skipped || out.StopReason != "session_verified" || out.ResultState != "" || out.Evidence.TimelineSeen {
			t.Fatalf("maintenance = %+v, %v; verify=%d search=%d", out, err, fake.verifyCalls, fake.searchCalls)
		}
	}
}

// TestRunTwitterMaintenanceSkipsAPIMode keeps retained schedules browser-free.
func TestRunTwitterMaintenanceSkipsAPIMode(t *testing.T) {
	for _, wired := range []bool{false, true} {
		fake := &fakeTwitter{verifyErr: errors.New("must not verify")}
		acts := &Activities{TwitterAPIEnabled: true}
		if wired {
			acts.Twitter = fake
		}
		out, err := acts.RunTwitterMaintenance(context.Background(), RunTwitterMaintenanceInput{})
		if err != nil || !out.Skipped || out.StopReason != "twitterapi_enabled" {
			t.Fatalf("RunTwitterMaintenance = %+v, %v; want explicit API-mode skip", out, err)
		}
		if fake.verifyCalls != 0 || fake.searchCalls != 0 {
			t.Fatalf("browser calls = verify:%d search:%d, want none", fake.verifyCalls, fake.searchCalls)
		}
	}
}

// TestRunTwitterMaintenanceSkipsExplicitNonBrowserModes stops already-scheduled
// jobs before authentication, cookie sync, search, or even client lookup.
func TestRunTwitterMaintenanceSkipsExplicitNonBrowserModes(t *testing.T) {
	for _, mode := range []discoverycontract.TwitterMode{discoverycontract.TwitterDisabled, discoverycontract.TwitterAPI, "unknown"} {
		for _, wired := range []bool{false, true} {
			fake := &fakeTwitter{verifyErr: errors.New("must not verify")}
			acts := &Activities{TwitterMode: mode}
			if wired {
				acts.Twitter = fake
			}
			out, err := acts.RunTwitterMaintenance(context.Background(), RunTwitterMaintenanceInput{})
			if err != nil || !out.Skipped || out.StopReason != "twitter_discovery_"+string(mode) {
				t.Fatalf("RunTwitterMaintenance = %+v, %v; want %s skip", out, err, mode)
			}
			if fake.verifyCalls != 0 || fake.searchCalls != 0 {
				t.Fatalf("browser calls = verify:%d search:%d, want none", fake.verifyCalls, fake.searchCalls)
			}
		}
	}
}

// TestMaintenanceStopsBeforeCanary prevents a local refusal becoming another probe.
func TestMaintenanceStopsBeforeCanary(t *testing.T) {
	fake := &fakeTwitter{verifyErr: twitterinfra.ErrAccountStopped}
	acts := &Activities{Twitter: fake, TwitterMode: discoverycontract.TwitterFirefox}
	out, err := acts.RunTwitterMaintenance(context.Background(), RunTwitterMaintenanceInput{Query: "football"})
	var appErr *temporal.ApplicationError
	if !errors.As(err, &appErr) || !appErr.NonRetryable() || !out.Evidence.AccountStopped || fake.searchCalls != 0 {
		t.Fatalf("blocked maintenance = %+v, %v, searches=%d", out, err, fake.searchCalls)
	}
}

func TestRunTwitterMaintenancePassesWithAuthAndDOMEvidence(t *testing.T) {
	fake := &fakeTwitter{searchOut: &twitterinfra.SearchResponse{
		ResultState:     twittercontract.ResultRendered,
		Evidence:        twittercontract.SearchEvidence{TimelineSeen: true, TimelineStatus: 200},
		Count:           3,
		StopReason:      "age",
		InitialArticles: 5,
		TweetsParsed:    4,
		VideoTweets:     3,
		Videos: []twitterinfra.VideoRef{
			{TweetURL: "https://x.com/example/status/1234567890123456789"},
			{TweetURL: "https://x.com/example/status/2234567890123456789"},
			{TweetURL: "https://x.com/example/status/3234567890123456789"},
		},
	}}
	out, err := (&Activities{Twitter: fake}).RunTwitterMaintenance(context.Background(), RunTwitterMaintenanceInput{
		Query: "football goal filter:videos", MaxAgeMinutes: 1440, MinTweets: 3, MinVideos: 3,
	})
	if err != nil {
		t.Fatalf("RunTwitterMaintenance: %v", err)
	}
	if out.ResultState != twittercontract.ResultRendered || !out.Evidence.TimelineSeen ||
		out.TweetsParsed != 4 || out.VideosFound != 3 {
		t.Fatalf("output = %+v", out)
	}
}

func TestRunTwitterMaintenanceFailsBeforeSearchWhenVerifyFails(t *testing.T) {
	fake := &fakeTwitter{verifyErr: errors.New("expired")}
	_, err := (&Activities{Twitter: fake}).RunTwitterMaintenance(context.Background(), RunTwitterMaintenanceInput{})
	if err == nil || !strings.Contains(err.Error(), "verify") || fake.verifyCalls != 1 || fake.searchCalls != 0 {
		t.Fatalf("error = %v, want verify failure", err)
	}
}

func TestRunTwitterMaintenanceRejectsMissingFeedEvidence(t *testing.T) {
	fake := &fakeTwitter{searchOut: &twitterinfra.SearchResponse{
		ResultState: twittercontract.ResultUnknownTimeout,
		StopReason:  "feed_timeout",
	}}
	_, err := (&Activities{Twitter: fake}).RunTwitterMaintenance(context.Background(), RunTwitterMaintenanceInput{Query: "football", MinTweets: 3})
	if err == nil || !strings.Contains(err.Error(), "unknown_timeout") {
		t.Fatalf("error = %v, want classified missing-feed failure", err)
	}
	var applicationErr *temporal.ApplicationError
	if !errors.As(err, &applicationErr) || applicationErr.Type() != CanaryErrorType ||
		!applicationErr.NonRetryable() {
		t.Fatalf("error = %T %v, want non-retrying %s", err, err, CanaryErrorType)
	}
	var out RunTwitterMaintenanceOutput
	if err := applicationErr.Details(&out); err != nil ||
		out.ResultState != twittercontract.ResultUnknownTimeout {
		t.Fatalf("canary details = %+v err=%v", out, err)
	}
}

func TestRunTwitterMaintenanceRejectsNilSearchResponse(t *testing.T) {
	_, err := (&Activities{Twitter: &fakeTwitter{}}).RunTwitterMaintenance(
		context.Background(),
		RunTwitterMaintenanceInput{Query: "football"},
	)
	if err == nil || !strings.Contains(err.Error(), "no response") {
		t.Fatalf("error = %v, want missing-response failure", err)
	}
}

func TestRunTwitterMaintenanceRejectsMalformedStatusURL(t *testing.T) {
	fake := &fakeTwitter{searchOut: &twitterinfra.SearchResponse{
		ResultState: twittercontract.ResultRendered,
		Count:       1, StopReason: "age", InitialArticles: 3, TweetsParsed: 3, VideoTweets: 1,
		Videos: []twitterinfra.VideoRef{{TweetURL: "https://notx.com/user/status/123"}},
	}}
	_, err := (&Activities{Twitter: fake}).RunTwitterMaintenance(context.Background(), RunTwitterMaintenanceInput{Query: "football", MinTweets: 3, MinVideos: 1})
	if err == nil {
		t.Fatal("expected malformed URL failure")
	}
}
