// Activities for EventWorkflow. Seven activities cover the
// production shape:
//
//  1. FetchTeamAliases — pull the canonical team name from the retained
//     team_aliases compatibility row so the query builder has a stable input.
//  2. SearchTweets — call the Twitter service's POST /search with
//     the query builder's output + accumulated exclude_urls.
//  3. StoreCandidate — persist one observed candidate tweet to
//     event_search_candidates. Idempotent via ON CONFLICT DO NOTHING on
//     (event_id, tweet_url).
//  4. LoadEventRecoveryState — restore durable search progress and candidate
//     ownership when a failed EventWorkflow execution restarts.
//  5. RecordDiscoveryProgress — monotonically checkpoint completed searches.
//  6. UpsertCandidateOutcome — atomically persist the full candidate evidence
//     and terminal outcome, whether or not observation persistence landed.
//  7. MarkDownstreamComplete — closes one exact event_downstream_workflows
//     identity so AssessCompletion stops treating it as pending; missing rows
//     fail rather than masquerading as idempotent completion.
package discovery

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"go.temporal.io/sdk/temporal"

	"github.com/vedantadhobley/found-footy/internal/activity/heartbeat"
	discoverycontract "github.com/vedantadhobley/found-footy/internal/contract/discovery"
	twittercontract "github.com/vedantadhobley/found-footy/internal/contract/twittersearch"
	"github.com/vedantadhobley/found-footy/internal/domain/event"
	dvision "github.com/vedantadhobley/found-footy/internal/domain/vision"
	"github.com/vedantadhobley/found-footy/internal/infra/pg"
	"github.com/vedantadhobley/found-footy/internal/infra/twitter"
	"github.com/vedantadhobley/found-footy/internal/infra/twitterapi"
)

// Activities bundles Discovery's activity implementations. Held on
// *Activities so tests can inject fakes for the pg pool via a
// pool-shaped interface (currently just the concrete pg.Pool).
//
// Config fields (MaxAttempts, MaxUnavailableAttempts, AttemptSpacing,
// MaxAgeMinutes, QueryTimeout) mirror config.DiscoveryConfig. Populated at
// cmd/worker startup — see GetDiscoveryConfig below for the
// workflow-side accessor.
type Activities struct {
	Pool    *pg.Pool
	Twitter twitterClient
	// BrowserTarget resolves recorded fleet work only; an empty address
	// still identifies the original static-service activity.
	BrowserTarget      func(context.Context, uuid.UUID, string) (string, error)
	OwnedBrowserTarget func(context.Context, discoverycontract.BrowserOwner, string) (string, error)
	TwitterSources     map[discoverycontract.TwitterProvider]TwitterPageSource
	Downstream         event.DownstreamCompletionRepo

	// EventWorkflow tuning knobs, mirrored from
	// config.DiscoveryConfig at worker init. Zero values are
	// treated as "use hardcoded fallback" inside GetDiscoveryConfig
	// so tests that leave these unset get a valid workflow run.
	MaxAttempts            int
	MaxUnavailableAttempts int
	AttemptSpacing         time.Duration
	MaxAgeMinutes          int
	QueryTimeout           time.Duration

	// Dedup thresholds (config.DedupConfig), surfaced through this same
	// start-of-workflow config read so EventWorkflow's in-code video.Match
	// gets them deterministically (recorded in history → replay-safe) rather
	// than reading env from workflow code.
	MaxHamming       int
	MinRunFrames     int
	MaxGapFrames     int
	LongMaxHamming   int
	LongMinRunFrames int
	LongMaxGapFrames int

	// FleetEnabled keeps legacy workflows on their selected browser path.
	// Explicit workflows use the recovered route, not this capability flag.
	FleetEnabled              bool
	ESPNEnabled               bool
	TwitterAPIEnabled         bool
	TwitterAPIMaxPages        int
	TwitterAPIMaxPageAttempts int
	TwitterAPIRequestTimeout  time.Duration
	TwitterAPIInterval        time.Duration
	// Nil keeps new natural operations on their existing search policy.
	TwitterLivePolicy *discoverycontract.TwitterLivePolicy
	// Nil retains legacy workflow ordering and source selection.
	TwitterRoute *discoverycontract.TwitterRoute
	// Nil leaves new histories on the existing nonshared validation path.
	ObservationPolicy *dvision.ObservationPolicy
}

