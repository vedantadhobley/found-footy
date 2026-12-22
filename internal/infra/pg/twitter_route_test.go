// Real-Postgres route tests prove atomic binding, compatibility refusal, and prepared replay authorization offline.
package pg_test

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	discoveryactivity "github.com/vedantadhobley/found-footy/internal/activity/discovery"
	"github.com/vedantadhobley/found-footy/internal/contract/auditlog"
	discovery "github.com/vedantadhobley/found-footy/internal/contract/discovery"
	"github.com/vedantadhobley/found-footy/internal/domain/event"
	"github.com/vedantadhobley/found-footy/internal/domain/providerintegrity"
	"github.com/vedantadhobley/found-footy/internal/infra/pg"
)

// setupTwitterRoute models a fresh enrolled row before any source-specific initialization.
func setupTwitterRoute(t *testing.T) (context.Context, *pg.Pool, uuid.UUID, string, discovery.TwitterLiveSearchState) {
	t.Helper()
	ctx, pool, id, workflow, initial := setupTwitterLiveState(t)
	_, err := pool.Exec(ctx, `UPDATE event_downstream_workflows SET metadata=(metadata-'search_window')||'{"twitter_route":{"version":1}}'::jsonb WHERE event_id=$1`, id)
	require.NoError(t, err)
	return ctx, pool, id, workflow, initial
}

// routeFor makes the bound protocol explicit even in tests that propose no API work.
func routeFor(mode discovery.TwitterMode, provider discovery.TwitterProvider) discovery.TwitterRoute {
	return discovery.TwitterRoute{Version: discovery.TwitterRouteVersion, Mode: mode, Provider: provider}
}

// routeMetadata reads durable decisions without depending on JSONB key order.
func routeMetadata(t *testing.T, ctx context.Context, pool *pg.Pool, id uuid.UUID, workflow string) map[string]json.RawMessage {
	t.Helper()
	var raw []byte
	require.NoError(t, pool.QueryRow(ctx, `SELECT metadata FROM event_downstream_workflows WHERE event_id=$1 AND workflow_type='discovery' AND workflow_id=$2`, id, workflow).Scan(&raw))
	var root map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(raw, &root))
	return root
}

// TestTwitterRoutePinsEveryModeBeforeRequests preserves independent metadata and ignores later configuration.
func TestTwitterRoutePinsEveryModeBeforeRequests(t *testing.T) {
	for _, proposed := range []discovery.TwitterRoute{
		routeFor(discovery.TwitterDisabled, ""), routeFor(discovery.TwitterFirefox, ""),
		routeFor(discovery.TwitterAPI, discovery.TwitterProviderIO), routeFor(discovery.TwitterAPI, discovery.TwitterProviderSocialData),
	} {
		t.Run(string(proposed.Mode)+string(proposed.Provider), func(t *testing.T) {
			ctx, pool, id, workflow, initial := setupTwitterRoute(t)
			policy := initial.Policy
			policy.Provider = proposed.Provider
			bound, pinned, _, err := pool.ResolveTwitterRoute(ctx, id, workflow, proposed, &policy, "")
			require.NoError(t, err)
			require.Equal(t, proposed, bound)
			if proposed.Mode == discovery.TwitterAPI {
				require.Equal(t, &policy, pinned)
			} else {
				require.Nil(t, pinned)
			}
			root := routeMetadata(t, ctx, pool, id, workflow)
			require.JSONEq(t, `{"retain":true}`, string(root["unrelated"]))
			require.JSONEq(t, `{"espn":{"polls_completed":3,"private_shape":["retain"]}}`, string(root["sources"]))
			_, err = pool.Exec(ctx, `UPDATE event_downstream_workflows SET metadata=metadata||'{"attempts_completed":2,"last_search_state":"rendered"}'::jsonb WHERE event_id=$1`, id)
			require.NoError(t, err)
			retried, restored, _, err := pool.ResolveTwitterRoute(ctx, id, workflow, routeFor(discovery.TwitterDisabled, ""), nil, "")
			require.NoError(t, err)
			require.Equal(t, bound, retried)
			require.Equal(t, pinned, restored)
			_, err = pool.ResolveTwitterLivePolicy(ctx, id, workflow, &policy)
			require.ErrorIs(t, err, pg.ErrTwitterRouteConflict, "legacy recovery cannot reinterpret an explicit pin")
		})
	}
}

