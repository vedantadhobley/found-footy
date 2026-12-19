// Live search integration tests protect policy selection, exact-page ownership and legacy checkpoint compatibility.
package pg_test

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/vedantadhobley/found-footy/internal/config"
	discoverycontract "github.com/vedantadhobley/found-footy/internal/contract/discovery"
	"github.com/vedantadhobley/found-footy/internal/domain/event"
	"github.com/vedantadhobley/found-footy/internal/infra/pg"
)

// setupTwitterLiveState reuses the existing disposable source-state fixture without provisioning another harness.
func setupTwitterLiveState(t *testing.T) (context.Context, *pg.Pool, uuid.UUID, string, discoverycontract.TwitterLiveSearchState) {
	t.Helper()
	ctx, pool, eventID, workflowID, legacy := setupTwitterAPIState(t, 0, 0)
	_, err := pool.Exec(ctx, `UPDATE event_downstream_workflows SET metadata=metadata||jsonb_build_object('discovery_purpose','natural_live') WHERE event_id=$1`, eventID)
	require.NoError(t, err)
	initial := discoverycontract.TwitterLiveSearchState{
		AccountID: legacy.AccountID, BaseQuery: legacy.Query, EarliestTweetAt: legacy.EarliestTweetAt,
		Policy: discoverycontract.DefaultTwitterLivePolicy(100*time.Millisecond, 35*time.Second),
	}
	return ctx, pool, eventID, workflowID, initial
}

// TestTwitterLivePolicyPinningKeepsNaturalOperatorLegacyAndDisabledDistinct prevents config changes from upgrading old work.
func TestTwitterLivePolicyPinningKeepsNaturalOperatorLegacyAndDisabledDistinct(t *testing.T) {
	ctx, pool, eventID, workflowID, initial := setupTwitterLiveState(t)
	for _, test := range []struct {
		name, purpose string
		suppressed    bool
		completed     int
		enabled       bool
	}{
		{name: "natural", purpose: "natural_live", enabled: true},
		{name: "operator", purpose: "operator"},
		{name: "missing"},
		{name: "suppressed", purpose: "natural_live", suppressed: true},
		{name: "already_started", purpose: "natural_live", completed: 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			checklist := workflowID + "-" + test.name
			_, err := pool.Exec(ctx, `INSERT INTO event_downstream_workflows(event_id,workflow_type,workflow_id,metadata)
				SELECT event_id,workflow_type,$3,(metadata-'discovery_purpose')||jsonb_build_object(
				'discovery_purpose',$4::text,'suppress_discovery',$5::boolean,'attempts_completed',$6::int)
				FROM event_downstream_workflows WHERE event_id=$1 AND workflow_id=$2`, eventID, workflowID, checklist, test.purpose, test.suppressed, test.completed)
			require.NoError(t, err)
			pinned, err := pool.ResolveTwitterLivePolicy(ctx, eventID, checklist, &initial.Policy)
			require.NoError(t, err)
			if test.enabled {
				require.Equal(t, &initial.Policy, pinned)
			} else {
				require.Nil(t, pinned)
			}
			retried, err := pool.ResolveTwitterLivePolicy(ctx, eventID, checklist, nil)
			require.NoError(t, err)
			require.Equal(t, pinned, retried)
		})
	}
	pinned, err := pool.ResolveTwitterLivePolicy(ctx, eventID, workflowID, nil)
	require.NoError(t, err)
	require.Nil(t, pinned)
	pinned, err = pool.ResolveTwitterLivePolicy(ctx, eventID, workflowID, &initial.Policy)
	require.NoError(t, err)
	require.Nil(t, pinned, "an explicit disabled decision is durable")
	_, err = pool.StartTwitterLiveSearch(ctx, eventID, workflowID, "run-1", initial)
	require.ErrorIs(t, err, pg.ErrTwitterAPIStateConflict)
	legacyChecklist := workflowID + "-v1"
	_, err = pool.Exec(ctx, `INSERT INTO event_downstream_workflows(event_id,workflow_type,workflow_id,metadata)
		SELECT event_id,workflow_type,$3,metadata-'twitter_live_policy' FROM event_downstream_workflows
		WHERE event_id=$1 AND workflow_id=$2`, eventID, workflowID, legacyChecklist)
	require.NoError(t, err)
	legacy := discoverycontract.TwitterAPISearchState{
		Version: discoverycontract.TwitterAPISearchVersion, AccountID: initial.AccountID,
		Query: initial.BaseQuery, QueryType: "Latest", EarliestTweetAt: initial.EarliestTweetAt,
		Policy: discoverycontract.TwitterAPISearchPolicy{MaxAttempts: 15, MaxUnavailableAttempts: 15,
			AttemptSpacing: time.Minute, MaxPages: 10, MaxPageAttempts: 3, RequestTimeout: 35 * time.Second, RequestInterval: 100 * time.Millisecond},
	}
	_, err = pool.StartTwitterAPISearch(ctx, eventID, legacyChecklist, "v1-run", legacy)
	require.NoError(t, err)
	pinned, err = pool.ResolveTwitterLivePolicy(ctx, eventID, legacyChecklist, &initial.Policy)
	require.NoError(t, err)
	require.Nil(t, pinned, "an existing natural v1 operation cannot upgrade")
	live, err := pool.LoadTwitterLiveSearch(ctx, eventID, legacyChecklist)
	require.NoError(t, err)
	require.Nil(t, live)
}

