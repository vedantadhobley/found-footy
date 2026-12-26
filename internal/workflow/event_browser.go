// Browser discovery owns its operation's Firefox lifetime independently of
// ESPN and video processing. The scan loop preserves the legacy command order.
package workflow

import (
	"fmt"
	"time"

	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"

	discoveryactivity "github.com/vedantadhobley/found-footy/internal/activity/discovery"
	fleetactivity "github.com/vedantadhobley/found-footy/internal/activity/fleet"
	discoverycontract "github.com/vedantadhobley/found-footy/internal/contract/discovery"
	twittercontract "github.com/vedantadhobley/found-footy/internal/contract/twittersearch"
	"github.com/vedantadhobley/found-footy/internal/observability/vocabulary"
)

const browserOwnershipChangeID = "ff-109-browser-ownership-v1"
const browserResolutionChangeID = "ff-089-browser-public-files-v1"

const browserMediaChangeID = "ff-089-attributed-browser-media-v1"

// sameBrowserAttribution forbids a recheck from erasing or changing known IDs.
func sameBrowserAttribution(first, next *discoverycontract.BrowserMedia) bool {
	if first == nil {
		return true
	}
	return next != nil && (first.MediaID == "" || first.MediaID == next.MediaID) &&
		(first.SourceStatusID == "" || first.SourceStatusID == next.SourceStatusID)
}

// browserScan carries recorded compatibility choices and the per-event exclusion set.
type browserScan struct {
	query, address                                  string
	window                                          *twittercontract.SearchWindow
	exclude                                         []string
	seen                                            map[string]struct{}
	unresolved                                      map[string]discoverycontract.CandidateEvidence
	dedicated, owned                                bool
	restartRetries, availability, partial, recovery bool
}

// browserPermalink identifies a strictly tweet-only result, never another
// provider's native reference or a direct file.
func browserPermalink(e discoverycontract.CandidateEvidence) bool {
	id := discoverycontract.TwitterTweetID(e.TweetURL)
	return id != "" && e.Reference == nil && e.VideoPageURL == discoverycontract.TwitterTweetURL(id)
}

// browserRechecks preserves the deterministic exclusion order across replay.
// A repeat remains a seen post for scrolling and is never another candidate.
func browserRechecks(excluded []string, pending map[string]discoverycontract.CandidateEvidence) []string {
	if len(pending) == 0 {
		return nil
	}
	urls := make([]string, 0, len(pending))
	for _, u := range excluded {
		if _, ok := pending[u]; ok {
			urls = append(urls, u)
		}
	}
	return urls
}

// browserRefusal distinguishes explicit upstream restrictions from navigation failures.
func browserRefusal(state twittercontract.ResultState, evidence twittercontract.SearchEvidence) bool {
	return state == twittercontract.ResultLogin || evidence.AccountStopped ||
		twittercontract.RefusesAccount(evidence.TimelineStatus)
}

// browserWorkRemaining avoids acquiring again after a final checkpoint whose
// end receipt was lost. Recovery also respects a recorded provider refusal.
func browserWorkRemaining(cfg discoveryactivity.GetDiscoveryConfigOutput, state discoveryactivity.LoadEventRecoveryStateOutput) bool {
	limit := cfg.MaxUnavailableAttempts
	if limit <= 0 {
		limit = cfg.MaxAttempts
	}
	return state.AttemptsCompleted < cfg.MaxAttempts && state.UnavailableAttempts < limit &&
		!browserRefusal(state.LastSearchState, state.LastSearchEvidence)
}

// discoverBrowser waits for durable observations and progress before retiring
// the browser. A failed producer leaves its outstanding work recoverable.
func (p *pipeline) discoverBrowser(ctx workflow.Context, cfg discoveryactivity.GetDiscoveryConfigOutput,
	state discoveryactivity.LoadEventRecoveryStateOutput, scan browserScan, out *EventWorkflowOutput,
) error {
	if !scan.owned {
		return p.scanBrowser(ctx, cfg, state, scan, "", out)
	}
	owner := discoverycontract.BrowserOwner{EventID: p.in.EventID, WorkflowID: workflow.GetInfo(ctx).WorkflowExecution.ID}
	var id string
	if err := ctx.Err(); err != nil {
		return err
	}
	if scan.query != "" && browserWorkRemaining(cfg, state) {
		acquire := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
			StartToCloseTimeout: 45 * time.Second, ScheduleToCloseTimeout: 95 * time.Second,
			RetryPolicy: &temporal.RetryPolicy{MaximumAttempts: 2, InitialInterval: time.Second},
		})
		var target fleetactivity.ProvisionFirefoxOutput
		if err := workflow.ExecuteActivity(acquire, "ProvisionFirefox", fleetactivity.ProvisionFirefoxInput{
			EventID: owner.EventID, WorkflowID: owner.WorkflowID,
		}).Get(acquire, &target); err != nil {
			return err
		}
		id = target.ContainerID
		if id == "" {
			return fmt.Errorf("browser operation did not acquire a container")
		}
		if err := p.scanBrowser(ctx, cfg, state, scan, id, out); err != nil {
			return err
		}
	} else if state.AttemptsCompleted < cfg.MaxAttempts && state.UnavailableAttempts > 0 {
		out.SearchOutageExhausted = true
	}

	end := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		StartToCloseTimeout: discoveryPGShortActivityTTL,
		RetryPolicy:         &temporal.RetryPolicy{InitialInterval: time.Second, MaximumAttempts: discoveryPGRetryAttempts},
	})
	if err := workflow.ExecuteActivity(end, (*discoveryactivity.Activities).EndBrowserSearch,
		discoveryactivity.EndBrowserSearchInput{Owner: owner, Attempts: out.AttemptsRun, Unavailable: out.UnavailableAttempts},
	).Get(end, nil); err != nil {
		return err
	}
	releaseBrowser(ctx, owner, id)
	return nil
}