// ── GetDiscoveryConfig ─────────────────────────────────────────

// GetDiscoveryConfigInput has no fields.
type GetDiscoveryConfigInput struct{}

// GetDiscoveryConfigOutput exposes env-driven config to
// EventWorkflow. Workflows can't touch env / files directly
// (Temporal determinism), so a trivial activity is the standard
// idiom — matches the ingest.GetIngestConfig pattern.
type GetDiscoveryConfigOutput struct {
	MaxAttempts            int
	MaxUnavailableAttempts int
	AttemptSpacing         time.Duration
	MaxAgeMinutes          int
	QueryTimeout           time.Duration

	// Dedup thresholds for EventWorkflow's in-code video.Match.
	MaxHamming       int
	MinRunFrames     int
	MaxGapFrames     int
	LongMaxHamming   int
	LongMinRunFrames int
	LongMaxGapFrames int

	// FleetEnabled is the legacy dedicated-browser decision. Explicit
	// browser routes always require a dedicated address.
	FleetEnabled              bool
	ESPNEnabled               bool                                 `json:"ESPNEnabled,omitempty"`
	TwitterAPIEnabled         bool                                 `json:"TwitterAPIEnabled,omitempty"`
	TwitterAPIMaxPages        int                                  `json:"TwitterAPIMaxPages,omitempty"`
	TwitterAPIMaxPageAttempts int                                  `json:"TwitterAPIMaxPageAttempts,omitempty"`
	TwitterAPIRequestTimeout  time.Duration                        `json:"TwitterAPIRequestTimeout,omitempty"`
	TwitterAPIInterval        time.Duration                        `json:"TwitterAPIInterval,omitempty"`
	TwitterLivePolicy         *discoverycontract.TwitterLivePolicy `json:"TwitterLivePolicy,omitempty"`
	TwitterRoute              *discoverycontract.TwitterRoute      `json:"twitter_route,omitempty"`
	ObservationPolicy         *dvision.ObservationPolicy           `json:"ObservationPolicy,omitempty"`
}

// Fallbacks used when config isn't populated on Activities (test
// environments, forgotten wire-up). Match the pre-#162 hardcoded
// values so nothing gets slower in the accidental-omission case.
// Fallback for MaxAttempts is 10 (not 15) because 10 is the pre-#162
// shipped value; the 15 bump is a config-side default, not a fallback.
const (
	fallbackMaxAttempts    = 10
	fallbackAttemptSpacing = 60 * time.Second
	fallbackMaxAgeMinutes  = 3
	fallbackQueryTimeout   = 2 * time.Minute
	// Dedup fallbacks match config.DedupConfig defaults.
	fallbackMaxHamming       = 12
	fallbackMinRunFrames     = 30
	fallbackMaxGapFrames     = 3
	fallbackLongMaxHamming   = 16
	fallbackLongMinRunFrames = 50
	fallbackLongMaxGapFrames = 5
)

