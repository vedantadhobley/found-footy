// EventWorkflow — the per-goal orchestrator. Runs a PRODUCER (the discovery
// phase: Twitter search + candidate collection) concurrently with a CONSUMER
// (download/stage → exact-byte ownership → hash → vision → atomic placement) —
// #164c + #165, shipped. Renamed from DiscoveryWorkflow (Option 2 rename,
// decisions.md 2026-08-03: the workflow became the event orchestrator, so
// "Discovery" undersold it; the discovery *phase* — config + activities —
// keeps its accurate name).
//
// Spawned by Monitor's ReconcileFixture via DownstreamSpawner when an
// event's downstream_triggered flag is flipped (2026-07-16 decision:
// Temporal-direct spawn + register-on-flip, not NATS-triggered).
// Runs N usable attempts at M spacing (defaults: 15 × 60 s), plus a bounded
// unavailable-probe budget (default 15) that preserves logical attempts during
// an X/browser outage. Tunables live in config.DiscoveryConfig / DISCOVERY_*
// env vars. Each usable attempt is a full /search observation; per-event
// exclude_urls accumulate across attempts so the Twitter service's
// consecutive-already-seen scroll stop terminates attempts 2+ quickly.
// Every candidate the search surfaces gets persisted to
// event_search_candidates for downstream video processing and post-hoc
// query-quality learning.
//
// Deterministic workflow ID convention: "event-{event_id}" so
// the row inserted by Monitor pairs 1:1 with the Temporal WorkflowID
// under failed-only reuse. (The pg event_downstream_workflows
// workflow_type value stays "discovery" — the internal label for the
// event's downstream workflow, filtered by EventsAwaitingDiscovery.)
// Activity retries while the execution remains running or has succeeded hit
// "WorkflowExecutionAlreadyStarted", which the spawner swallows as success;
// a closed unsuccessful execution restores durable progress and resumes.
package workflow

import (
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"go.temporal.io/sdk/log"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"

	discoveryactivity "github.com/vedantadhobley/found-footy/internal/activity/discovery"
	fleetactivity "github.com/vedantadhobley/found-footy/internal/activity/fleet"
	videoactivity "github.com/vedantadhobley/found-footy/internal/activity/video"
	discoverycontract "github.com/vedantadhobley/found-footy/internal/contract/discovery"
	twittercontract "github.com/vedantadhobley/found-footy/internal/contract/twittersearch"
	ddiscovery "github.com/vedantadhobley/found-footy/internal/domain/discovery"
	"github.com/vedantadhobley/found-footy/internal/observability/vocabulary"
)

// EventWorkflowInput re-exports the shared wire contract for callers that
// execute EventWorkflow through this package.
type EventWorkflowInput = discoverycontract.EventWorkflowInput

// EventWorkflowOutput reports the run outcome for observability.
type EventWorkflowOutput struct {
	EventID               uuid.UUID `json:"event_id"`
	Completed             bool      `json:"completed"`
	AttemptsRun           int       `json:"attempts_run"`
	CandidatesFound       int       `json:"candidates_found"`
	AssetsKept            int       `json:"assets_kept"` // verified + unverified clips surfaced
	OutcomeClass          string    `json:"outcome_class"`
	UnavailableAttempts   int       `json:"unavailable_attempts"`
	SearchOutageExhausted bool      `json:"search_outage_exhausted"`
	// Acquisition gaps are independent of whether any processed clip surfaced.
	TwitterAcquisition *discoverycontract.TwitterLiveSummary `json:"twitter_acquisition,omitempty"`
	LastSearchState    twittercontract.ResultState           `json:"last_search_state,omitempty"`
}

// Small-activity infra constants that stay hardcoded — they bound
// pg-side calls (FetchTeamAliases / StoreCandidate / MarkComplete)
// which are milliseconds in the happy path. Bumping these is a
// worker-restart concern, not an operator-tuning concern, so no env
// surface. The tunables that DO care about operator control
// (MaxAttempts / MaxUnavailableAttempts / AttemptSpacing / MaxAgeMinutes / QueryTimeout) live
// in config.DiscoveryConfig and are read at workflow start via
// GetDiscoveryConfig.
const (
	discoveryPGShortActivityTTL = 30 * time.Second
	discoveryPGRetryAttempts    = 5

	ff007FailedRunRecoveryChangeID    = "ff-007-failed-run-recovery"
	ff007FailedRunRecoveryVersion     = workflow.Version(1)
	ff017BrowserRestartChangeID       = "ff-017-browser-restart-retry"
	ff017BrowserRestartVersion        = workflow.Version(1)
	ff022PreHashMD5ClaimChangeID      = "ff-022-pre-hash-md5-claim"
	ff022PreHashMD5ClaimVersion       = workflow.Version(1)
	ff034CandidateDurabilityChangeID  = "ff-034-candidate-durability"
	ff034CandidateDurabilityVersion   = workflow.Version(1)
	ff060DownloadFailureChangeID      = "ff-060-download-failure-detail"
	ff060DownloadFailureVersion       = workflow.Version(1)
	ff061SearchAvailabilityChangeID   = "ff-061-search-availability"
	ff061SearchAvailabilityVersion    = workflow.Version(1)
	ff038PartialCandidatesChangeID    = "ff-038-preserve-partial-search-candidates"
	ff038PartialCandidatesVersion     = workflow.Version(1)
	ff065ExactFollowerOutcomeChangeID = "ff-065-exact-follower-outcome"
	ff065ExactFollowerOutcomeVersion  = workflow.Version(1)
	ff066AtomicPlacementChangeID      = "ff-066-atomic-clip-placement"
	ff066AtomicPlacementVersion       = workflow.Version(1)
	ff080CanonicalExactAliasChangeID  = "ff-080-canonical-exact-alias"
	ff080CanonicalExactAliasVersion   = workflow.Version(1)
	ff082CadenceMetadataChangeID      = "ff-082-cadence-metadata"
	ff082CadenceMetadataVersion       = workflow.Version(1)
	ff083VariantEvidenceChangeID      = "ff-083-accepted-variant-evidence"
	ff083VariantEvidenceVersion       = workflow.Version(1)
	ff085EventUpdateChangeID          = "ff-085-event-update"
	ff085EventUpdateVersion           = workflow.Version(1)
	ff087VisionFailureChangeID        = "ff-087-vision-failure-detail"
	ff087VisionFailureVersion         = workflow.Version(1)
	ff091SearchWindowChangeID         = "ff-091-fixed-search-window"
	ff091SearchWindowVersion          = workflow.Version(1)
	ff092PreserveIncumbentsChangeID   = "ff-092-preserve-incumbents-on-loss"
	ff092PreserveIncumbentsVersion    = workflow.Version(1)
	ff093AcceptedValidationChangeID   = "ff-093-accepted-validation-evidence"
	ff093AcceptedValidationVersion    = workflow.Version(1)
	ff081ReversibleSelectionChangeID  = "ff-081-reversible-selection"
	ff081ReversibleSelectionVersion   = workflow.Version(1)
	mediaIdentityChangeID             = "event-scoped-media-identity-v1"
	mediaIdentityVersion              = workflow.Version(1)
	twitterAPIPageSearchChangeID      = "ff-109-twitterapi-page-search"
	replaySearchSourceChangeID        = "ff-109-replay-search-source-v1"
	sharedVisionObservationChangeID   = "ff-114-shared-vision-observations-v1"
	twitterLiveSearchChangeID         = "ff-114-twitter-live-windows-v1"
	twitterNativeVideoQueryChangeID   = "ff-114-twitter-native-video-query-v1"

	// Pre-FF-061 histories retain FF-017's roughly 0/10/30/60 activity retry
	// chain for replay compatibility. New histories use one activity attempt
	// and put retries through the bounded, one-minute workflow-level probe loop.
	twitterSearchRetryInitial  = 10 * time.Second
	twitterSearchRetryMaximum  = 30 * time.Second
	twitterSearchRetryAttempts = 4
)