// TestTwitterRouteConcurrentBindingCommitsOneRouteAndPolicy forces competing first recoveries through the real row lock.
func TestTwitterRouteConcurrentBindingCommitsOneRouteAndPolicy(t *testing.T) {
	ctx, pool, id, workflow, initial := setupTwitterRoute(t)
	const workers = 12
	var group sync.WaitGroup
	group.Add(workers)
	start := make(chan struct{})
	routes := make([]discovery.TwitterRoute, workers)
	policies := make([]*discovery.TwitterLivePolicy, workers)
	errs := make([]error, workers)
	for i := range workers {
		go func() {
			defer group.Done()
			<-start
			proposed := routeFor(discovery.TwitterFirefox, "")
			if i%2 == 0 {
				proposed = routeFor(discovery.TwitterAPI, discovery.TwitterProviderIO)
			}
			routes[i], policies[i], _, errs[i] = pool.ResolveTwitterRoute(ctx, id, workflow, proposed, &initial.Policy, "")
		}()
	}
	close(start)
	group.Wait()
	for i := range workers {
		require.NoError(t, errs[i])
		require.Equal(t, routes[0], routes[i])
		require.Equal(t, policies[0], policies[i])
	}
}

// TestTwitterRouteRejectsAmbiguousAndMalformedRecovery never treats legacy absence, null policy or old progress as fresh.
func TestTwitterRouteRejectsAmbiguousAndMalformedRecovery(t *testing.T) {
	ctx, pool, id, workflow, initial := setupTwitterRoute(t)
	for name, raw := range map[string]string{
		"legacy_zero_natural":     `{"discovery_purpose":"natural_live","attempts_completed":0}`,
		"legacy_floor":            `{"discovery_purpose":"natural_live","search_window":{"earliest_tweet_at":"2026-11-22T20:00:00Z"}}`,
		"enrolled_null_policy":    `{"twitter_route":{"version":1},"twitter_live_policy":null}`,
		"enrolled_progress":       `{"twitter_route":{"version":1},"attempts_completed":1}`,
		"enrolled_unavailable":    `{"twitter_route":{"version":1},"unavailable_attempts":1}`,
		"enrolled_floor":          `{"twitter_route":{"version":1},"search_window":{"earliest_tweet_at":"2026-11-22T20:00:00Z"}}`,
		"enrolled_empty_progress": `{"twitter_route":{"version":1},"last_search_state":""}`,
		"route_null":              `{"twitter_route":null}`,
		"route_version":           `{"twitter_route":{"version":2}}`,
		"route_empty_mode":        `{"twitter_route":{"version":1,"mode":""}}`,
		"route_unknown_mode":      `{"twitter_route":{"version":1,"mode":"unknown"}}`,
		"route_api_no_provider":   `{"twitter_route":{"version":1,"mode":"api"},"twitter_live_policy":null}`,
		"bound_policy_absent":     `{"twitter_route":{"version":1,"mode":"disabled"}}`,
		"invalid_counter":         `{"twitter_route":{"version":1},"attempts_completed":-1}`,
		"forged_override":         `{"twitter_route":{"version":1},"replay_search_source":"twitterapi"}`,
	} {
		t.Run(name, func(t *testing.T) {
			_, err := pool.Exec(ctx, `UPDATE event_downstream_workflows SET metadata=$2::jsonb WHERE event_id=$1`, id, raw)
			require.NoError(t, err)
			_, _, _, err = pool.ResolveTwitterRoute(ctx, id, workflow, routeFor(discovery.TwitterFirefox, ""), &initial.Policy, "")
			require.ErrorIs(t, err, pg.ErrTwitterRouteConflict)
			var after []byte
			require.NoError(t, pool.QueryRow(ctx, `SELECT metadata FROM event_downstream_workflows WHERE event_id=$1`, id).Scan(&after))
			require.JSONEq(t, raw, string(after), "failed recovery must not add a decision")
		})
	}
}