// TestTwitterLiveStatePinsQueriesAndRejectsVersionReplacement preserves the selected source protocol and all sibling metadata.
func TestTwitterLiveStatePinsQueriesAndRejectsVersionReplacement(t *testing.T) {
	ctx, pool, eventID, workflowID, initial := setupTwitterLiveState(t)
	pinned, err := pool.ResolveTwitterLivePolicy(ctx, eventID, workflowID, &initial.Policy)
	require.NoError(t, err)
	require.NotNil(t, pinned)
	legacy := discoverycontract.TwitterAPISearchState{}
	_, err = pool.StartTwitterAPISearch(ctx, eventID, workflowID, "legacy-run", legacy)
	require.ErrorIs(t, err, pg.ErrTwitterAPIStateConflict, "a pinned live selection cannot be raced by v1 initialization")
	state, err := pool.StartTwitterLiveSearch(ctx, eventID, workflowID, "run-1", initial)
	require.NoError(t, err)
	require.Len(t, state.Windows, 17)
	require.NoError(t, state.Validate())
	initial.BaseQuery = "later corrected player"
	initial.Policy.Overlap = 0
	retried, err := pool.StartTwitterLiveSearch(ctx, eventID, workflowID, "run-1", initial)
	require.NoError(t, err)
	require.Equal(t, state, retried)
	loaded, err := pool.LoadTwitterLiveSearch(ctx, eventID, workflowID)
	require.NoError(t, err)
	require.Equal(t, state, *loaded)
	old, err := pool.LoadTwitterAPISearch(ctx, eventID, workflowID)
	require.NoError(t, err)
	require.Nil(t, old)
	var raw []byte
	require.NoError(t, pool.QueryRow(ctx, `SELECT metadata FROM event_downstream_workflows WHERE event_id=$1 AND workflow_id=$2`, eventID, workflowID).Scan(&raw))
	var root map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(raw, &root))
	require.JSONEq(t, `{"retain":true}`, string(root["unrelated"]))
	require.JSONEq(t, `0`, string(root["attempts_completed"]))
	require.JSONEq(t, `0`, string(root["unavailable_attempts"]))
	var sources map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(root["sources"], &sources))
	require.JSONEq(t, `{"polls_completed":3,"private_shape":["retain"]}`, string(sources["espn"]))
	changed := state.Clone()
	changed.Revision++
	changed.Windows[0].Query = "changed frozen query"
	_, err = pool.SaveTwitterLiveSearch(ctx, eventID, workflowID, "run-1", state.Revision, changed)
	require.Error(t, err)
}