// EventWorkflow orchestrates the full candidate collection cycle:
// fetch team aliases → build query → restore durable progress → run
// configured /search attempts with accumulated exclude_urls → persist each
// candidate → mark the downstream row complete.
func EventWorkflow(ctx workflow.Context, in EventWorkflowInput) (EventWorkflowOutput, error) {
	log := workflow.GetLogger(ctx)
	startedAt := workflow.Now(ctx)
	log.Info("EventWorkflow started",
		"event_id", in.EventID,
		"fixture_id", in.FixtureID,
		"team_id", in.TeamID,
		"player", in.PlayerName,
		"team", in.TeamName,
		"minute", in.Minute,
	)
	emitWorkflowMeasurement(log, vocabulary.ActionEventLifecycleMeasured,
		"event workflow start measured",
		"event_id", in.EventID,
		"fixture_id", in.FixtureID,
		"phase", "workflow_start",
		"first_seen_present", !in.FirstSeenAt.IsZero(),
		"first_seen_to_workflow_ms", elapsedMilliseconds(in.FirstSeenAt, startedAt))

	out := EventWorkflowOutput{EventID: in.EventID}
	if !in.ReplaySearchSource.Valid() {
		return out, fmt.Errorf("invalid replay search source")
	}
	if in.ReplaySearchSource != discoverycontract.ReplaySearchSourceConfigured && in.PlayerName == "" {
		return out, fmt.Errorf("replay search override requires a named prepared event")
	}
	eventUpdateContract := workflow.GetVersion(ctx,
		ff085EventUpdateChangeID,
		workflow.DefaultVersion,
		ff085EventUpdateVersion,
	) != workflow.DefaultVersion

	// Read tunable config once at workflow start via a config activity
	// (Temporal determinism — workflows can't touch env directly).
	// Mirrors ingest.GetIngestConfig pattern. GetDiscoveryConfig always
	// returns a valid output — fallback values inside the activity
	// cover the zero-value Activities case (tests, mis-wired workers).
	cfgCtx := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		StartToCloseTimeout: discoveryPGShortActivityTTL,
		RetryPolicy: &temporal.RetryPolicy{
			InitialInterval:    time.Second,
			BackoffCoefficient: 2,
			MaximumAttempts:    discoveryPGRetryAttempts,
		},
	})
	var cfgOut discoveryactivity.GetDiscoveryConfigOutput
	if err := workflow.ExecuteActivity(cfgCtx,
		(*discoveryactivity.Activities).GetDiscoveryConfig,
		discoveryactivity.GetDiscoveryConfigInput{},
	).Get(cfgCtx, &cfgOut); err != nil {
		// Hard-fail this — GetDiscoveryConfig is a trivial in-process
		// call, if it errors something is deeply wrong (Activities
		// not registered? Bad codec?). Better to fail the workflow
		// than silently proceed with unknown attempt/spacing.
		return out, err
	}
	log.Info("discovery config loaded",
		"max_attempts", cfgOut.MaxAttempts,
		"max_unavailable_attempts", cfgOut.MaxUnavailableAttempts,
		"attempt_spacing", cfgOut.AttemptSpacing,
		"max_age_minutes", cfgOut.MaxAgeMinutes,
		"query_timeout", cfgOut.QueryTimeout,
	)
	// Source selection and new page commands are history-owned. A recorded
	// browser activity must never silently become a paid API request on retry.
	twitterAPIPageSearch := workflow.GetVersion(ctx, twitterAPIPageSearchChangeID,
		workflow.DefaultVersion, workflow.Version(1)) != workflow.DefaultVersion
	replaySearchSourcePinned := workflow.GetVersion(ctx, replaySearchSourceChangeID,
		workflow.DefaultVersion, workflow.Version(1)) != workflow.DefaultVersion
	if twitterAPIPageSearch && (cfgOut.TwitterAPIEnabled || in.ReplaySearchSource == discoverycontract.ReplaySearchSourceTwitterAPI) {
		cfgOut.FleetEnabled = false
	}

	// #160: when the Firefox fleet is enabled, the monitor provisioned a
	// dedicated per-event instance at debounce count=1 (warm by now).
	// Derive its deterministic address (no registry) and target searches
	// at it. Empty (fleet off) → SearchTweets uses the shared service.
	instanceAddr := ""
	if cfgOut.FleetEnabled {
		instanceAddr = fleetactivity.InstanceAddr(in.EventID)
	}

	// D4b guard — Monitor's debounce should hold events until player
	// is known. If it fires empty, log + mark complete with a distinct
	// outcome_class so we can grep Loki for pipeline bugs.
	if in.PlayerName == "" {
		out.OutcomeClass = "unknown_player"
		return finalizeEvent(ctx, in, out, log, cfgOut.FleetEnabled, eventUpdateContract, startedAt)
	}

	// Step 1: fetch team aliases from pg.
	fetchCtx := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		StartToCloseTimeout: discoveryPGShortActivityTTL,
		RetryPolicy: &temporal.RetryPolicy{
			InitialInterval:    time.Second,
			BackoffCoefficient: 2,
			MaximumAttempts:    discoveryPGRetryAttempts,
		},
	})
	var aliasesOut discoveryactivity.FetchTeamAliasesOutput
	if err := workflow.ExecuteActivity(fetchCtx,
		(*discoveryactivity.Activities).FetchTeamAliases,
		discoveryactivity.FetchTeamAliasesInput{TeamID: in.TeamID},
	).Get(fetchCtx, &aliasesOut); err != nil {
		if temporal.IsCanceledError(err) {
			return out, err
		}
		log.Warn("FetchTeamAliases failed — falling back to TeamName only",
			"team_id", in.TeamID, "err", err)
	}

	// Step 2: build the query. Canonical name falls back to
	// in.TeamName (api-football team.name) if team_aliases row is
	// unresolved — the builder always emits the quoted canonical + a
	// derived abbreviation, so we always have something to search on.
	canonicalName := aliasesOut.CanonicalName
	if canonicalName == "" {
		canonicalName = in.TeamName
	}
	// Resolved aliases are DISCONNECTED (nil). The Wikipedia→Wikidata alias set
	// is contaminated (generic/junk/wrong-entity tokens: FC Cincinnati →
	// holdings/llc/knifey, Toronto FC → York-United york9) and measured
	// net-negative on a live match day — the junk OR terms crowd official clips
	// out of the live-search scroll budget (0 official WITH aliases → 6 WITHOUT
	// for Cincinnati). Canonical name + derived abbrev carry the team. The
	// resolver + team_aliases.aliases column stay in place but unused, pending a
	// Phase-2 teardown. See decisions.md 2026-08-16.
	query, err := ddiscovery.Build(in.PlayerName, canonicalName, nil)
	if err != nil {
		log.Warn("query builder rejected input", "err", err,
			"player", in.PlayerName, "canonical", canonicalName,
			"alias_count", len(aliasesOut.Aliases))
		if !cfgOut.ESPNEnabled {
			out.OutcomeClass = "empty_query"
			return finalizeEvent(ctx, in, out, log, cfgOut.FleetEnabled, eventUpdateContract, startedAt)
		}
	}

	// Step 3: the pipeline — a PRODUCER coroutine (the discovery search loop,
	// submitting each new candidate) running concurrently with the CONSUMER
	// (the serialized Selector queue: exact-byte ownership → hash → vision →
	// atomic placement). Temporal owns completion: the consumer returns when
	// search is done AND nothing is in flight — no idle timeout.
	terminalVideoFailures := workflow.GetVersion(ctx,
		ff002TerminalVideoFailuresChangeID,
		workflow.DefaultVersion,
		ff002TerminalVideoFailuresVersion,
	) != workflow.DefaultVersion
	preHashMD5Claim := workflow.GetVersion(ctx,
		ff022PreHashMD5ClaimChangeID,
		workflow.DefaultVersion,
		ff022PreHashMD5ClaimVersion,
	) != workflow.DefaultVersion
	durableCandidates := workflow.GetVersion(ctx,
		ff034CandidateDurabilityChangeID,
		workflow.DefaultVersion,
		ff034CandidateDurabilityVersion,
	) != workflow.DefaultVersion
	durableDownloadFailures := workflow.GetVersion(ctx,
		ff060DownloadFailureChangeID,
		workflow.DefaultVersion,
		ff060DownloadFailureVersion,
	) != workflow.DefaultVersion
	availabilityAwareSearch := workflow.GetVersion(ctx,
		ff061SearchAvailabilityChangeID,
		workflow.DefaultVersion,
		ff061SearchAvailabilityVersion,
	) != workflow.DefaultVersion
	preservePartialCandidates := workflow.GetVersion(ctx,
		ff038PartialCandidatesChangeID,
		workflow.DefaultVersion,
		ff038PartialCandidatesVersion,
	) != workflow.DefaultVersion && availabilityAwareSearch
	deferExactFollowerOutcomes := workflow.GetVersion(ctx,
		ff065ExactFollowerOutcomeChangeID,
		workflow.DefaultVersion,
		ff065ExactFollowerOutcomeVersion,
	) != workflow.DefaultVersion
	atomicPlacement := workflow.GetVersion(ctx,
		ff066AtomicPlacementChangeID,
		workflow.DefaultVersion,
		ff066AtomicPlacementVersion,
	) != workflow.DefaultVersion
	canonicalExactAliases := workflow.GetVersion(ctx,
		ff080CanonicalExactAliasChangeID,
		workflow.DefaultVersion,
		ff080CanonicalExactAliasVersion,
	) != workflow.DefaultVersion
	cadenceMetadata := workflow.GetVersion(ctx,
		ff082CadenceMetadataChangeID,
		workflow.DefaultVersion,
		ff082CadenceMetadataVersion,
	) != workflow.DefaultVersion
	variantEvidence := workflow.GetVersion(ctx,
		ff083VariantEvidenceChangeID,
		workflow.DefaultVersion,
		ff083VariantEvidenceVersion,
	) != workflow.DefaultVersion
	durableVisionFailures := workflow.GetVersion(ctx,
		ff087VisionFailureChangeID,
		workflow.DefaultVersion,
		ff087VisionFailureVersion,
	) != workflow.DefaultVersion
	// Placement payloads and alias redirects are history-owned. New executions
	// preserve other keepers when a candidate loses; replay retains old decisions.
	preserveIncumbentsOnLoss := workflow.GetVersion(ctx,
		ff092PreserveIncumbentsChangeID,
		workflow.DefaultVersion,
		ff092PreserveIncumbentsVersion,
	) != workflow.DefaultVersion
	durableValidation := workflow.GetVersion(ctx, ff093AcceptedValidationChangeID,
		workflow.DefaultVersion, ff093AcceptedValidationVersion) != workflow.DefaultVersion
	reversibleSelection := workflow.GetVersion(ctx, ff081ReversibleSelectionChangeID,
		workflow.DefaultVersion, ff081ReversibleSelectionVersion) != workflow.DefaultVersion
	mediaIdentity := workflow.GetVersion(ctx, mediaIdentityChangeID,
		workflow.DefaultVersion, mediaIdentityVersion) != workflow.DefaultVersion
	isolatedVision := workflow.GetVersion(ctx, visionTaskQueueChangeID,
		workflow.DefaultVersion, workflow.Version(1)) != workflow.DefaultVersion
	observationHistory := workflow.GetVersion(ctx, sharedVisionObservationChangeID,
		workflow.DefaultVersion, workflow.Version(1)) != workflow.DefaultVersion
	p := newPipeline(ctx, in, pipelineConfig{
		maxHamming: cfgOut.MaxHamming, minRun: cfgOut.MinRunFrames, maxGaps: cfgOut.MaxGapFrames,
		longMaxHamming: cfgOut.LongMaxHamming, longMinRun: cfgOut.LongMinRunFrames, longMaxGaps: cfgOut.LongMaxGapFrames,
		terminalVideoFailures:      terminalVideoFailures,
		preHashMD5Claim:            preHashMD5Claim,
		durableCandidates:          durableCandidates,
		durableDownloadFailures:    durableDownloadFailures,
		durableVisionFailures:      durableVisionFailures,
		deferExactFollowerOutcomes: deferExactFollowerOutcomes,
		atomicPlacement:            atomicPlacement,
		canonicalExactAliases:      canonicalExactAliases,
		cadenceMetadata:            cadenceMetadata,
		variantEvidence:            variantEvidence,
		preserveIncumbentsOnLoss:   preserveIncumbentsOnLoss,
		durableValidation:          durableValidation && atomicPlacement && variantEvidence,
		reversibleSelection:        reversibleSelection && atomicPlacement && variantEvidence && durableValidation && canonicalExactAliases && preserveIncumbentsOnLoss,
		eventUpdateContract:        eventUpdateContract,
		mediaIdentity:              mediaIdentity && atomicPlacement && variantEvidence && canonicalExactAliases,
		isolatedVision:             isolatedVision,
		startedAt:                  startedAt,
	}, log)

	// FF-007 recovery: a new execution after failed-only Workflow ID reuse
	// starts with empty workflow memory. Restore the live asset pool before any
	// candidate can reach dedup, then restore search/candidate ownership from
	// Postgres. Both activity results are recorded in this execution's history,
	// so replay remains deterministic. The version marker keeps histories that
	// started before FF-007 on their original command sequence; a replacement
	// execution has a fresh history and therefore takes the recovery branch.
	recoveryEnabled := workflow.GetVersion(ctx,
		ff007FailedRunRecoveryChangeID,
		workflow.DefaultVersion,
		ff007FailedRunRecoveryVersion,
	) != workflow.DefaultVersion
	restartSpanningSearchRetries := workflow.GetVersion(ctx,
		ff017BrowserRestartChangeID,
		workflow.DefaultVersion,
		ff017BrowserRestartVersion,
	) != workflow.DefaultVersion
	fixedSearchWindow := workflow.GetVersion(ctx,
		ff091SearchWindowChangeID, workflow.DefaultVersion, ff091SearchWindowVersion,
	) != workflow.DefaultVersion && recoveryEnabled
	workflowID := workflow.GetInfo(ctx).WorkflowExecution.ID
	var recoveryOut discoveryactivity.LoadEventRecoveryStateOutput
	// The marker precedes changed activity inputs. Older histories retain v1
	// commands even after new-natural-operation enablement changes.
	twitterLiveSearch := workflow.GetVersion(ctx, twitterLiveSearchChangeID,
		workflow.DefaultVersion, workflow.Version(1)) != workflow.DefaultVersion
	if recoveryEnabled {
		var assetsOut videoactivity.LoadEventAssetsOutput
		if err := workflow.ExecuteActivity(p.persistCtx,
			(*videoactivity.PersistActivities).LoadEventAssets,
			videoactivity.LoadEventAssetsInput{EventID: in.EventID, ConsistentSelection: p.reversibleSelection},
		).Get(p.persistCtx, &assetsOut); err != nil {
			return out, err
		}
		p.restoreAssets(assetsOut.Assets, assetsOut.ExactAliases)

		recoveryCtx := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
			StartToCloseTimeout: discoveryPGShortActivityTTL,
			RetryPolicy: &temporal.RetryPolicy{
				InitialInterval: time.Second, BackoffCoefficient: 2,
				MaximumAttempts: discoveryPGRetryAttempts,
			},
		})
		recoveryInput := discoveryactivity.LoadEventRecoveryStateInput{
			EventID: in.EventID, WorkflowType: "discovery", WorkflowID: workflowID,
		}
		if twitterAPIPageSearch {
			recoveryInput.LoadTwitterAPIState = true
		}
		if twitterLiveSearch && twitterAPIPageSearch {
			recoveryInput.LoadTwitterLiveState = true
			if cfgOut.TwitterAPIEnabled {
				recoveryInput.TwitterLivePolicy = cfgOut.TwitterLivePolicy
			}
		}
		if replaySearchSourcePinned {
			recoveryInput.LoadReplaySearchSource = true
		}
		if observationHistory {
			recoveryInput.LoadObservationState = true
			recoveryInput.ObservationPolicy = cfgOut.ObservationPolicy
		}
		if fixedSearchWindow {
			recoveryInput.SearchLookbackMinutes = cfgOut.MaxAgeMinutes
			if recoveryInput.SearchLookbackMinutes <= 0 {
				recoveryInput.SearchLookbackMinutes = 3
			}
		}
		if err := workflow.ExecuteActivity(recoveryCtx,
			(*discoveryactivity.Activities).LoadEventRecoveryState,
			recoveryInput,
		).Get(recoveryCtx, &recoveryOut); err != nil {
			return out, err
		}
	}
	if observationHistory && recoveryOut.ObservationPolicy != nil {
		if err := recoveryOut.ObservationPolicy.Validate(); err != nil {
			return out, fmt.Errorf("invalid recovered observation policy: %w", err)
		}
		if !recoveryEnabled || !p.durableCandidates || !p.preHashMD5Claim || !isolatedVision {
			return out, fmt.Errorf("observation reuse requires durable candidates and isolated vision")
		}
		p.observationPolicy = recoveryOut.ObservationPolicy
	}
	// A workflow input cannot authorize its own paid override. New histories
	// must agree with the exact prepared operation, including an omitted input
	// source when the stored operation has an explicit source. Old histories
	// retain their original recovery commands and cannot acquire a new override.
	if replaySearchSourcePinned && recoveryOut.ReplaySearchSource != in.ReplaySearchSource {
		return out, fmt.Errorf("replay search source differs from prepared operation")
	}
	if in.ReplaySearchSource != discoverycontract.ReplaySearchSourceConfigured &&
		(!replaySearchSourcePinned || !twitterAPIPageSearch || !recoveryEnabled || recoveryOut.SuppressDiscovery) {
		return out, fmt.Errorf("replay search override requires prepared search recovery and API history support")
	}
	var searchWindow *twittercontract.SearchWindow
	if fixedSearchWindow {
		if recoveryOut.Window == nil {
			return out, fmt.Errorf("fixed search window missing from recovery")
		}
		if err := recoveryOut.Window.Validate(); err != nil {
			return out, err
		}
		window := *recoveryOut.Window
		window.AllowSeenStop = false // Failed-run recovery never trusts partial-scan exclusions.
		searchWindow = &window
	}
	useTwitterAPI := twitterAPIPageSearch && (cfgOut.TwitterAPIEnabled || recoveryOut.TwitterAPI != nil || recoveryOut.TwitterLive != nil ||
		in.ReplaySearchSource == discoverycontract.ReplaySearchSourceTwitterAPI)
	if useTwitterAPI {
		cfgOut.FleetEnabled = false
		instanceAddr = ""
		// Old histories retain their exact query commands. New executions may
		// narrow fresh API searches, but replacement runs must keep the query
		// already bound to a paid cursor and cumulative acquisition state.
		if query != "" && workflow.GetVersion(ctx, twitterNativeVideoQueryChangeID,
			workflow.DefaultVersion, workflow.Version(1)) != workflow.DefaultVersion {
			switch {
			case recoveryOut.TwitterLive != nil:
				query = recoveryOut.TwitterLive.BaseQuery
			case recoveryOut.TwitterAPI != nil:
				query = recoveryOut.TwitterAPI.Query
			default:
				query, err = ddiscovery.BuildNativeVideo(in.PlayerName, canonicalName, nil)
				if err != nil {
					return out, err
				}
			}
		}
	}
	log.Info("query built", "query", query, "length", len(query))

	// Exclusions are now durable across failed executions, not only replay of
	// one execution. Pending candidates are the crash window between Store and
	// terminal outcome; re-drive them once. Terminal candidates only exclude.
	excludeURLs := make([]string, 0, len(recoveryOut.Candidates)+64)
	seenTweetIDs := make(map[string]struct{}, len(recoveryOut.Candidates)+64)
	for _, candidate := range recoveryOut.Candidates {
		tweetURL := candidate.TweetURL
		if durableCandidates {
			tweetURL = candidate.Evidence.TweetURL
		}
		if tweetURL == "" {
			continue
		}
		seenTweetIDs[tweetURL] = struct{}{}
		excludeURLs = append(excludeURLs, tweetURL)
		if durableCandidates {
			switch candidate.State {
			case ddiscovery.CandidateObserved, ddiscovery.CandidateInFlight:
				if p.observationPolicy != nil && candidate.ObservationBinding != nil {
					if err := p.restoreObservationCandidate(candidate); err != nil {
						return out, err
					}
				} else {
					p.spawnCandidate(ctx, candidate.Evidence, true)
				}
			case ddiscovery.CandidateTerminal:
				// Terminal candidates only seed the exclusion set.
			default:
				return out, fmt.Errorf("candidate %s has unknown recovery state %q", tweetURL, candidate.State)
			}
		} else if candidate.Pending {
			p.spawnCandidate(ctx, discoverycontract.CandidateEvidence{
				EventID: in.EventID, FixtureID: in.FixtureID, TweetURL: tweetURL,
			}, true)
		}
	}
	out.CandidatesFound = len(recoveryOut.Candidates)
	out.AttemptsRun = recoveryOut.AttemptsCompleted
	out.UnavailableAttempts = recoveryOut.UnavailableAttempts
	out.LastSearchState = recoveryOut.LastSearchState

	// The recorded config and version marker leave older histories on exactly
	// their original X-only command sequence. Each producer owns a separate
	// budget; neither source's failure closes intake while the other is active.
	espnEnabled := cfgOut.ESPNEnabled && workflow.GetVersion(ctx,
		"source-neutral-espn-candidates", workflow.DefaultVersion, 1) != workflow.DefaultVersion
	producersRemaining := 1
	if espnEnabled {
		producersRemaining++
	}
	var discoveryErr error
	finishProducer := func(err error) {
		if discoveryErr == nil {
			discoveryErr = err
		}
		producersRemaining--
		if producersRemaining == 0 {
			p.finishSearch(discoveryErr)
		}
	}
	if espnEnabled {
		workflow.Go(ctx, func(gctx workflow.Context) {
			if recoveryOut.SuppressDiscovery {
				finishProducer(nil)
				return
			}
			finishProducer(p.discoverESPN(gctx, cfgOut, recoveryOut.ESPNPollsCompleted, seenTweetIDs, &out))
		})
	}

	workflow.Go(ctx, func(gctx workflow.Context) {
		var producerErr error
		defer func() {
			finishProducer(producerErr)
		}()
		if query == "" || recoveryOut.SuppressDiscovery {
			return
		}
		if useTwitterAPI {
			if twitterLiveSearch && (recoveryOut.TwitterLive != nil || recoveryOut.TwitterLivePolicy != nil) {
				producerErr = p.discoverTwitterLive(gctx, recoveryOut, query, searchWindow, seenTweetIDs, &out)
				return
			}
			producerErr = p.discoverTwitterAPI(gctx, cfgOut, recoveryOut, query, searchWindow, seenTweetIDs, &out)
			return
		}

		searchRetry := &temporal.RetryPolicy{
			InitialInterval:    2 * time.Second,
			BackoffCoefficient: 2,
			MaximumAttempts:    3,
		}
		if restartSpanningSearchRetries {
			searchRetry.InitialInterval = twitterSearchRetryInitial
			searchRetry.MaximumInterval = twitterSearchRetryMaximum
			searchRetry.MaximumAttempts = twitterSearchRetryAttempts
		}
		if availabilityAwareSearch {
			// FF-061 owns retry cadence at the workflow level. One physical
			// browser probe produces one classified observation; nested activity
			// retries would multiply X traffic and hide the outage state.
			searchRetry.MaximumAttempts = 1
		}
		searchOptions := workflow.WithActivityOptions(gctx, workflow.ActivityOptions{
			StartToCloseTimeout: cfgOut.QueryTimeout,
			HeartbeatTimeout:    30 * time.Second,
			RetryPolicy:         searchRetry,
		})
		storeOptions := workflow.WithActivityOptions(gctx, workflow.ActivityOptions{
			StartToCloseTimeout: discoveryPGShortActivityTTL,
			RetryPolicy:         &temporal.RetryPolicy{InitialInterval: time.Second, BackoffCoefficient: 2, MaximumAttempts: discoveryPGRetryAttempts},
		})
		recordProgress := func(
			completedAttempts int,
			unavailableAttempts int,
			state twittercontract.ResultState,
			evidence *twittercontract.SearchEvidence,
		) error {
			return workflow.ExecuteActivity(storeOptions,
				(*discoveryactivity.Activities).RecordDiscoveryProgress,
				discoveryactivity.RecordDiscoveryProgressInput{
					EventID: in.EventID, WorkflowType: "discovery", WorkflowID: workflowID,
					Attempt: completedAttempts, UnavailableAttempts: unavailableAttempts,
					LastSearchState: state, LastSearchEvidence: evidence,
					Window: searchWindow,
				},
			).Get(storeOptions, nil)
		}

		// Candidate durability is independent of scan availability. Keep this
		// path shared so partial and complete observations use the same launch,
		// persistence and retry rules without changing legacy command order.
		processCandidates := func(searchOut discoveryactivity.SearchTweetsOutput, attempt int) error {
			var observed []discoverycontract.CandidateEvidence
			for _, v := range searchOut.Videos {
				if v.TweetURL == "" {
					continue
				}
				if _, dup := seenTweetIDs[v.TweetURL]; dup {
					continue
				}
				seenTweetIDs[v.TweetURL] = struct{}{}
				excludeURLs = append(excludeURLs, v.TweetURL)

				evidence := discoverycontract.CandidateEvidence{
					EventID: in.EventID, FixtureID: in.FixtureID, SearchAttempt: attempt,
					Query: query, TweetURL: v.TweetURL, TweetText: v.TweetText,
					VideoPageURL: v.VideoPageURL, DurationSeconds: v.DurationSeconds,
					Username: v.Username, AgeMinutesAtDiscovery: v.AgeMinutes,
				}
				if durableCandidates {
					observed = append(observed, evidence)
					out.CandidatesFound++
					continue
				}

				var storeOut discoveryactivity.StoreCandidateOutput
				if err := workflow.ExecuteActivity(storeOptions,
					(*discoveryactivity.Activities).StoreCandidate,
					evidence).Get(storeOptions, &storeOut); err != nil {
					if temporal.IsCanceledError(err) {
						return err
					}
					log.Warn("StoreCandidate failed", "tweet_url", v.TweetURL, "err", err)
				} else if storeOut.Inserted {
					out.CandidatesFound++
				}
				p.spawnCandidate(gctx, evidence, false)
			}

			if durableCandidates && len(observed) > 0 {
				// Start every clip before awaiting observation persistence. The
				// consumer's terminal UPSERT carries the complete evidence too.
				for _, evidence := range observed {
					p.spawnCandidate(gctx, evidence, false)
				}
				storeFutures := make([]workflow.Future, 0, len(observed))
				storeStartedAt := make([]time.Time, 0, len(observed))
				for _, evidence := range observed {
					storeStartedAt = append(storeStartedAt, workflow.Now(gctx))
					storeFutures = append(storeFutures, workflow.ExecuteActivity(storeOptions,
						(*discoveryactivity.Activities).StoreCandidate, evidence))
				}
				var observationErr error
				for i, future := range storeFutures {
					var storeOut discoveryactivity.StoreCandidateOutput
					if err := future.Get(storeOptions, &storeOut); err != nil {
						p.logCandidatePhase(observed[i].TweetURL, "observation_persist", "failed", storeStartedAt[i])
						if temporal.IsCanceledError(err) {
							return err
						}
						log.Warn("StoreCandidate failed", "tweet_url", observed[i].TweetURL, "err", err)
						if observationErr == nil {
							observationErr = fmt.Errorf("persist observed candidate %s: %w", observed[i].TweetURL, err)
						}
					} else {
						p.logCandidatePhase(observed[i].TweetURL, "observation_persist", "passed", storeStartedAt[i],
							"inserted", storeOut.Inserted)
					}
				}
				// A replacement run must repeat the uncheckpointed search while
				// already-launched work drains to durable terminal outcomes.
				if observationErr != nil {
					return observationErr
				}
			}
			return nil
		}

		maxUnavailableAttempts := cfgOut.MaxUnavailableAttempts
		if maxUnavailableAttempts <= 0 {
			maxUnavailableAttempts = cfgOut.MaxAttempts
		}
		attempt := recoveryOut.AttemptsCompleted + 1
		unavailableAttempts := recoveryOut.UnavailableAttempts
		if availabilityAwareSearch && unavailableAttempts >= maxUnavailableAttempts {
			out.SearchOutageExhausted = true
		}
		for attempt <= cfgOut.MaxAttempts &&
			(!availabilityAwareSearch || unavailableAttempts < maxUnavailableAttempts) {
			var searchOut discoveryactivity.SearchTweetsOutput
			searchStartedAt := workflow.Now(gctx)
			searchInput := discoveryactivity.SearchTweetsInput{
				EventID: in.EventID, FixtureID: in.FixtureID, Query: query,
				ExcludeURLs: excludeURLs, MaxAgeMinutes: cfgOut.MaxAgeMinutes,
				InstanceAddr: instanceAddr,
			}
			if searchWindow != nil {
				applied := *searchWindow
				searchInput.Window = &applied
				searchInput.MaxAgeMinutes = 0
			}
			searchErr := workflow.ExecuteActivity(searchOptions,
				(*discoveryactivity.Activities).SearchTweets,
				searchInput).Get(searchOptions, &searchOut)
			if availabilityAwareSearch && searchErr != nil {
				if classified, ok := classifiedSearchFailure(searchErr); ok {
					searchOut = classified
				}
			}
			searchOutcome := "passed"
			resultState := searchOut.ResultState
			usableObservation := searchErr == nil
			if availabilityAwareSearch {
				switch {
				case searchErr != nil:
					if !resultState.Known() {
						resultState = twittercontract.ResultUnknownTimeout
						searchOut.Evidence.TimelineFailure = "activity_error"
					}
					usableObservation = false
				case resultState == "":
					// Rolling deploy compatibility: an older browser service has
					// no result_state. Its historical feed_timeout is unavailable;
					// every other successful shape remains a usable observation.
					if searchOut.StopReason == "feed_timeout" {
						resultState = twittercontract.ResultUnknownTimeout
						usableObservation = false
					} else {
						resultState = twittercontract.ResultRendered
						usableObservation = true
					}
				default:
					usableObservation = resultState.Usable()
				}
				if !usableObservation {
					searchOutcome = "unavailable"
				}
				out.LastSearchState = resultState
			}
			if searchErr != nil {
				if !availabilityAwareSearch {
					searchOutcome = "failed"
				}
				if temporal.IsCanceledError(searchErr) {
					searchOutcome = "canceled"
				}
			}
			searchFinishedAt := workflow.Now(gctx)
			if searchWindow != nil {
				nextState := resultState
				if searchErr != nil || !usableObservation {
					nextState = twittercontract.ResultUnknownTimeout
				}
				next := searchWindow.After(nextState, searchOut.StopReason)
				searchWindow = &next
			}
			emitWorkflowMeasurement(log, vocabulary.ActionEventSearchMeasured,
				"event search attempt measured",
				"event_id", in.EventID,
				"fixture_id", in.FixtureID,
				"attempt", attempt,
				"unavailable_attempts", unavailableAttempts,
				"outcome", searchOutcome,
				"result_state", resultState,
				"duration_ms", elapsedMilliseconds(searchStartedAt, searchFinishedAt),
				"event_elapsed_ms", elapsedMilliseconds(startedAt, searchFinishedAt),
				"max_age_minutes", searchInput.MaxAgeMinutes,
				"search_window", searchInput.Window,
				"next_allow_seen_stop", searchWindow != nil && searchWindow.AllowSeenStop,
				"videos_returned", searchOut.Count,
				"stop_reason", searchOut.StopReason,
				"scrolls", searchOut.Scrolls,
				"initial_articles", searchOut.InitialArticles,
				"tweets_parsed", searchOut.TweetsParsed,
				"video_tweets", searchOut.VideoTweets,
				"timeline", searchOut.Evidence.Timeline)
			if searchErr != nil && temporal.IsCanceledError(searchErr) {
				producerErr = searchErr
				return
			}
			if preservePartialCandidates && !usableObservation {
				// A classified failure can still carry candidates extracted
				// before pagination failed. Persist them before checkpointing
				// the unavailable probe or exhausting its budget.
				if err := processCandidates(searchOut, attempt); err != nil {
					producerErr = err
					return
				}
			}
			if availabilityAwareSearch && !usableObservation {
				unavailableAttempts++
				out.UnavailableAttempts = unavailableAttempts
				log.Warn("Twitter search unavailable; logical attempt preserved",
					"attempt", attempt,
					"unavailable_attempts", unavailableAttempts,
					"max_unavailable_attempts", maxUnavailableAttempts,
					"result_state", resultState,
					"stop_reason", searchOut.StopReason,
					"err", searchErr)
				if recoveryEnabled {
					if err := recordProgress(
						attempt-1, unavailableAttempts, resultState, &searchOut.Evidence,
					); err != nil {
						producerErr = err
						return
					}
				}
				if unavailableAttempts >= maxUnavailableAttempts {
					out.SearchOutageExhausted = true
					break
				}
				if err := workflow.Sleep(gctx, cfgOut.AttemptSpacing); err != nil {
					producerErr = err
					return
				}
				continue
			}
			if searchErr != nil {
				log.Warn("SearchTweets attempt failed", "attempt", attempt, "err", searchErr)
			} else {
				if err := processCandidates(searchOut, attempt); err != nil {
					producerErr = err
					return
				}
				log.Info("attempt complete", "attempt", attempt, "videos_returned", searchOut.Count,
					"cumulative_candidates", out.CandidatesFound, "stop_reason", searchOut.StopReason)
			}
			if recoveryEnabled {
				var state twittercontract.ResultState
				var evidence *twittercontract.SearchEvidence
				var unavailable int
				if availabilityAwareSearch {
					state = resultState
					evidence = &searchOut.Evidence
					unavailable = unavailableAttempts
				}
				if err := recordProgress(attempt, unavailable, state, evidence); err != nil {
					producerErr = err
					return
				}
			}
			out.AttemptsRun = attempt
			attempt++
			if attempt <= cfgOut.MaxAttempts {
				if err := workflow.Sleep(gctx, cfgOut.AttemptSpacing); err != nil {
					producerErr = err
					return
				}
			}
		}
	})

	// The consumer propagates cancellation instead of repeatedly awaiting an
	// already-canceled context. That tight loop caused FF-015's Temporal
	// deadlock detector failures.
	if err := p.run(); err != nil {
		if observationHistory && p.observationPolicy != nil && temporal.IsCanceledError(err) {
			if cleanupErr := p.cancelObservationCandidates(); cleanupErr != nil {
				return out, cleanupErr
			}
		}
		return out, err
	}

	// Live assets only — supersede removes losers from p.assets, so this is the
	// surviving count (verified+unverified are cumulative promote counts, which
	// now over-count by the number superseded).
	out.AssetsKept = len(p.assets)
	switch {
	case out.AssetsKept > 0:
		out.OutcomeClass = "assets_surfaced"
	case p.spawned > 0:
		out.OutcomeClass = "candidates_no_assets"
	case out.SearchOutageExhausted:
		out.OutcomeClass = "twitter_unavailable"
	default:
		out.OutcomeClass = "no_candidates"
	}
	log.Info("event pipeline complete",
		"spawned", p.spawned, "passed", p.passed, "duplicates", p.duplicates,
		"verified", p.verified, "unverified", p.unverified, "superseded", p.superseded,
		"assets_kept", out.AssetsKept, "rejected", p.rejectedClips, "failed", p.failed,
		"unavailable_attempts", out.UnavailableAttempts,
		"search_outage_exhausted", out.SearchOutageExhausted)
	return finalizeEvent(ctx, in, out, log, cfgOut.FleetEnabled, eventUpdateContract, startedAt)
}