// releaseBrowser bounds teardown even on a disconnected cancellation context.
// A failed release after the end receipt belongs to the existing reaper.
func releaseBrowser(ctx workflow.Context, owner discoverycontract.BrowserOwner, id string) {
	release := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		StartToCloseTimeout: 12 * time.Second, ScheduleToCloseTimeout: 26 * time.Second,
		RetryPolicy: &temporal.RetryPolicy{MaximumAttempts: 2, InitialInterval: time.Second},
	})
	if err := workflow.ExecuteActivity(release, "ReleaseFirefox", fleetactivity.ReleaseFirefoxInput{
		EventID: owner.EventID, WorkflowID: owner.WorkflowID, ContainerID: id,
	}).Get(release, nil); err != nil {
		workflow.GetLogger(ctx).Warn("browser release failed; reaper will reconcile", "workflow_id", owner.WorkflowID, "err", err)
	}
}

// scanBrowser preserves local timestamp filtering, seen-stop and independent
// usable and unavailable probe budgets. Only the caller may acquire a target.
func (p *pipeline) scanBrowser(gctx workflow.Context, cfgOut discoveryactivity.GetDiscoveryConfigOutput,
	recoveryOut discoveryactivity.LoadEventRecoveryStateOutput, scan browserScan, containerID string, out *EventWorkflowOutput,
) error {
	in, log, startedAt := p.in, p.log, p.startedAt
	workflowID := workflow.GetInfo(gctx).WorkflowExecution.ID
	searchWindow, excludeURLs := scan.window, scan.exclude
	searchRetry := &temporal.RetryPolicy{
		InitialInterval:    2 * time.Second,
		BackoffCoefficient: 2,
		MaximumAttempts:    3,
	}
	if scan.restartRetries {
		searchRetry.InitialInterval = twitterSearchRetryInitial
		searchRetry.MaximumInterval = twitterSearchRetryMaximum
		searchRetry.MaximumAttempts = twitterSearchRetryAttempts
	}
	if scan.availability {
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
			if scan.unresolved != nil {
				v.VideoPageURL = discoverycontract.BrowserVideoPage(v.TweetURL, v.VideoPageURL)
				if v.VideoPageURL == "" {
					continue
				}
			}
			if _, dup := scan.seen[v.TweetURL]; dup {
				first, waiting := scan.unresolved[v.TweetURL]
				if _, _, _, ok := discoverycontract.TwitterRendition(v.TweetURL, v.VideoPageURL); waiting && ok {
					if p.browserFiles != nil {
						if !sameBrowserAttribution(first.BrowserMedia, v.Media) {
							log.Warn("browser recheck lacks consistent media attribution")
							continue
						}
						first.BrowserMedia = v.Media
					}
					// Never replace the first observation's identity, text or time.
					first.VideoPageURL, first.DurationSeconds = v.VideoPageURL, v.DurationSeconds
					first.BrowserWorkflowID = workflowID
					observed = append(observed, first)
					delete(scan.unresolved, v.TweetURL)
				}
				continue
			}
			scan.seen[v.TweetURL] = struct{}{}
			excludeURLs = append(excludeURLs, v.TweetURL)

			evidence := discoverycontract.CandidateEvidence{
				EventID: in.EventID, FixtureID: in.FixtureID, SearchAttempt: attempt,
				Query: scan.query, TweetURL: v.TweetURL, TweetText: v.TweetText,
				VideoPageURL: v.VideoPageURL, DurationSeconds: v.DurationSeconds,
				Username: v.Username, AgeMinutesAtDiscovery: v.AgeMinutes,
			}
			if p.browserFiles != nil {
				evidence.BrowserMedia = v.Media
			}
			if p.durableCandidates {
				if scan.unresolved != nil && browserPermalink(evidence) {
					evidence.BrowserWorkflowID = workflowID
				}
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

		if p.durableCandidates && len(observed) > 0 {
			// First-sighting files launch immediately. A later file must
			// replace its pending permalink durably before download.
			for _, evidence := range observed {
				if evidence.BrowserWorkflowID == "" {
					p.spawnCandidate(gctx, evidence, false)
					continue
				}
				waiting := browserPermalink(evidence)
				_, seenInRun := p.timings[evidence.TweetURL]
				// Start file latency on resolution, not minutes earlier when
				// the post had no file. Preserve the original attempt number.
				p.timings[evidence.TweetURL] = candidateTiming{
					observedAt: workflow.Now(gctx), searchAttempt: evidence.SearchAttempt,
					recovered: !waiting && !seenInRun,
				}
				if waiting {
					// Only a subsequent scan can upgrade a first sighting.
					// Never race two writes for this key in one activity batch.
					scan.unresolved[evidence.TweetURL] = evidence
				}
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
					if e := observed[i]; e.BrowserWorkflowID != "" && !browserPermalink(e) {
						e.BrowserWorkflowID = ""
						p.spawnCandidate(gctx, e, false)
					}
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
	if scan.availability && unavailableAttempts >= maxUnavailableAttempts {
		out.SearchOutageExhausted = true
	}
	for attempt <= cfgOut.MaxAttempts &&
		(!scan.availability || unavailableAttempts < maxUnavailableAttempts) {
		var searchOut discoveryactivity.SearchTweetsOutput
		searchStartedAt := workflow.Now(gctx)
		searchInput := discoveryactivity.SearchTweetsInput{
			EventID: in.EventID, FixtureID: in.FixtureID, Query: scan.query,
			ExcludeURLs: excludeURLs, MaxAgeMinutes: cfgOut.MaxAgeMinutes,
			RecheckURLs:        browserRechecks(excludeURLs, scan.unresolved),
			InstanceAddr:       scan.address,
			RequireEventTarget: scan.dedicated,
			AllowSharedMedia:   p.browserFiles != nil,
		}
		if scan.owned {
			searchInput.WorkflowID, searchInput.ContainerID = workflowID, containerID
		}
		if searchWindow != nil {
			applied := *searchWindow
			searchInput.Window = &applied
			searchInput.MaxAgeMinutes = 0
		}
		searchErr := workflow.ExecuteActivity(searchOptions,
			(*discoveryactivity.Activities).SearchTweets,
			searchInput).Get(searchOptions, &searchOut)
		if scan.availability && searchErr != nil {
			if classified, ok := classifiedSearchFailure(searchErr); ok {
				searchOut = classified
			}
		}
		searchOutcome := "passed"
		resultState := searchOut.ResultState
		usableObservation := searchErr == nil
		if scan.availability {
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
			// A partially rendered page may also carry a provider refusal.
			// Retain its candidates, but never issue another probe for this operation.
			if scan.owned && browserRefusal(resultState, searchOut.Evidence) {
				usableObservation = false
			}
			if !usableObservation {
				searchOutcome = "unavailable"
			}
			out.LastSearchState = resultState
		}
		if searchErr != nil {
			if !scan.availability {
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
			return searchErr
		}
		if scan.partial && !usableObservation {
			// A classified failure can still carry candidates extracted
			// before pagination failed. Persist them before checkpointing
			// the unavailable probe or exhausting its budget.
			if err := processCandidates(searchOut, attempt); err != nil {
				return err
			}
		}
		if scan.availability && !usableObservation {
			unavailableAttempts++
			out.UnavailableAttempts = unavailableAttempts
			log.Warn("Twitter search unavailable; logical attempt preserved",
				"attempt", attempt,
				"unavailable_attempts", unavailableAttempts,
				"max_unavailable_attempts", maxUnavailableAttempts,
				"result_state", resultState,
				"stop_reason", searchOut.StopReason,
				"err", searchErr)
			if scan.recovery {
				if err := recordProgress(
					attempt-1, unavailableAttempts, resultState, &searchOut.Evidence,
				); err != nil {
					return err
				}
			}
			if unavailableAttempts >= maxUnavailableAttempts || (scan.owned && browserRefusal(resultState, searchOut.Evidence)) {
				out.SearchOutageExhausted = true
				break
			}
			if err := workflow.Sleep(gctx, cfgOut.AttemptSpacing); err != nil {
				return err
			}
			continue
		}
		if searchErr != nil {
			log.Warn("SearchTweets attempt failed", "attempt", attempt, "err", searchErr)
		} else {
			if err := processCandidates(searchOut, attempt); err != nil {
				return err
			}
			log.Info("attempt complete", "attempt", attempt, "videos_returned", searchOut.Count,
				"cumulative_candidates", out.CandidatesFound, "stop_reason", searchOut.StopReason)
		}
		if scan.recovery {
			var state twittercontract.ResultState
			var evidence *twittercontract.SearchEvidence
			var unavailable int
			if scan.availability {
				state = resultState
				evidence = &searchOut.Evidence
				unavailable = unavailableAttempts
			}
			if err := recordProgress(attempt, unavailable, state, evidence); err != nil {
				return err
			}
		}
		out.AttemptsRun = attempt
		attempt++
		if attempt <= cfgOut.MaxAttempts {
			if err := workflow.Sleep(gctx, cfgOut.AttemptSpacing); err != nil {
				return err
			}
		}
	}
	return nil
}