// TestTwitterRouteRestoresAPIEvidence protects both durable protocol versions and policy-only pre-request recovery.
func TestTwitterRouteRestoresAPIEvidence(t *testing.T) {
	for _, kind := range []string{"v1", "v2", "socialdata", "policy_only"} {
		t.Run(kind, func(t *testing.T) {
			ctx, pool, id, workflow, legacy := setupTwitterAPIState(t, 0, 0)
			var policy *discovery.TwitterLivePolicy
			provider := discovery.TwitterProviderIO
			if kind == "v1" {
				_, err := pool.StartTwitterAPISearch(ctx, id, workflow, "run", legacy)
				require.NoError(t, err)
			} else {
				_, err := pool.Exec(ctx, `UPDATE event_downstream_workflows SET metadata=metadata||'{"discovery_purpose":"natural_live"}'::jsonb WHERE event_id=$1`, id)
				require.NoError(t, err)
				proposed := discovery.DefaultTwitterLivePolicy(100*time.Millisecond, 35*time.Second)
				if kind == "socialdata" {
					proposed.Provider, provider = discovery.TwitterProviderSocialData, discovery.TwitterProviderSocialData
				}
				policy, err = pool.ResolveTwitterLivePolicy(ctx, id, workflow, &proposed)
				require.NoError(t, err)
				if kind != "policy_only" {
					_, err = pool.StartTwitterLiveSearch(ctx, id, workflow, "run", discovery.TwitterLiveSearchState{AccountID: legacy.AccountID, BaseQuery: legacy.Query, EarliestTweetAt: legacy.EarliestTweetAt, Policy: *policy})
					require.NoError(t, err)
				}
			}
			bound, restored, _, err := pool.ResolveTwitterRoute(ctx, id, workflow, routeFor(discovery.TwitterDisabled, ""), nil, "")
			require.NoError(t, err)
			require.Equal(t, routeFor(discovery.TwitterAPI, provider), bound)
			require.Equal(t, policy, restored)
			_, err = pool.Exec(ctx, `UPDATE event_downstream_workflows SET metadata=jsonb_set(metadata,'{twitter_route}','{"version":1,"mode":"firefox"}'::jsonb) WHERE event_id=$1`, id)
			require.NoError(t, err)
			_, _, _, err = pool.ResolveTwitterRoute(ctx, id, workflow, routeFor(discovery.TwitterFirefox, ""), nil, "")
			require.ErrorIs(t, err, pg.ErrTwitterRouteConflict)
		})
	}
}

// TestTwitterRouteEnrollmentNeverUpgradesConflicts distinguishes a fresh insert from re-registering a legacy identity.
func TestTwitterRouteEnrollmentNeverUpgradesConflicts(t *testing.T) {
	ctx, pool, id, workflow, _ := setupTwitterAPIState(t, 0, 0)
	repo := pg.NewEventRepo(pool)
	require.NoError(t, repo.RegisterDownstreamWorkflow(ctx, id, "discovery", workflow, event.DiscoveryPurposeNaturalLive))
	root := routeMetadata(t, ctx, pool, id, workflow)
	require.NotContains(t, root, "twitter_route")
	require.NoError(t, repo.RegisterDownstreamWorkflow(ctx, id, "discovery", workflow+"-new", event.DiscoveryPurposeNaturalLive))
	root = routeMetadata(t, ctx, pool, id, workflow+"-new")
	require.JSONEq(t, `{"version":1}`, string(root["twitter_route"]))
	_, err := pool.ResolveTwitterLivePolicy(ctx, id, workflow+"-new", nil)
	require.NoError(t, err, "old histories still resolve their original live-policy decision")
	_, _, _, err = pool.ResolveTwitterRoute(ctx, id, workflow+"-new", routeFor(discovery.TwitterFirefox, ""), nil, "")
	require.ErrorIs(t, err, pg.ErrTwitterRouteConflict, "new enrollment is not proof that old-mode recovery never ran")
}