// TestTwitterLiveScheduledPolicyPinsIndependentCopies keeps mutable configuration
// and returned views from rewriting an operation's durable schedule.
func TestTwitterLiveScheduledPolicyPinsIndependentCopies(t *testing.T) {
	ctx, pool, eventID, workflowID, initial := setupTwitterLiveState(t)
	minutes := []int{0, 1, 2, 4, 6, 9, 12, 16, 20}
	policy, err := discoverycontract.ScheduledTwitterLivePolicy(minutes, 100*time.Millisecond, 35*time.Second)
	require.NoError(t, err)
	expected := policy.Clone()
	pinned, err := pool.ResolveTwitterLivePolicy(ctx, eventID, workflowID, &policy)
	require.NoError(t, err)
	require.Equal(t, expected, *pinned)
	policy.ScheduleMinutes[1] = 99
	require.Equal(t, expected, *pinned, "returned policy must not alias the proposed configuration")
	pinned.ScheduleMinutes[2] = 99
	minutes[3] = 99

	replacement, err := discoverycontract.ScheduledTwitterLivePolicy([]int{0, 3, 6, 10, 16, 25}, time.Second, 10*time.Second)
	require.NoError(t, err)
	guarded := expected.Clone()
	guarded.GuardedFinalCutoff = true
	for _, proposed := range []*discoverycontract.TwitterLivePolicy{&guarded, &replacement, nil} {
		loaded, err := pool.ResolveTwitterLivePolicy(ctx, eventID, workflowID, proposed)
		require.NoError(t, err)
		require.Equal(t, expected, *loaded, "neither configuration edits nor disablement can replace a pinned policy")
	}
	initial.Policy = replacement
	_, err = pool.StartTwitterLiveSearch(ctx, eventID, workflowID, "run-1", initial)
	require.ErrorIs(t, err, pg.ErrTwitterAPIStateConflict, "initialization must match the exact pinned schedule")
	initial.Policy = expected.Clone()
	state, err := pool.StartTwitterLiveSearch(ctx, eventID, workflowID, "run-1", initial)
	require.NoError(t, err)
	require.Len(t, state.Windows, len(expected.ScheduleMinutes))
	require.Equal(t, state.StartedAt.Add(22*time.Minute), state.DeadlineAt)
	require.True(t, state.Windows[len(state.Windows)-1].Catchup)
	state.Policy.ScheduleMinutes[1] = 99
	loaded, err := pool.LoadTwitterLiveSearch(ctx, eventID, workflowID)
	require.NoError(t, err)
	require.Equal(t, expected, loaded.Policy, "a returned state's mutable schedule is not durable state")
}

// TestTwitterLiveGuardedReservationSurvivesTakeover binds the first final request's narrowed
// query to its existing DB owner/revision fence, even when the request result is lost.
func TestTwitterLiveGuardedReservationSurvivesTakeover(t *testing.T) {
	ctx, pool, eventID, workflowID, initial := setupTwitterLiveState(t)
	checkFinalReservation(t, ctx, pool, eventID, workflowID, initial, false, 2)
}