// classifiedSearchFailure extracts the bounded FF-061 observation carried by
// a retryable activity error. Pre-FF-061 histories still retry that error;
// availability-aware histories use one activity call and account for it here.
func classifiedSearchFailure(err error) (discoveryactivity.SearchTweetsOutput, bool) {
	var applicationErr *temporal.ApplicationError
	if !errors.As(err, &applicationErr) ||
		applicationErr.Type() != discoveryactivity.SearchUnavailableErrorType ||
		!applicationErr.HasDetails() {
		return discoveryactivity.SearchTweetsOutput{}, false
	}
	var out discoveryactivity.SearchTweetsOutput
	if err := applicationErr.Details(&out); err != nil || !out.ResultState.Known() {
		return discoveryactivity.SearchTweetsOutput{}, false
	}
	return out, true
}

// finalizeEvent is the exit ramp — marks the
// event_downstream_workflows row completed with the outcome_class,
// returns the workflow output. Called from every exit path so the
// checklist row always transitions to completed.
func finalizeEvent(
	ctx workflow.Context,
	in EventWorkflowInput,
	out EventWorkflowOutput,
	logger log.Logger,
	fleetEnabled bool,
	eventUpdateContract bool,
	startedAt time.Time,
) (EventWorkflowOutput, error) {
	actCtx := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		StartToCloseTimeout: discoveryPGShortActivityTTL,
		RetryPolicy: &temporal.RetryPolicy{
			InitialInterval:    time.Second,
			BackoffCoefficient: 2,
			MaximumAttempts:    discoveryPGRetryAttempts,
		},
	})
	var completeOut discoveryactivity.MarkDownstreamCompleteOutput
	if err := workflow.ExecuteActivity(actCtx,
		(*discoveryactivity.Activities).MarkDownstreamComplete,
		discoveryactivity.MarkDownstreamCompleteInput{
			EventID:      in.EventID,
			WorkflowType: "discovery",
			WorkflowID:   workflow.GetInfo(ctx).WorkflowExecution.ID,
			OutcomeClass: out.OutcomeClass,
		}).Get(actCtx, &completeOut); err != nil {
		logger.Warn("MarkDownstreamComplete failed", "err", err)
		return out, err
	}
	if eventUpdateContract {
		publishEventUpdate(ctx, actCtx, logger, in, "", "completion", startedAt, true)
	}

	// #160: release this event's Firefox instance on normal completion.
	// Best-effort — the row is already marked complete, and the reaper
	// sweeps an orphan, so a failed release must not fail the event.
	// No-op when the fleet is disabled (ReleaseFirefox short-circuits on a
	// nil Fleet). The VAR-cancel + pre-trigger-decay releases live on the
	// monitor side (a cancelled workflow never reaches here).
	if fleetEnabled {
		relCtx := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
			StartToCloseTimeout: discoveryPGShortActivityTTL,
			RetryPolicy: &temporal.RetryPolicy{
				InitialInterval:    time.Second,
				BackoffCoefficient: 2,
				MaximumAttempts:    discoveryPGRetryAttempts,
			},
		})
		if err := workflow.ExecuteActivity(relCtx, "ReleaseFirefox",
			fleetactivity.ReleaseFirefoxInput{EventID: in.EventID}).Get(relCtx, nil); err != nil {
			logger.Warn("ReleaseFirefox failed (reaper will sweep)", "event_id", in.EventID, "err", err)
		}
	}

	out.Completed = true
	finishedAt := workflow.Now(ctx)
	emitWorkflowMeasurement(logger, vocabulary.ActionEventLifecycleMeasured,
		"event workflow completion measured",
		"event_id", in.EventID,
		"fixture_id", in.FixtureID,
		"phase", "workflow_complete",
		"outcome", out.OutcomeClass,
		"duration_ms", elapsedMilliseconds(startedAt, finishedAt),
		"first_seen_to_complete_ms", elapsedMilliseconds(in.FirstSeenAt, finishedAt))
	logger.Info("EventWorkflow finished",
		"event_id", in.EventID,
		"attempts_run", out.AttemptsRun,
		"candidates_found", out.CandidatesFound,
		"outcome", out.OutcomeClass,
	)
	return out, nil
}