// TestTwitterRoutePreparedReplayAuthorization keeps stored permission, input and vendor in exact agreement.
func TestTwitterRoutePreparedReplayAuthorization(t *testing.T) {
	for _, kind := range []string{"authorized", "legacy_authorized", "missing_input", "missing_authorization", "socialdata", "v2_policy", "conflicting_pin", "retry_only"} {
		t.Run(kind, func(t *testing.T) {
			ctx, pool, _, fixtures := setupEventRepo(t)
			const fixtureID int64 = 919006
			seedCompletedFixture(t, ctx, fixtures, fixtureID)
			id := seedReplayEvent(t, ctx, pool, fixtureID)
			workflow, err := pg.StableEventReplayWorkflowID(id, "route-replay-test")
			require.NoError(t, err)
			request := pg.EventReplayRequest{EventID: id, WorkflowID: workflow, Operation: "route-replay-test", Mode: pg.EventReplayFreshSearch, SearchSource: discovery.ReplaySearchSourceTwitterAPI}
			if kind == "missing_authorization" || kind == "retry_only" {
				request.SearchSource = ""
			}
			if kind == "retry_only" {
				request.Mode = pg.EventReplayRetryTransient
				seedReplayFailure(t, ctx, pool, id, fixtureID, "https://x.com/a/status/1", "vision_error", "model_admission", "timeout")
			}
			store := pg.NewEventReplayStore(pool)
			plan, err := store.PrepareEventReplay(ctx, request)
			require.NoError(t, err)
			require.Equal(t, &discovery.TwitterRoute{Version: discovery.TwitterRouteVersion}, plan.TwitterRoute)
			root := routeMetadata(t, ctx, pool, id, workflow)
			require.JSONEq(t, `{"version":1}`, string(root["twitter_route"]))
			proposed := routeFor(discovery.TwitterDisabled, "")
			input := request.SearchSource
			switch kind {
			case "missing_input":
				input = ""
			case "missing_authorization":
				input = discovery.ReplaySearchSourceTwitterAPI
			case "socialdata":
				proposed = routeFor(discovery.TwitterAPI, discovery.TwitterProviderSocialData)
			case "legacy_authorized":
				_, err = pool.Exec(ctx, `UPDATE event_downstream_workflows SET metadata=metadata-'twitter_route' WHERE event_id=$1 AND workflow_id=$2`, id, workflow)
				require.NoError(t, err)
			case "v2_policy":
				policy := discovery.DefaultTwitterLivePolicy(100*time.Millisecond, 35*time.Second)
				encoded, err := json.Marshal(policy)
				require.NoError(t, err)
				_, err = pool.Exec(ctx, `UPDATE event_downstream_workflows SET metadata=jsonb_set(metadata,'{twitter_live_policy}',$3::jsonb) WHERE event_id=$1 AND workflow_id=$2`, id, workflow, encoded)
				require.NoError(t, err)
			case "conflicting_pin":
				_, err = pool.Exec(ctx, `UPDATE event_downstream_workflows SET metadata=metadata||'{"twitter_route":{"version":1,"mode":"firefox"},"twitter_live_policy":null}'::jsonb WHERE event_id=$1 AND workflow_id=$2`, id, workflow)
				require.NoError(t, err)
			case "retry_only":
				// Counters do not authorize acquisition, even after accidental reset.
				_, err = pool.Exec(ctx, `UPDATE event_downstream_workflows SET metadata=metadata||'{"attempts_completed":0}'::jsonb WHERE event_id=$1 AND workflow_id=$2`, id, workflow)
				require.NoError(t, err)
				proposed = routeFor(discovery.TwitterAPI, discovery.TwitterProviderIO)
			}
			bound, policy, suppressed, err := pool.ResolveTwitterRoute(ctx, id, workflow, proposed, nil, input)
			if kind != "authorized" && kind != "legacy_authorized" && kind != "retry_only" {
				require.ErrorIs(t, err, pg.ErrTwitterRouteConflict)
				return
			}
			require.NoError(t, err)
			require.Nil(t, policy, "operator work always retains the v1 policy")
			require.Equal(t, kind == "retry_only", suppressed)
			if suppressed {
				require.Equal(t, routeFor(discovery.TwitterDisabled, ""), bound)
			} else {
				require.Equal(t, routeFor(discovery.TwitterAPI, discovery.TwitterProviderIO), bound)
			}
			plan, err = store.PlanEventReplay(ctx, request)
			require.NoError(t, err)
			require.Equal(t, &bound, plan.TwitterRoute, "CLI must use the operation pin, not current worker defaults")
		})
	}
}