// TestTwitterLiveESPNReservation uses independent checklists to exercise real candidate attribution.
func TestTwitterLiveESPNReservation(t *testing.T) {
	ctx, pool, eventID, workflowID, initial := setupTwitterLiveState(t)
	assets := pg.NewAssetRepo(pool)
	winner := insertPlacementAsset(t, assets, eventID, 97123, "winner", 1)
	insertPlacementShare(t, pg.NewShareRepo(pool), winner, 1)
	observed := insertPlacementAsset(t, assets, eventID, 97123, "observed", 1)
	_, err := pool.Exec(ctx, `UPDATE video_assets SET width=1920,height=1080 WHERE id=$1`, winner.ID)
	require.NoError(t, err)
	// The credited winner is verified HD throughout. Only the observed variant qualifies.
	_, err = pool.Exec(ctx, `INSERT INTO event_search_candidates
		(event_id,fixture_id,search_attempt,query,tweet_url,video_page_url,source_ref,outcome_class,outcome_at,observed_asset_id,credited_asset_id)
		VALUES ($1,97123,1,'ESPN','https://www.espn.com/video/clip/_/id/1','video',
		'{"source":"espn","match_id":"1","play_id":"1","id":"1"}','duplicate',now(),$2,$3)`, eventID, observed.ID, winner.ID)
	require.NoError(t, err)
	proof := assetValidation(observed)
	_, err = pool.Exec(ctx, `INSERT INTO video_asset_validations (id,asset_id,event_id,fixture_id,evidence)
		VALUES ($1,$2,$3,97123,$4)`, proof.ID, observed.ID, eventID, proof)
	require.NoError(t, err)

	check := func(name string, enabled bool, minutes int) {
		t.Helper()
		checklist := workflowID + "-" + name
		_, err := pool.Exec(ctx, `INSERT INTO event_downstream_workflows(event_id,workflow_type,workflow_id,metadata)
			SELECT event_id,workflow_type,$3,metadata FROM event_downstream_workflows WHERE event_id=$1 AND workflow_id=$2`,
			eventID, workflowID, checklist)
		require.NoError(t, err)
		checkFinalReservation(t, ctx, pool, eventID, checklist, initial, enabled, minutes)
	}
	check("credited-only", true, 2)
	_, err = pool.Exec(ctx, `UPDATE video_assets SET width=1920,height=1080 WHERE id=$1`, observed.ID)
	require.NoError(t, err)
	check("legacy", false, 2)
	check("never-public", true, 6)
	share := insertPlacementShare(t, pg.NewShareRepo(pool), observed, 2)
	check("shared", true, 6)
	_, err = pool.Exec(ctx, `UPDATE video_shares SET timestamp_verified=false WHERE id=$1`, share.ID)
	require.NoError(t, err)
	check("unverified-share", true, 2)
	_, err = pool.Exec(ctx, `UPDATE video_shares SET timestamp_verified=true WHERE id=$1`, share.ID)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `UPDATE event_search_candidates SET outcome_at=now()+interval '21 minutes' WHERE event_id=$1`, eventID)
	require.NoError(t, err)
	check("late", true, 2)
	_, err = pool.Exec(ctx, `UPDATE event_search_candidates SET outcome_at=now(),source_ref=NULL,tweet_url='https://x.com/example/status/1' WHERE event_id=$1`, eventID)
	require.NoError(t, err)
	check("twitter", true, 2)
}

// checkFinalReservation drives the ordinary pages before claiming a lost final reservation.
func checkFinalReservation(t *testing.T, ctx context.Context, pool *pg.Pool, eventID uuid.UUID, workflowID string, initial discoverycontract.TwitterLiveSearchState, enabled bool, minutes int) {
	t.Helper()
	policy, err := discoverycontract.ScheduledTwitterLivePolicy([]int{0, 1, 2, 4, 6, 9, 12, 16, 20}, 100*time.Millisecond, 35*time.Second)
	require.NoError(t, err)
	policy.GuardedFinalCutoff = true
	policy.ESPNFinalCutoff = enabled
	initial.Policy = policy
	_, err = pool.ResolveTwitterLivePolicy(ctx, eventID, workflowID, &policy)
	require.NoError(t, err)
	state, err := pool.StartTwitterLiveSearch(ctx, eventID, workflowID, "run-1", initial)
	require.NoError(t, err)

	for _, window := range state.Windows {
		next := state.Clone()
		_, err = next.Prepare(window.DueAt)
		require.NoError(t, err)
		require.NoError(t, next.Reserve(window.DueAt))
		next.Revision++
		previous := state
		state, err = pool.ReserveTwitterLivePage(ctx, eventID, workflowID, "run-1", previous.Revision, next)
		require.NoError(t, err)
		if window.Catchup {
			require.Equal(t, state.StartedAt.Truncate(time.Second).Add(time.Duration(minutes)*time.Minute), state.ActiveWindow().Lower, workflowID)
			require.Equal(t, state.StartedAt.Truncate(time.Second).Add(2*time.Minute), next.ActiveWindow().Lower, "do not mutate the proposal")
			_, err = pool.ReserveTwitterLivePage(ctx, eventID, workflowID, "run-1", previous.Revision, next)
			require.ErrorIs(t, err, pg.ErrTwitterAPIStateConflict, "reservation retry must not authorize another send")
			break
		}
		page := state.Clone()
		page.RequestInFlight = false
		page.Receipt = &discoverycontract.TwitterLivePageReceipt{WindowOrdinal: window.Ordinal, BoundsValid: true,
			Page: discoverycontract.TwitterAPIPageReceipt{ReceivedAt: window.DueAt}}
		page.Revision++
		page, err = pool.SaveTwitterLiveSearch(ctx, eventID, workflowID, "run-1", state.Revision, page)
		require.NoError(t, err)
		ack := page.Clone()
		require.NoError(t, ack.Acknowledge(window.DueAt))
		ack.Revision++
		state, err = pool.SaveTwitterLiveSearch(ctx, eventID, workflowID, "run-1", page.Revision, ack)
		require.NoError(t, err)
	}

	initial.OwnerRunID, initial.Revision = state.OwnerRunID, state.Revision
	initial.Policy.GuardedFinalCutoff = false // A replacement worker's proposal cannot widen paid work.
	initial.Policy.ESPNFinalCutoff = false
	recovered, err := pool.StartTwitterLiveSearch(ctx, eventID, workflowID, "run-2", initial)
	require.NoError(t, err)
	require.True(t, recovered.Policy.GuardedFinalCutoff)
	require.Equal(t, enabled, recovered.Policy.ESPNFinalCutoff)
	require.Equal(t, state.Windows[len(state.Windows)-1].Query, recovered.Windows[len(recovered.Windows)-1].Query)
	require.Equal(t, state.RequestsMade, recovered.RequestsMade)
	require.Equal(t, "uncertain_request", recovered.LastErrorClass)
}

