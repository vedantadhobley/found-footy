// Terminal revalidation regressions prove fresh HTTP evidence cannot repair or replay archival incident history.
package pg_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/vedantadhobley/found-footy/internal/domain/fixture"
	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/domain/footballhealth"
	"github.com/vedantadhobley/found-footy/internal/domain/providerintegrity"
	"github.com/vedantadhobley/found-footy/internal/infra/pg"
)

// terminalRevalidationSetup preserves settled canonical history while replacing
// its released final-topic reader with a real, empty acquisition claim.
func terminalRevalidationSetup(t *testing.T) (context.Context, *pg.Pool, *pg.FootballSourceRepo, football.SourceFence, football.SourceDelivery) {
	t.Helper()
	ctx, pool, repo, fence, observation := nativeHealthSetup(t, providerintegrity.EnforcementEnforce)
	_, err := pool.Exec(ctx, `UPDATE event_downstream_workflows SET completed_at=clock_timestamp(),outcome_class='success'`)
	require.NoError(t, err)
	observation.Match.Phase, observation.Match.FinalStage = football.PhaseFinished, football.FinalStageRegulation
	persistNativeHealthSnapshot(t, ctx, repo, fence, observation)
	result, err := repo.ReconcileSourceFixture(ctx, fence.Authority, lifecycleOptions())
	require.NoError(t, err)
	require.False(t, result.Completed)
	_, err = pool.Exec(ctx, `UPDATE fixtures SET terminal_observed_at=clock_timestamp()-interval '2 hours' WHERE id=$1`, fence.Authority.FixtureID)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `UPDATE fixture_source_state SET terminal_since=clock_timestamp()-interval '2 hours' WHERE fixture_id=$1`, fence.Authority.FixtureID)
	require.NoError(t, err)
	claim, err := repo.ClaimSourceSession(ctx, fence.Authority, fence.Generation, uuid.New(), time.Minute)
	require.NoError(t, err)
	start := football.SourceDelivery{Ordinal: 1, Continuity: 1, State: football.AcquisitionCatchingUp, ReceivedAt: time.Now().UTC(), Baseline: true}
	_, err = repo.PersistSourceDelivery(ctx, claim.Fence, start, time.Minute)
	require.NoError(t, err)
	return ctx, pool, repo, claim.Fence, football.SourceDelivery{Ordinal: 2, Continuity: 1,
		State: football.AcquisitionReady, ReceivedAt: time.Now().UTC(), Baseline: true,
		Observation: &observation, DestructiveAllowed: true}
}

// TestTerminalRevalidationCompletesSettledFinalWithoutVideos proves zero public
// assets is not a retirement gate and HTTP never fabricates a Fastcast MID.
func TestTerminalRevalidationCompletesSettledFinalWithoutVideos(t *testing.T) {
	ctx, pool, repo, fence, delivery := terminalRevalidationSetup(t)
	var before string
	require.NoError(t, pool.QueryRow(ctx, `SELECT terminal_observed_at::text FROM fixtures WHERE id=$1`, fence.Authority.FixtureID).Scan(&before))
	_, err := repo.PersistSourceDelivery(ctx, fence, delivery, time.Minute)
	require.ErrorIs(t, err, football.ErrSourceFence, "ordinary stream sequencing must remain strict")
	ready, err := repo.PersistTerminalRevalidation(ctx, fence, delivery, time.Minute, time.Hour)
	require.NoError(t, err)
	require.Equal(t, football.AcquisitionReady, ready.State)
	require.True(t, ready.DestructiveAllowed)
	require.Zero(t, ready.WireMID)
	require.Zero(t, ready.CheckpointMID)
	require.Nil(t, ready.WireReceivedAt)
	retry, err := repo.PersistTerminalRevalidation(ctx, fence, delivery, time.Minute, time.Hour)
	require.NoError(t, err)
	require.Equal(t, ready.Ordinal, retry.Ordinal)
	require.Equal(t, ready.LeaseUntil, retry.LeaseUntil, "receipt retry cannot renew eligibility")
	result, err := repo.ReconcileSourceFixture(ctx, fence.Authority, lifecycleOptions())
	require.NoError(t, err)
	require.True(t, result.Completed)
	require.Equal(t, fixture.StateCompleted, result.Fixture.State)
	require.Empty(t, result.EventsToDiscover)
	require.Empty(t, result.CleanupEventIDs)
	var after string
	require.NoError(t, pool.QueryRow(ctx, `SELECT terminal_observed_at::text FROM fixtures WHERE id=$1`, fence.Authority.FixtureID).Scan(&after))
	require.Equal(t, before, after)
}