// TestTwitterRouteCandidateRepairSuppressesWithResetCounters protects the other candidate-only writer and historical receipts.
func TestTwitterRouteCandidateRepairSuppressesWithResetCounters(t *testing.T) {
	ctx, pool, _, fixtures := setupEventRepo(t)
	const fixtureID int64 = 919007
	seedCompletedFixture(t, ctx, fixtures, fixtureID)
	id := seedReplayEvent(t, ctx, pool, fixtureID)
	candidate := seedReplayFailure(t, ctx, pool, id, fixtureID, "https://x.com/a/status/1", "vision_error", "response_parse", "invalid_json")
	_, err := pool.Exec(ctx, `UPDATE event_search_candidates SET outcome_class='rejected',reject_reason=$2 WHERE id=$1`, candidate, pg.ClockMismatchRejectReason)
	require.NoError(t, err)
	const workflow = "route-candidate-repair"
	_, err = pg.NewCandidateReplayStore(pool).PrepareCandidateReplay(ctx, pg.PrepareCandidateReplayInput{EventID: id, WorkflowID: workflow, ReplayKind: pg.ClockBoundaryReplayKind, RejectReason: pg.ClockMismatchRejectReason, MaxAttempts: 15})
	require.NoError(t, err)
	root := routeMetadata(t, ctx, pool, id, workflow)
	require.JSONEq(t, `{"version":1}`, string(root["twitter_route"]))
	// Historical repair receipts lacked the explicit suppress_discovery bit.
	_, err = pool.Exec(ctx, `UPDATE event_downstream_workflows SET metadata=(metadata-'suppress_discovery')||'{"attempts_completed":0}'::jsonb WHERE event_id=$1 AND workflow_id=$2`, id, workflow)
	require.NoError(t, err)
	bound, policy, suppressed, err := pool.ResolveTwitterRoute(ctx, id, workflow, routeFor(discovery.TwitterFirefox, ""), nil, "")
	require.NoError(t, err)
	require.True(t, suppressed)
	require.Nil(t, policy)
	require.Equal(t, routeFor(discovery.TwitterDisabled, ""), bound)
}

// TestTwitterRouteDirectAPIOwnershipRefusesOtherPins blocks bypassing recovery through the v1 initializer.
func TestTwitterRouteDirectAPIOwnershipRefusesOtherPins(t *testing.T) {
	ctx, pool, id, workflow, initial := setupTwitterAPIState(t, 0, 0)
	for _, raw := range []string{
		`{"version":1,"mode":"disabled"}`, `{"version":1,"mode":"firefox"}`, `{"version":1,"mode":"api","provider":"socialdata"}`,
	} {
		_, err := pool.Exec(ctx, `UPDATE event_downstream_workflows SET metadata=jsonb_set(metadata,'{twitter_route}',$2::jsonb) WHERE event_id=$1`, id, raw)
		require.NoError(t, err)
		_, err = pool.StartTwitterAPISearch(ctx, id, workflow, "run", initial)
		require.ErrorIs(t, err, pg.ErrTwitterRouteConflict)
	}
}