// TestTwitterLiveScheduledRecoveryKeepsGeometryAndPaidCursor preserves a paid
// prefix and uncertainty accounting when a replacement starts with new config.
func TestTwitterLiveScheduledRecoveryKeepsGeometryAndPaidCursor(t *testing.T) {
	ctx, pool, eventID, workflowID, initial := setupTwitterLiveState(t)
	policy, err := discoverycontract.ScheduledTwitterLivePolicy([]int{0, 1, 2, 4, 6, 9, 12, 16, 20}, 100*time.Millisecond, 35*time.Second)
	require.NoError(t, err)
	initial.Policy = policy
	_, err = pool.ResolveTwitterLivePolicy(ctx, eventID, workflowID, &policy)
	require.NoError(t, err)
	state, err := pool.StartTwitterLiveSearch(ctx, eventID, workflowID, "run-1", initial)
	require.NoError(t, err)
	reserved := state.Clone()
	_, err = reserved.Prepare(state.StartedAt)
	require.NoError(t, err)
	require.NoError(t, reserved.Reserve(state.StartedAt))
	reserved.Revision++
	reserved, err = pool.ReserveTwitterLivePage(ctx, eventID, workflowID, "run-1", state.Revision, reserved)
	require.NoError(t, err)
	page := reserved.Clone()
	page.RequestInFlight = false
	page.Revision++
	page.Receipt = &discoverycontract.TwitterLivePageReceipt{
		WindowOrdinal: page.ActiveOrdinal, RawReturnedCount: 1, BoundsValid: true,
		Witnesses: []discoverycontract.TwitterLiveTweetWitness{{ID: "1234567890123456789", CreatedAt: page.ActiveWindow().Upper.Add(-time.Second)}},
		Page:      discoverycontract.TwitterAPIPageReceipt{TweetsParsed: 1, HasNextPage: true, NextCursor: "retained-cursor", ReceivedAt: time.Now().UTC()},
	}
	page, err = pool.SaveTwitterLiveSearch(ctx, eventID, workflowID, "run-1", reserved.Revision, page)
	require.NoError(t, err)
	ack := page.Clone()
	require.NoError(t, ack.Acknowledge(time.Now().UTC()))
	ack.Revision++
	ack, err = pool.SaveTwitterLiveSearch(ctx, eventID, workflowID, "run-1", page.Revision, ack)
	require.NoError(t, err)
	uncertain := ack.Clone()
	_, err = uncertain.Prepare(time.Now().UTC())
	require.NoError(t, err)
	require.NoError(t, uncertain.Reserve(time.Now().UTC()))
	uncertain.Revision++
	uncertain, err = pool.ReserveTwitterLivePage(ctx, eventID, workflowID, "run-1", ack.Revision, uncertain)
	require.NoError(t, err)

	replacement, err := discoverycontract.ScheduledTwitterLivePolicy([]int{0, 2, 5, 15, 30}, time.Second, 10*time.Second)
	require.NoError(t, err)
	claim := initial
	claim.Policy = replacement
	claim.OwnerRunID, claim.Revision = uncertain.OwnerRunID, uncertain.Revision
	recovered, err := pool.StartTwitterLiveSearch(ctx, eventID, workflowID, "run-2", claim)
	require.NoError(t, err)
	require.Equal(t, policy, recovered.Policy)
	require.Equal(t, uncertain.StartedAt, recovered.StartedAt)
	require.Equal(t, uncertain.DeadlineAt, recovered.DeadlineAt)
	require.True(t, discoverycontract.SameTwitterLiveImmutable(uncertain, recovered))
	require.Equal(t, "retained-cursor", recovered.ActiveWindow().Cursor)
	require.Equal(t, 2, recovered.RequestsMade)
	require.Equal(t, 1, recovered.ReturnedItems)
	require.Equal(t, 1, recovered.UnavailableAttempts)
	require.Equal(t, "uncertain_request", recovered.LastErrorClass)
	require.False(t, recovered.RequestInFlight)
	require.False(t, recovered.ActiveWindow().RetryAt.IsZero())
	changed := recovered.Clone()
	changed.Policy.ScheduleMinutes[3] = 5
	changed.Revision++
	require.Equal(t, 4, recovered.Policy.ScheduleMinutes[3], "checkpoint clones must own their schedule slice")
	_, err = pool.SaveTwitterLiveSearch(ctx, eventID, workflowID, "run-2", recovered.Revision, changed)
	require.Error(t, err, "a valid but different schedule cannot rewrite frozen geometry")
	loaded, err := pool.LoadTwitterLiveSearch(ctx, eventID, workflowID)
	require.NoError(t, err)
	require.Equal(t, recovered, *loaded)
}