// GetDiscoveryConfig — trivial config accessor for EventWorkflow.
// Returns values from the Activities struct with per-field fallbacks
// so a zero-value Activities in tests still yields a runnable workflow.
func (a *Activities) GetDiscoveryConfig(
	_ context.Context, _ GetDiscoveryConfigInput,
) (GetDiscoveryConfigOutput, error) {
	out := GetDiscoveryConfigOutput{
		MaxAttempts:               a.MaxAttempts,
		MaxUnavailableAttempts:    a.MaxUnavailableAttempts,
		AttemptSpacing:            a.AttemptSpacing,
		MaxAgeMinutes:             a.MaxAgeMinutes,
		QueryTimeout:              a.QueryTimeout,
		MaxHamming:                a.MaxHamming,
		MinRunFrames:              a.MinRunFrames,
		MaxGapFrames:              a.MaxGapFrames,
		LongMaxHamming:            a.LongMaxHamming,
		LongMinRunFrames:          a.LongMinRunFrames,
		LongMaxGapFrames:          a.LongMaxGapFrames,
		FleetEnabled:              a.FleetEnabled,
		ESPNEnabled:               a.ESPNEnabled,
		TwitterAPIEnabled:         a.TwitterAPIEnabled,
		TwitterAPIMaxPages:        a.TwitterAPIMaxPages,
		TwitterAPIMaxPageAttempts: a.TwitterAPIMaxPageAttempts,
		TwitterAPIRequestTimeout:  a.TwitterAPIRequestTimeout,
		TwitterAPIInterval:        a.TwitterAPIInterval,
		TwitterLivePolicy:         a.TwitterLivePolicy,
		TwitterRoute:              a.TwitterRoute,
		ObservationPolicy:         a.ObservationPolicy,
	}
	if out.MaxAttempts == 0 {
		out.MaxAttempts = fallbackMaxAttempts
	}
	if out.MaxUnavailableAttempts == 0 {
		out.MaxUnavailableAttempts = out.MaxAttempts
	}
	if out.AttemptSpacing == 0 {
		out.AttemptSpacing = fallbackAttemptSpacing
	}
	if out.MaxAgeMinutes == 0 {
		out.MaxAgeMinutes = fallbackMaxAgeMinutes
	}
	if out.QueryTimeout == 0 {
		out.QueryTimeout = fallbackQueryTimeout
	}
	if out.MaxHamming == 0 {
		out.MaxHamming = fallbackMaxHamming
	}
	if out.MinRunFrames == 0 {
		out.MinRunFrames = fallbackMinRunFrames
	}
	if out.MaxGapFrames == 0 {
		out.MaxGapFrames = fallbackMaxGapFrames
	}
	if out.LongMaxHamming == 0 {
		out.LongMaxHamming = fallbackLongMaxHamming
	}
	if out.LongMinRunFrames == 0 {
		out.LongMinRunFrames = fallbackLongMinRunFrames
	}
	if out.LongMaxGapFrames == 0 {
		out.LongMaxGapFrames = fallbackLongMaxGapFrames
	}
	return out, nil
}

// twitterClient narrows the *twitter.Client surface Discovery uses to
// exactly the verbs SearchTweets needs. Tests inject fakes; prod
// wires the concrete *twitter.Client from S7.
type twitterClient interface {
	Search(ctx context.Context, addr string, req twitter.SearchRequest) (*twitter.SearchResponse, error)
}

// TwitterPageSource leaves pacing and retry ownership at the durable activity boundary.
type TwitterPageSource interface {
	SearchPage(context.Context, string, string) (twitterapi.Page, error)
	AccountID() string
}

// FetchTeamAliasesInput identifies the team whose alias set we need.
// Discovery calls this once at workflow start to hydrate query-builder
// inputs.
type FetchTeamAliasesInput struct {
	TeamID int64
}

// FetchTeamAliasesOutput carries the row shape Discovery needs for
// query construction. Empty CanonicalName + nil Aliases means "team
// not resolved yet" — Discovery falls back to what it has on the
// EventWorkflowInput (TeamName from api-football) as a canonical
// stand-in.
type FetchTeamAliasesOutput struct {
	CanonicalName string
	Aliases       []string
	Found         bool // false = no row for this team_id (unusual; ingest should have created a placeholder)
}