// TestTwitterRouteDisabledActivityRecoverySkipsWindowAndPreservesSuppression exercises the complete PG-backed recovery entry point.
func TestTwitterRouteDisabledActivityRecoverySkipsWindowAndPreservesSuppression(t *testing.T) {
	for _, kind := range []string{"ordinary", "operator_retry", "candidate_repair"} {
		t.Run(kind, func(t *testing.T) {
			ctx, pool, id, workflow, initial := setupTwitterRoute(t)
			switch kind {
			case "operator_retry":
				const operation = "activity-route-retry"
				preparedWorkflow, err := pg.StableEventReplayWorkflowID(id, operation)
				require.NoError(t, err)
				_, err = pool.Exec(ctx, `UPDATE event_downstream_workflows SET workflow_id=$2,metadata=metadata||jsonb_build_object(
					'discovery_purpose','operator','replay_kind','operator-event-recovery-v1',
					'replay_operation',$3::text,'replay_mode','retry-transient',
					'replay_selector','transient-failure-v1','selected_candidates',1,'attempts_completed',0)
					WHERE event_id=$1`, id, preparedWorkflow, operation)
				require.NoError(t, err)
				workflow = preparedWorkflow
			case "candidate_repair":
				_, err := pool.Exec(ctx, `UPDATE event_downstream_workflows SET metadata=metadata||'{
					"discovery_purpose":"operator","replay_kind":"ff-057-clock-boundary","attempts_completed":0,
					"suppress_discovery":false,"replay_selector":{"outcome_class":"rejected","reject_reason":"clock"}}
					'::jsonb WHERE event_id=$1`, id)
				require.NoError(t, err)
			}
			activities := &discoveryactivity.Activities{Pool: pool}
			_, err := activities.StoreCandidate(ctx, discovery.CandidateEvidence{EventID: id, FixtureID: 97123, SearchAttempt: 1,
				Query: "offline recovery", TweetURL: "https://x.com/a/status/1", VideoPageURL: "https://x.com/i/status/1"})
			require.NoError(t, err)
			disabled := routeFor(discovery.TwitterDisabled, "")
			out, err := activities.LoadEventRecoveryState(ctx, discoveryactivity.LoadEventRecoveryStateInput{
				EventID: id, WorkflowType: "discovery", WorkflowID: workflow, SearchLookbackMinutes: 3,
				LoadTwitterAPIState: true, LoadTwitterLiveState: true, LoadReplaySearchSource: true, LoadObservationState: true,
				TwitterRoute: &disabled, TwitterLivePolicy: &initial.Policy,
			})
			require.NoError(t, err)
			require.Equal(t, &disabled, out.TwitterRoute)
			require.Equal(t, kind != "ordinary", out.SuppressDiscovery)
			require.Nil(t, out.Window)
			require.Nil(t, out.TwitterAPI)
			require.Nil(t, out.TwitterLive)
			require.Nil(t, out.TwitterLivePolicy)
			require.Len(t, out.Candidates, 1, "disabled acquisition still restores prepared candidates")
			require.True(t, out.Candidates[0].Pending)
			require.NotContains(t, routeMetadata(t, ctx, pool, id, workflow), "search_window")
		})
	}
}