// TestTwitterLiveLegacyJSONDoesNotUpgradeToSchedule keeps pre-schedule policy
// bytes and seventeen-window geometry authoritative during replacement.
func TestTwitterLiveLegacyJSONDoesNotUpgradeToSchedule(t *testing.T) {
	ctx, pool, eventID, workflowID, initial := setupTwitterLiveState(t)
	_, err := pool.ResolveTwitterLivePolicy(ctx, eventID, workflowID, &initial.Policy)
	require.NoError(t, err)
	state, err := pool.StartTwitterLiveSearch(ctx, eventID, workflowID, "run-1", initial)
	require.NoError(t, err)
	raw, err := json.Marshal(state)
	require.NoError(t, err)
	require.NotContains(t, string(raw), "schedule_minutes")
	require.NotContains(t, string(raw), "retry_cooldown")
	scheduled, err := discoverycontract.ScheduledTwitterLivePolicy([]int{0, 2, 4, 8, 12, 16, 20}, time.Second, 10*time.Second)
	require.NoError(t, err)
	pinned, err := pool.ResolveTwitterLivePolicy(ctx, eventID, workflowID, &scheduled)
	require.NoError(t, err)
	require.Equal(t, initial.Policy, *pinned)
	claim := initial
	claim.Policy = scheduled
	claim.OwnerRunID, claim.Revision = state.OwnerRunID, state.Revision
	recovered, err := pool.StartTwitterLiveSearch(ctx, eventID, workflowID, "run-2", claim)
	require.NoError(t, err)
	require.Equal(t, state.Policy, recovered.Policy)
	require.Len(t, recovered.Windows, 17)
	require.Equal(t, state.StartedAt.Add(20*time.Minute), recovered.DeadlineAt)
	require.True(t, discoverycontract.SameTwitterLiveImmutable(state, recovered))
	old, err := pool.LoadTwitterAPISearch(ctx, eventID, workflowID)
	require.NoError(t, err)
	require.Nil(t, old)
}