// TestTerminalRevalidationKeepsUnavailableFinalClock distinguishes ordinary
// optional clock loss from a changed clock or unavailable result corroboration.
func TestTerminalRevalidationKeepsUnavailableFinalClock(t *testing.T) {
	ctx, _, repo, fence, delivery := terminalRevalidationSetup(t)
	delivery.Observation.Match.Clock = football.Clock{}
	_, err := repo.PersistTerminalRevalidation(ctx, fence, delivery, time.Minute, time.Hour)
	require.NoError(t, err)
	result, err := repo.ReconcileSourceFixture(ctx, fence.Authority, lifecycleOptions())
	require.NoError(t, err)
	require.True(t, result.Completed)
	require.Equal(t, lifecycleInt(60), result.Fixture.APIElapsed)
}

// TestTerminalRevalidationMissedWhistle uses real source persistence, owner
// projection and a second archive read. Age alone can never retire the match.
func TestTerminalRevalidationMissedWhistle(t *testing.T) {
	ctx, pool, repo, fence, live := nativeHealthSetup(t, providerintegrity.EnforcementEnforce)
	id := fence.Authority.FixtureID
	live.Match.Clock.Minute, live.Match.Clock.Extra = lifecycleInt(90), lifecycleInt(5)
	persistNativeHealthSnapshot(t, ctx, repo, fence, live)
	_, err := repo.ReconcileSourceFixture(ctx, fence.Authority, lifecycleOptions())
	require.NoError(t, err)
	_, err = pool.Exec(ctx, "UPDATE event_downstream_workflows SET completed_at=clock_timestamp(),outcome_class='success'")
	require.NoError(t, err)
	claim, err := repo.ClaimSourceSession(ctx, fence.Authority, fence.Generation, uuid.New(), time.Minute)
	require.NoError(t, err)
	start := football.SourceDelivery{Ordinal: 1, Continuity: 1, State: football.AcquisitionCatchingUp, ReceivedAt: time.Now().UTC(), Baseline: true}
	_, err = repo.PersistSourceDelivery(ctx, claim.Fence, start, time.Minute)
	require.NoError(t, err)
	final := live
	final.Match.Phase, final.Match.FinalStage = football.PhaseFinished, football.FinalStageRegulation
	final.Match.Clock = football.Clock{} // site archive omits the last running clock
	d := football.SourceDelivery{Ordinal: 2, Continuity: 1, State: football.AcquisitionReady, ReceivedAt: time.Now().UTC(),
		Baseline: true, DestructiveAllowed: true, Observation: &final}
	_, err = pool.Exec(ctx, "UPDATE fixtures SET last_polled_at=clock_timestamp()-interval '7 hours' WHERE id=$1", id)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, "UPDATE fixture_source_state SET last_failure='protocol' WHERE fixture_id=$1", id)
	require.NoError(t, err)
	_, err = repo.PersistTerminalRevalidation(ctx, claim.Fence, d, time.Minute, time.Hour)
	require.ErrorIs(t, err, football.ErrTerminalRevalidation, "old poll without durable stall evidence")
	stale := time.Now().UTC().Add(-7 * time.Hour)
	causes, err := json.Marshal([]footballhealth.Cause{
		{Kind: footballhealth.CauseBoundary, Since: stale, Baseline: &live.Match},
		{Kind: footballhealth.CauseUnavailable, Since: stale},
	})
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `UPDATE fixture_source_state SET health_evidence=jsonb_set(
		jsonb_set(health_evidence,'{state,ProgressAt}',to_jsonb($2::timestamptz)),'{state,Causes}',$3::jsonb)
		WHERE fixture_id=$1`, id, stale, causes)
	require.NoError(t, err)
	final.Match.Score.Home = lifecycleInt(2)
	_, err = repo.PersistTerminalRevalidation(ctx, claim.Fence, d, time.Minute, time.Hour)
	require.ErrorIs(t, err, football.ErrTerminalRevalidation, "no retroactive score repair")
	final.Match.Score.Home = lifecycleInt(1)
	final.Match.FinalStage = football.FinalStageExtraTime
	_, err = repo.PersistTerminalRevalidation(ctx, claim.Fence, d, time.Minute, time.Hour)
	require.ErrorIs(t, err, football.ErrTerminalRevalidation, "cannot skip an unobserved period")
	final.Match.FinalStage = football.FinalStageRegulation
	final.Match.ReportedWinner = final.Match.Away.ID
	_, err = repo.PersistTerminalRevalidation(ctx, claim.Fence, d, time.Minute, time.Hour)
	require.ErrorIs(t, err, football.ErrTerminalRevalidation, "winner conflicts with result")
	final.Match.ReportedWinner = final.Match.Home.ID
	ready, err := repo.PersistTerminalRevalidation(ctx, claim.Fence, d, time.Minute, time.Hour)
	require.NoError(t, err)
	require.NotNil(t, ready.TerminalSince)
	require.WithinDuration(t, time.Now(), *ready.TerminalSince, 10*time.Second)
	result, err := repo.ReconcileSourceFixture(ctx, fence.Authority, lifecycleOptions())
	require.NoError(t, err)
	require.False(t, result.Completed)
	require.True(t, result.Fixture.APIStatus.Terminal())
	require.True(t, result.Fixture.TerminalObservedAt.Equal(*ready.TerminalSince))
	require.Equal(t, result.Fixture.ActivatedAt, result.Fixture.LastActivityAt)
	require.Empty(t, result.EventsToDiscover)
	require.Empty(t, result.CleanupEventIDs)

	claim, err = repo.ClaimSourceSession(ctx, fence.Authority, claim.Fence.Generation, uuid.New(), time.Minute)
	require.NoError(t, err)
	_, err = repo.PersistSourceDelivery(ctx, claim.Fence, start, time.Minute)
	require.NoError(t, err)
	_, err = repo.PersistTerminalRevalidation(ctx, claim.Fence, d, time.Minute, time.Hour)
	require.ErrorIs(t, err, football.ErrTerminalRevalidation, "grace must not be backdated")
	_, err = pool.Exec(ctx, "UPDATE fixtures SET terminal_observed_at=$2 WHERE id=$1", id, stale)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, "UPDATE fixture_source_state SET terminal_since=$2 WHERE fixture_id=$1", id, stale)
	require.NoError(t, err)
	_, err = repo.PersistTerminalRevalidation(ctx, claim.Fence, d, time.Minute, time.Hour)
	require.NoError(t, err)
	result, err = repo.ReconcileSourceFixture(ctx, fence.Authority, lifecycleOptions())
	require.NoError(t, err)
	require.True(t, result.Completed)
	require.Equal(t, result.Fixture.ActivatedAt, result.Fixture.LastActivityAt)
	require.Empty(t, result.EventsToDiscover)
	require.Empty(t, result.CleanupEventIDs)
}