// FetchTeamAliases reads the team_aliases row for a given team.
// Returns Found=false with empty fields if no row exists — Discovery
// treats that as a fallback signal, not a hard error, because the
// alias-resolution pipeline may lag behind Ingest during startup.
func (a *Activities) FetchTeamAliases(ctx context.Context, in FetchTeamAliasesInput) (FetchTeamAliasesOutput, error) {
	callCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	var out FetchTeamAliasesOutput
	err := a.Pool.QueryRow(callCtx, `
		SELECT canonical_name, aliases
		FROM team_aliases
		WHERE team_id = $1
	`, in.TeamID).Scan(&out.CanonicalName, &out.Aliases)
	if err == pgx.ErrNoRows {
		return FetchTeamAliasesOutput{Found: false}, nil
	}
	if err != nil {
		return FetchTeamAliasesOutput{}, fmt.Errorf("discovery.FetchTeamAliases: team_id=%d: %w", in.TeamID, err)
	}
	out.Found = true
	return out, nil
}

// SearchTweetsInput carries what SearchTweets needs to construct a
// query + record the outcome. Kept minimal — the workflow builds the
// query string itself from event data before invoking the activity.
type SearchTweetsInput struct {
	EventID   uuid.UUID
	FixtureID int64
	// Query is the pre-assembled search string. EventWorkflow builds it from
	// deterministic player tokens plus the canonical team name.
	Query string
	// ExcludeURLs — tweet URLs EventWorkflow has already processed in prior
	// attempts. Empty on the first attempt. The Go Twitter service uses it for
	// per-tweet skip and the consecutive-seen early stop.
	ExcludeURLs []string
	RecheckURLs []string `json:"recheck_urls,omitempty"`
	// MaxAgeMinutes is the legacy moving age bound. Default 3 if zero and
	// Window is absent; fixed-window callers must leave this field zero.
	MaxAgeMinutes int
	Window        *twittercontract.SearchWindow `json:"window,omitempty"`
	// InstanceAddr targets a per-event Firefox instance (#160), e.g.
	// http://ff-firefox-ev-<id>:8888. Empty → the shared twitter service
	// (fleet disabled, or pre-#160). The EventWorkflow derives it from
	// the event ID when the fleet is enabled.
	InstanceAddr       string
	RequireEventTarget bool   `json:"require_event_target,omitempty"`
	AllowSharedMedia   bool   `json:"allow_shared_media,omitempty"`
	WorkflowID         string `json:"workflow_id,omitempty"`
	ContainerID        string `json:"container_id,omitempty"`
}

// SearchTweetsOutput reports what came back. Videos contains tweet/video-page
// candidates, including those extracted before an unavailable scan ended. Empty
// list is a valid outcome (no candidates found — Discovery just
// completes with count=0). StopReason is the T/c scroll-loop
// termination class. The remaining counters distinguish an absent feed from
// incomplete media hydration and an exhausted rendered feed.
type SearchTweetsOutput struct {
	Videos          []twitter.VideoRef
	Count           int
	ResultState     twittercontract.ResultState
	Evidence        twittercontract.SearchEvidence
	StopReason      string
	Scrolls         int
	InitialArticles int
	TweetsParsed    int
	VideoTweets     int
}

// SearchUnavailableErrorType identifies retryable classified browser failures.
// Its details carry SearchTweetsOutput so FF-061 workflows can account for the
// outage while older histories retain their original activity retry policy.
const SearchUnavailableErrorType = "twitter_search_unavailable"