// TestTwitterLiveStateConcurrentReservationsAndRecoveryOwnOnePaidSend exercises independent worker pools and a lost completion.
func TestTwitterLiveStateConcurrentReservationsAndRecoveryOwnOnePaidSend(t *testing.T) {
	ctx, first, eventID, workflowID, initial := setupTwitterLiveState(t)
	second, err := pg.New(ctx, config.PGConfig{DSN: first.Pool.Config().ConnString(), MaxConns: 4, MinConns: 1, ConnectTimeout: 10 * time.Second}, newTestFixture().ins)
	require.NoError(t, err)
	t.Cleanup(second.Close)
	_, err = first.ResolveTwitterLivePolicy(ctx, eventID, workflowID, &initial.Policy)
	require.NoError(t, err)
	state, err := first.StartTwitterLiveSearch(ctx, eventID, workflowID, "run-1", initial)
	require.NoError(t, err)
	next := state.Clone()
	_, err = next.Prepare(state.StartedAt)
	require.NoError(t, err)
	require.NoError(t, next.Reserve(state.StartedAt))
	next.Revision++
	var group sync.WaitGroup
	errors := make(chan error, 8)
	for index := range 8 {
		pool := first
		if index%2 != 0 {
			pool = second
		}
		group.Go(func() {
			_, err := pool.ReserveTwitterLivePage(ctx, eventID, workflowID, "run-1", state.Revision, next)
			errors <- err
		})
	}
	group.Wait()
	close(errors)
	permissions := 0
	for err := range errors {
		if err == nil {
			permissions++
		} else {
			require.ErrorIs(t, err, pg.ErrTwitterAPIStateConflict)
		}
	}
	require.Equal(t, 1, permissions)
	_, err = first.ReserveTwitterLivePage(ctx, eventID, workflowID, "run-1", state.Revision, next)
	require.ErrorIs(t, err, pg.ErrTwitterAPIStateConflict)
	_, err = first.SaveTwitterLiveSearch(ctx, eventID, workflowID, "run-1", state.Revision, next)
	require.NoError(t, err, "a lost reservation result can be read/checkpointed, but never re-authorizes HTTP")
	claim := initial
	claim.OwnerRunID, claim.Revision = next.OwnerRunID, next.Revision
	recovered, err := second.StartTwitterLiveSearch(ctx, eventID, workflowID, "run-2", claim)
	require.NoError(t, err)
	require.False(t, recovered.RequestInFlight)
	require.Equal(t, 1, recovered.RequestsMade)
	require.Equal(t, 1, recovered.UnavailableAttempts)
	require.Equal(t, next.DeadlineAt, recovered.DeadlineAt)
	require.Equal(t, "uncertain_request", recovered.LastErrorClass)
	stale := next.Clone()
	stale.RecordFailure("stale", true, time.Now().UTC())
	stale.Revision++
	_, err = first.SaveTwitterLiveSearch(ctx, eventID, workflowID, "run-1", next.Revision, stale)
	require.ErrorIs(t, err, pg.ErrTwitterAPIStateConflict)
	retry, err := second.StartTwitterLiveSearch(ctx, eventID, workflowID, "run-2", claim)
	require.NoError(t, err)
	require.Equal(t, recovered, retry, "uncertain attempts are charged once on takeover")
}