// TestTwitterRouteLegacyPresenceWriterEnrollsOnConfirmation covers the atomic legacy provider-mutation writer.
func TestTwitterRouteLegacyPresenceWriterEnrollsOnConfirmation(t *testing.T) {
	ctx, pool, fixtures := setupRepo(t)
	base := time.Date(2026, 9, 17, 3, 0, 0, 0, time.UTC)
	f := guardedActiveFixture(t, 9829, base, 44, 1, 0)
	require.NoError(t, fixtures.Insert(ctx, f))
	events := pg.NewEventRepo(pool)
	current := guardedEvent(f.ID, 40, "Route Goal", base)
	require.NoError(t, events.Insert(ctx, current, "route-seed-1"))
	_, _, err := events.RegisterEventPresence(ctx, current.ID, "route-seed-2")
	require.NoError(t, err)
	observed := base.Add(30 * time.Second)
	observedFixture := *f
	observedFixture.LastPolledAt = &observed
	poll := providerintegrity.HealthPoll{ID: "route-confirmation", At: observed, Observations: []providerintegrity.HealthObservation{{
		FixtureID: f.ID, Availability: providerintegrity.AvailabilityUsable, BaselineLastPolled: copyTestTime(f.LastPolledAt),
		Comparison: providerintegrity.FixtureComparison{Stored: guardedFacts(f), Observed: guardedFacts(&observedFixture)},
	}}}
	health, err := pg.NewProviderHealthRepo(pool).Observe(ctx, poll)
	require.NoError(t, err)
	stable, err := auditlog.New(auditlog.KindEventStable, current.ID, f.ID, map[string]any{})
	require.NoError(t, err)
	result, err := pg.NewProviderMutationRepo(pool, providerintegrity.EnforcementEnforce).ApplyActive(ctx, providerintegrity.ActiveMutationPlan{
		Guard:   providerintegrity.ObservationGuard{ObservationID: poll.ID, ObservedAt: poll.At, ExpectedGeneration: health.Generation, RequireHealthReceipt: true},
		Fixture: &observedFixture, BaselineExists: true, BaselineLastPolled: copyTestTime(f.LastPolledAt),
		LocalPolicy: providerintegrity.PolicyTrusted, WorkflowID: poll.ID,
		Presences: []providerintegrity.PlannedEventPresence{{EventID: current.ID, Audit: stable}},
	})
	require.NoError(t, err)
	require.Equal(t, []uuid.UUID{current.ID}, result.StableEventIDs)
	root := routeMetadata(t, ctx, pool, current.ID, "event-"+current.ID.String())
	require.JSONEq(t, `{"version":1}`, string(root["twitter_route"]))
}

// TestTwitterRouteReplayPlanDoesNotOfferOldModeEnrollmentAsFresh prevents premature CLI browser provisioning.
func TestTwitterRouteReplayPlanDoesNotOfferOldModeEnrollmentAsFresh(t *testing.T) {
	for _, kind := range []string{"fresh", "null_policy", "progress"} {
		t.Run(kind, func(t *testing.T) {
			ctx, pool, _, fixtures := setupEventRepo(t)
			const fixtureID int64 = 919008
			seedCompletedFixture(t, ctx, fixtures, fixtureID)
			id := seedReplayEvent(t, ctx, pool, fixtureID)
			workflow, err := pg.StableEventReplayWorkflowID(id, "route-plan-test")
			require.NoError(t, err)
			request := pg.EventReplayRequest{EventID: id, WorkflowID: workflow, Operation: "route-plan-test", Mode: pg.EventReplayFreshSearch}
			store := pg.NewEventReplayStore(pool)
			_, err = store.PrepareEventReplay(ctx, request)
			require.NoError(t, err)
			switch kind {
			case "null_policy":
				_, err = pool.ResolveTwitterLivePolicy(ctx, id, workflow, nil)
			case "progress":
				_, err = pool.Exec(ctx, `UPDATE event_downstream_workflows SET metadata=metadata||'{"attempts_completed":1}'::jsonb WHERE event_id=$1 AND workflow_id=$2`, id, workflow)
			}
			require.NoError(t, err)
			plan, err := store.PlanEventReplay(ctx, request)
			require.NoError(t, err)
			if kind == "fresh" {
				require.Equal(t, &discovery.TwitterRoute{Version: discovery.TwitterRouteVersion}, plan.TwitterRoute)
			} else {
				require.Nil(t, plan.TwitterRoute)
			}
		})
	}
}