// SearchTweets calls the Go Twitter service and returns discovered video tweets.
// Errors from the Twitter service surface here — Temporal retries
// with backoff per the activity registration in EventWorkflow.
func (a *Activities) SearchTweets(ctx context.Context, in SearchTweetsInput) (SearchTweetsOutput, error) {
	// A cold/contended per-event Firefox scroll+scrape legitimately exceeds the
	// 30s HeartbeatTimeout; keep the attempt alive (#184 audit P0-2).
	defer heartbeat.Keepalive(ctx, heartbeat.Interval)()
	if a.Twitter == nil {
		return SearchTweetsOutput{}, fmt.Errorf("discovery.SearchTweets: Twitter client not wired")
	}
	if in.Query == "" {
		return SearchTweetsOutput{}, fmt.Errorf("discovery.SearchTweets: empty query")
	}
	maxAge := in.MaxAgeMinutes
	if maxAge == 0 && in.Window == nil {
		maxAge = fallbackMaxAgeMinutes
	}
	req := twitter.SearchRequest{
		AllowSharedMedia:   in.AllowSharedMedia,
		RequireEventTarget: in.RequireEventTarget,
		Query:              in.Query,
		ExcludeURLs:        in.ExcludeURLs,
		RecheckURLs:        in.RecheckURLs,
		MaxAgeMinutes:      maxAge,
		Window:             in.Window,
	}
	if err := req.ValidateWindow(); err != nil {
		return SearchTweetsOutput{}, fmt.Errorf("discovery.SearchTweets: %w", err)
	}
	var target string
	if in.AllowSharedMedia && (in.WorkflowID == "" || in.Window == nil) {
		return SearchTweetsOutput{}, fmt.Errorf("discovery.SearchTweets: shared media requires a window and owned browser")
	}
	if in.RequireEventTarget && in.InstanceAddr == "" {
		return SearchTweetsOutput{}, fmt.Errorf("discovery.SearchTweets: missing dedicated event target")
	}
	if in.WorkflowID != "" || in.ContainerID != "" {
		owner := discoverycontract.BrowserOwner{EventID: in.EventID, WorkflowID: in.WorkflowID}
		if !in.RequireEventTarget || owner.Validate() != nil || in.ContainerID == "" || a.OwnedBrowserTarget == nil {
			return SearchTweetsOutput{}, fmt.Errorf("discovery.SearchTweets: invalid operation target")
		}
		addr, err := a.OwnedBrowserTarget(ctx, owner, in.ContainerID)
		if err != nil {
			return SearchTweetsOutput{}, fmt.Errorf("discovery.SearchTweets: %w", err)
		}
		if addr == "" {
			return SearchTweetsOutput{}, fmt.Errorf("discovery.SearchTweets: empty owned target")
		}
		target = addr
	} else if in.InstanceAddr != "" {
		if a.BrowserTarget == nil {
			return SearchTweetsOutput{}, fmt.Errorf("discovery.SearchTweets: event browser verifier unavailable")
		}
		addr, err := a.BrowserTarget(ctx, in.EventID, in.InstanceAddr)
		if err != nil {
			return SearchTweetsOutput{}, fmt.Errorf("discovery.SearchTweets: %w", err)
		}
		if addr == "" {
			return SearchTweetsOutput{}, fmt.Errorf("discovery.SearchTweets: empty event browser target")
		}
		target = addr
	}
	resp, err := a.Twitter.Search(ctx, target, req)
	if err != nil {
		var searchErr *twitter.SearchError
		if errors.As(err, &searchErr) && searchErr.ResultState.Known() {
			classified := SearchTweetsOutput{
				ResultState: searchErr.ResultState,
				Evidence:    searchErr.Evidence,
			}
			return SearchTweetsOutput{}, temporal.NewApplicationErrorWithOptions(
				"classified Twitter search unavailable",
				SearchUnavailableErrorType,
				temporal.ApplicationErrorOptions{
					Cause:   err,
					Details: []any{classified},
				},
			)
		}
		return SearchTweetsOutput{}, fmt.Errorf("discovery.SearchTweets: %w", err)
	}
	// Recheck the browser's untrusted locator before it enters Temporal.
	for i := range resp.Videos {
		v := &resp.Videos[i]
		v.VideoPageURL = discoverycontract.BrowserVideoPage(v.TweetURL, v.VideoPageURL)
	}
	return SearchTweetsOutput{
		Videos:          resp.Videos,
		Count:           resp.Count,
		ResultState:     resp.ResultState,
		Evidence:        resp.Evidence,
		StopReason:      resp.StopReason,
		Scrolls:         resp.Scrolls,
		InitialArticles: resp.InitialArticles,
		TweetsParsed:    resp.TweetsParsed,
		VideoTweets:     resp.VideoTweets,
	}, nil
}