// TestTwitterLiveSavedReceiptSurvivesTakeoverAndBindsParentAndWindow protects paid results before candidate acknowledgement.
func TestTwitterLiveSavedReceiptSurvivesTakeoverAndBindsParentAndWindow(t *testing.T) {
	ctx, pool, eventID, workflowID, initial := setupTwitterLiveState(t)
	_, err := pool.ResolveTwitterLivePolicy(ctx, eventID, workflowID, &initial.Policy)
	require.NoError(t, err)
	state, err := pool.StartTwitterLiveSearch(ctx, eventID, workflowID, "run-1", initial)
	require.NoError(t, err)
	reservation := state.Clone()
	_, err = reservation.Prepare(state.StartedAt)
	require.NoError(t, err)
	require.NoError(t, reservation.Reserve(state.StartedAt))
	reservation.Revision++
	reservation, err = pool.ReserveTwitterLivePage(ctx, eventID, workflowID, "run-1", state.Revision, reservation)
	require.NoError(t, err)
	page := reservation.Clone()
	page.Revision++
	page.RequestInFlight = false
	const tweetID = "1234567890123456789"
	url := discoverycontract.TwitterTweetURL(tweetID)
	window := page.ActiveWindow()
	page.Receipt = &discoverycontract.TwitterLivePageReceipt{
		WindowOrdinal: window.Ordinal, RawReturnedCount: 1, BoundsValid: true,
		Witnesses: []discoverycontract.TwitterLiveTweetWitness{{ID: tweetID, CreatedAt: window.Upper.Add(-time.Second)}},
		Page: discoverycontract.TwitterAPIPageReceipt{
			TweetsParsed: 1, ReceivedAt: time.Now().UTC(), HasNextPage: true, NextCursor: "second-page",
			VideoTweetIDs: []string{tweetID},
			Candidates: []discoverycontract.CandidateEvidence{{EventID: eventID, FixtureID: 97123,
				Query: window.Query, SearchAttempt: window.Ordinal, TweetURL: url,
				VideoPageURL: "https://video.twimg.com/amplify_video/123/vid/avc1/1280x720/test.mp4?tag=12"}},
		},
	}
	invalid := page.Clone()
	invalid.Receipt.Page.Candidates[0].EventID = uuid.New()
	_, err = pool.SaveTwitterLiveSearch(ctx, eventID, workflowID, "run-1", reservation.Revision, invalid)
	require.Error(t, err)
	invalid = page.Clone()
	invalid.Receipt.WindowOrdinal++
	_, err = pool.SaveTwitterLiveSearch(ctx, eventID, workflowID, "run-1", reservation.Revision, invalid)
	require.Error(t, err)
	saved, err := pool.SaveTwitterLiveSearch(ctx, eventID, workflowID, "run-1", reservation.Revision, page)
	require.NoError(t, err)
	retried, err := pool.SaveTwitterLiveSearch(ctx, eventID, workflowID, "run-1", reservation.Revision, page)
	require.NoError(t, err)
	require.Equal(t, saved, retried)
	claim := initial
	claim.Revision, claim.OwnerRunID = saved.Revision, saved.OwnerRunID
	recovered, err := pool.StartTwitterLiveSearch(ctx, eventID, workflowID, "run-2", claim)
	require.NoError(t, err)
	require.Equal(t, saved.Receipt, recovered.Receipt)
	require.Equal(t, saved.RequestsMade, recovered.RequestsMade)
	require.Zero(t, recovered.UnavailableAttempts)
	ack := recovered.Clone()
	require.NoError(t, ack.Acknowledge(time.Now().UTC()))
	ack.Revision++
	ack, err = pool.SaveTwitterLiveSearch(ctx, eventID, workflowID, "run-2", recovered.Revision, ack)
	require.NoError(t, err)
	require.Equal(t, "second-page", ack.ActiveWindow().Cursor)
	require.Equal(t, 1, ack.ReturnedItems)
	require.Nil(t, ack.Receipt)
	_, err = pool.SaveTwitterLiveSearch(ctx, eventID, workflowID, "run-2", recovered.Revision, ack)
	require.NoError(t, err)
}

// TestNaturalDiscoveryRegistrationDoesNotUpgradeExistingPurpose protects historical rows on registration retries.
func TestNaturalDiscoveryRegistrationDoesNotUpgradeExistingPurpose(t *testing.T) {
	ctx, pool, eventID, workflowID, _ := setupTwitterLiveState(t)
	repo := pg.NewEventRepo(pool)
	require.NoError(t, repo.RegisterDownstreamWorkflow(ctx, eventID, "discovery", workflowID+"-new", event.DiscoveryPurposeNaturalLive))
	var purpose string
	require.NoError(t, pool.QueryRow(ctx, `SELECT metadata->>'discovery_purpose' FROM event_downstream_workflows WHERE event_id=$1 AND workflow_id=$2`, eventID, workflowID+"-new").Scan(&purpose))
	require.Equal(t, string(event.DiscoveryPurposeNaturalLive), purpose)
	_, err := pool.Exec(ctx, `UPDATE event_downstream_workflows SET metadata=metadata-'discovery_purpose' WHERE event_id=$1 AND workflow_id=$2`, eventID, workflowID)
	require.NoError(t, err)
	require.NoError(t, repo.RegisterDownstreamWorkflow(ctx, eventID, "discovery", workflowID, event.DiscoveryPurposeNaturalLive))
	var missing bool
	require.NoError(t, pool.QueryRow(ctx, `SELECT NOT(metadata?'discovery_purpose') FROM event_downstream_workflows WHERE event_id=$1 AND workflow_id=$2`, eventID, workflowID).Scan(&missing))
	require.True(t, missing)
}