// TestTerminalRevalidationRejectsHistoricalChanges leaves all event and health
// evidence untouched when an archival document cannot corroborate settled facts.
func TestTerminalRevalidationRejectsHistoricalChanges(t *testing.T) {
	for _, scenario := range []string{"score", "missing home score", "missing away score", "missing shootout score", "clock", "actor", "new play", "new placeholder", "omitted play", "withdrawal", "partial", "nonterminal", "pending discovery", "unaccepted final", "episode in grace", "permission", "source restricted", "expired lease"} {
		t.Run(scenario, func(t *testing.T) {
			ctx, pool, repo, fence, delivery := terminalRevalidationSetup(t)
			o := delivery.Observation
			switch scenario {
			case "score":
				o.Match.Score.Home = lifecycleInt(2)
			case "missing home score":
				o.Match.Score.Home = nil
			case "missing away score":
				o.Match.Score.Away = nil
			case "missing shootout score":
				o.Match.FinalStage = football.FinalStagePenalties
				o.Match.Shootout.Home = lifecycleInt(5)
				_, err := pool.Exec(ctx, `UPDATE fixtures SET api_status_short='pen',api_status_long='After Penalties',home_penalty=5,away_penalty=4 WHERE id=$1`, fence.Authority.FixtureID)
				require.NoError(t, err)
			case "clock":
				o.Match.Clock.Minute = lifecycleInt(61)
			case "actor":
				o.Inventory.Incidents[0].Actor = &football.Actor{ID: "changed", Name: "Changed scorer"}
			case "new play", "new placeholder":
				added := o.Inventory.Incidents[0]
				added.Ref.PlayID = "new-play"
				if scenario == "new placeholder" {
					added.Actor = nil
				}
				o.Inventory.Incidents = append(o.Inventory.Incidents, added)
			case "omitted play":
				o.Inventory.Incidents = []football.Incident{}
			case "withdrawal":
				o.Inventory.Incidents[0].State = football.IncidentWithdrawn
			case "partial":
				o.Inventory.State = football.InventoryPartial
			case "nonterminal":
				o.Match.Phase, o.Match.FinalStage = football.PhasePlaying, football.FinalStageUnknown
			case "pending discovery":
				_, err := pool.Exec(ctx, `UPDATE event_downstream_workflows SET completed_at=NULL,outcome_class=NULL`)
				require.NoError(t, err)
			case "unaccepted final":
				_, err := pool.Exec(ctx, `UPDATE fixtures SET terminal_observed_at=NULL WHERE id=$1`, fence.Authority.FixtureID)
				require.NoError(t, err)
			case "episode in grace":
				_, err := pool.Exec(ctx, `UPDATE fixture_source_state SET terminal_since=clock_timestamp() WHERE fixture_id=$1`, fence.Authority.FixtureID)
				require.NoError(t, err)
			case "permission":
				delivery.DestructiveAllowed = false
			case "source restricted":
				var now time.Time
				require.NoError(t, pool.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now))
				source := footballhealth.SourceState{Version: footballhealth.Version, Generation: 1,
					Policy: providerintegrity.PolicyPositiveOnly, LastAt: now, IncidentAt: now.Add(-time.Minute)}
				raw, err := json.Marshal(source)
				require.NoError(t, err)
				_, err = pool.Exec(ctx, `UPDATE football_source_health SET generation=$1,policy=$2,last_assessed_at=$3,evidence=$4 WHERE source='espn'`, source.Generation, source.Policy, source.LastAt, raw)
				require.NoError(t, err)
			case "expired lease":
				_, err := pool.Exec(ctx, `UPDATE fixture_source_state SET lease_until=clock_timestamp()-interval '1 second' WHERE fixture_id=$1`, fence.Authority.FixtureID)
				require.NoError(t, err)
			}
			var before string
			require.NoError(t, pool.QueryRow(ctx, `SELECT to_jsonb(s)::text FROM fixture_source_state s WHERE fixture_id=$1`, fence.Authority.FixtureID).Scan(&before))
			_, err := repo.PersistTerminalRevalidation(ctx, fence, delivery, time.Minute, time.Hour)
			if scenario == "expired lease" {
				require.ErrorIs(t, err, football.ErrSourceFence)
			} else {
				require.ErrorIs(t, err, football.ErrTerminalRevalidation)
			}
			var after string
			require.NoError(t, pool.QueryRow(ctx, `SELECT to_jsonb(s)::text FROM fixture_source_state s WHERE fixture_id=$1`, fence.Authority.FixtureID).Scan(&after))
			require.JSONEq(t, before, after, "a rejected archival refresh cannot alter source evidence")
		})
	}
}
