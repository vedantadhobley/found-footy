// Native health regressions exercise real ordered receipts, canonical policy, authority recovery and migration without a live provider.
package pg_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/domain/footballhealth"
	"github.com/vedantadhobley/found-footy/internal/domain/providerintegrity"
	"github.com/vedantadhobley/found-footy/internal/infra/pg"
	"github.com/vedantadhobley/found-footy/migrations"
)

// nativeHealthSetup admits one real ready observation and searchable occurrence;
// canonical confirmation remains the existing source reconciliation operation.
func nativeHealthSetup(t *testing.T, mode providerintegrity.EnforcementMode) (context.Context, *pg.Pool, *pg.FootballSourceRepo, football.SourceFence, football.Observation) {
	t.Helper()
	return nativeHealthWithGoal(t, mode, time.Nanosecond)
}

// nativeHealthWithGoal uses the real discovery latch both before and after confirmation.
func nativeHealthWithGoal(t *testing.T, mode providerintegrity.EnforcementMode, window time.Duration) (context.Context, *pg.Pool, *pg.FootballSourceRepo, football.SourceFence, football.Observation) {
	t.Helper()
	ctx, pool, _, fence, _ := nativeEventSetup(t)
	require.NoError(t, pg.NewFootballIdentityRepo(pool).BindCompetition(ctx, football.SourceESPN, "league", 39))
	repo, err := pg.NewFootballSourceRepoWithHealth(pool, mode)
	require.NoError(t, err)
	delivery, snapshot := nextNativeEvidenceDelivery(t, ctx, repo, fence)
	observation := *snapshot
	one, zero, minute := 1, 0, 60
	observation.Match.Clock = football.Clock{Minute: &minute, Period: football.PeriodSecondHalf}
	observation.Match.Score = football.Score{Home: &one, Away: &zero}
	delivery.Observation = &observation
	delivery.DestructiveAllowed = true
	_, err = repo.PersistSourceDelivery(ctx, fence, delivery, time.Minute)
	require.NoError(t, err)
	result, err := repo.ReconcileSourceFixture(ctx, fence.Authority, pg.NativeReconcileOptions{LifecycleEnabled: true, DestructiveAllowed: true, ConfirmationWindow: window})
	require.NoError(t, err)
	require.Len(t, result.Events, 1)
	require.Equal(t, window == time.Nanosecond, result.Events[0].DownstreamTriggered)
	require.NotNil(t, result.Health)
	require.Equal(t, providerintegrity.PolicyTrusted, result.Health.AppliedPolicy)
	return ctx, pool, repo, fence, observation
}

// TestNativeHealthVARBeforeDiscovery reproduces a score rollback while a goal
// is still inside its first minute. Only the same play's withdrawal explains it.
func TestNativeHealthVARBeforeDiscovery(t *testing.T) {
	ctx, pool, repo, fence, snapshot := nativeHealthWithGoal(t, providerintegrity.EnforcementEnforce, time.Minute)
	options := pg.NativeReconcileOptions{LifecycleEnabled: true, DestructiveAllowed: true}
	goal := snapshot.Inventory.Incidents[0]
	zero := 0
	snapshot.Match.Score.Home = &zero
	snapshot.Inventory.Incidents = []football.Incident{}
	persistNativeHealthSnapshot(t, ctx, repo, fence, snapshot)
	held, err := repo.ReconcileSourceFixture(ctx, fence.Authority, options)
	require.NoError(t, err)
	require.Equal(t, providerintegrity.PolicyPositiveOnly, held.Health.AppliedPolicy)
	require.Equal(t, 1, *held.Fixture.HomeScore)

	snapshot.Inventory.State = football.InventoryPartial
	snapshot.Inventory.Incidents = []football.Incident{{Ref: goal.Ref, State: football.IncidentWithdrawn}}
	persistNativeHealthSnapshot(t, ctx, repo, fence, snapshot)
	pending, err := repo.ReconcileSourceFixture(ctx, fence.Authority, options)
	require.NoError(t, err)
	require.Equal(t, providerintegrity.PolicyTrusted, pending.Health.AppliedPolicy)
	require.Zero(t, *pending.Fixture.HomeScore)
	require.Len(t, pending.Events, 1)
	require.Empty(t, pending.EventsToDiscover)
	require.Empty(t, pending.EventsToWarm)
	occurrence, evidence := nativeEpisode(t, ctx, repo, fence)
	require.Equal(t, football.EvidenceWithdrawn, evidence.State)
	require.NotNil(t, evidence.Since)
	require.NotNil(t, pending.NextDeadline)
	require.Equal(t, evidence.Since.Add(time.Minute), *pending.NextDeadline)

	// Shorten only the disposable test's removal window to cross its deadline.
	options.RemovalWindow = time.Nanosecond
	removed, err := repo.ReconcileSourceFixture(ctx, fence.Authority, options)
	require.NoError(t, err)
	require.Empty(t, removed.Events)
	require.Equal(t, []uuid.UUID{*occurrence.CurrentEventID}, removed.CleanupEventIDs)
	var launches, receipts int
	require.NoError(t, pool.QueryRow(ctx, `SELECT
		(SELECT count(*) FROM event_downstream_workflows WHERE event_id=$1),
		(SELECT count(*) FROM event_log WHERE event_id=$1 AND event_type='event.removed')`,
		*occurrence.CurrentEventID).Scan(&launches, &receipts))
	require.Zero(t, launches)
	require.Equal(t, 1, receipts)
}

// persistNativeHealthSnapshot advances only a real disposable source receipt.
func persistNativeHealthSnapshot(t *testing.T, ctx context.Context, repo *pg.FootballSourceRepo, fence football.SourceFence, observation football.Observation) football.SourceDelivery {
	t.Helper()
	delivery, _ := nextNativeEvidenceDelivery(t, ctx, repo, fence)
	delivery.Observation = &observation
	delivery.DestructiveAllowed = true
	_, err := repo.PersistSourceDelivery(ctx, fence, delivery, time.Minute)
	require.NoError(t, err)
	return delivery
}

// TestNativeHealthSeparatesShadowAndEnforcement retains the original score
// cause even after shadow mode applied the lower score to canonical storage.
func TestNativeHealthSeparatesShadowAndEnforcement(t *testing.T) {
	for _, mode := range []providerintegrity.EnforcementMode{providerintegrity.EnforcementEnforce, providerintegrity.EnforcementShadow} {
		t.Run(string(mode), func(t *testing.T) {
			ctx, pool, repo, fence, observation := nativeHealthSetup(t, mode)
			zero := 0
			observation.Match.Score.Home = &zero
			delivery := persistNativeHealthSnapshot(t, ctx, repo, fence, observation)
			var before, after string
			require.NoError(t, pool.QueryRow(ctx, `SELECT health_evidence::text FROM fixture_source_state WHERE fixture_id=$1`, fence.Authority.FixtureID).Scan(&before))
			_, err := repo.PersistSourceDelivery(ctx, fence, delivery, time.Minute)
			require.NoError(t, err)
			require.NoError(t, pool.QueryRow(ctx, `SELECT health_evidence::text FROM fixture_source_state WHERE fixture_id=$1`, fence.Authority.FixtureID).Scan(&after))
			require.JSONEq(t, before, after, "receipt retry is not another health observation")
			for range 2 {
				result, err := repo.ReconcileSourceFixture(ctx, fence.Authority, pg.NativeReconcileOptions{LifecycleEnabled: true, DestructiveAllowed: true})
				require.NoError(t, err)
				require.Equal(t, providerintegrity.PolicyPositiveOnly, result.Health.RecommendedPolicy)
				if mode == providerintegrity.EnforcementEnforce {
					require.Equal(t, 1, *result.Fixture.HomeScore)
					require.Equal(t, providerintegrity.PolicyPositiveOnly, result.Health.AppliedPolicy)
				} else {
					require.Zero(t, *result.Fixture.HomeScore)
					require.Equal(t, providerintegrity.PolicyTrusted, result.Health.AppliedPolicy)
				}
			}
			one := 1
			observation.Match.Score.Home = &one
			persistNativeHealthSnapshot(t, ctx, repo, fence, observation)
			decision, err := repo.RefreshSourceHealth(ctx, fence.Authority)
			require.NoError(t, err)
			require.Equal(t, providerintegrity.PolicyTrusted, decision.RecommendedPolicy)
		})
	}
}

// TestNativeHealthPartialOmissionAndExplicitWithdrawal keeps list coverage
// separate from explicit native cancellation proof and clock availability.
func TestNativeHealthPartialOmissionAndExplicitWithdrawal(t *testing.T) {
	ctx, _, repo, fence, observation := nativeHealthSetup(t, providerintegrity.EnforcementEnforce)
	goal := observation.Inventory.Incidents[0]
	observation.Inventory = football.IncidentInventory{State: football.InventoryPartial}
	persistNativeHealthSnapshot(t, ctx, repo, fence, observation)
	decision, err := repo.RefreshSourceHealth(ctx, fence.Authority)
	require.NoError(t, err)
	require.Equal(t, providerintegrity.PolicyTrusted, decision.RecommendedPolicy, "partial inventory is not disappearance proof")
	goal.State = football.IncidentWithdrawn
	observation.Inventory.Incidents = []football.Incident{goal}
	zero := 0
	observation.Match.Score.Home = &zero
	persistNativeHealthSnapshot(t, ctx, repo, fence, observation)
	decision, err = repo.RefreshSourceHealth(ctx, fence.Authority)
	require.NoError(t, err)
	require.Equal(t, providerintegrity.PolicyTrusted, decision.RecommendedPolicy, "explicit goal cancellation explains the score decrease")
	state, err := repo.CurrentSourceState(ctx, fence.Authority.FixtureID)
	require.NoError(t, err)
	require.True(t, state.DestructiveAllowed)
}

// TestNativeHealthOutagePreservesCauseAcrossClaim never uses an expired ready
// flag, a shadow setting or a replacement reader to forget degraded evidence.
func TestNativeHealthOutagePreservesCauseAcrossClaim(t *testing.T) {
	ctx, pool, repo, fence, observation := nativeHealthSetup(t, providerintegrity.EnforcementShadow)
	zero := 0
	observation.Match.Score.Home = &zero
	persistNativeHealthSnapshot(t, ctx, repo, fence, observation)
	_, err := pool.Exec(ctx, `UPDATE fixture_source_state SET lease_until=clock_timestamp()-interval '1 second' WHERE fixture_id=$1`, fence.Authority.FixtureID)
	require.NoError(t, err)
	decision, err := repo.RefreshSourceHealth(ctx, fence.Authority)
	require.NoError(t, err)
	require.Equal(t, providerintegrity.PolicyRejected, decision.AppliedPolicy, "shadow never restores acquisition eligibility")
	claim, err := repo.ClaimSourceSession(ctx, fence.Authority, fence.Generation, uuid.New(), time.Minute)
	require.NoError(t, err)
	start := football.SourceDelivery{Ordinal: 1, Continuity: 1, State: football.AcquisitionCatchingUp, ReceivedAt: time.Now().UTC()}
	_, err = repo.PersistSourceDelivery(ctx, claim.Fence, start, time.Minute)
	require.NoError(t, err)
	start.Ordinal, start.WireMID, start.State, start.Observation = 2, 10, football.AcquisitionReady, &observation
	start.DestructiveAllowed = true
	_, err = repo.PersistSourceDelivery(ctx, claim.Fence, start, time.Minute)
	require.NoError(t, err)
	decision, err = repo.RefreshSourceHealth(ctx, fence.Authority)
	require.NoError(t, err)
	require.Equal(t, providerintegrity.PolicyPositiveOnly, decision.RecommendedPolicy, "the original pre-regression score cause survives the claim")
}

// TestNativeHealthFinalFenceRollsBackEvidence preserves source and fixture
// health together when the ordered delivery cannot retain its writer lease.
func TestNativeHealthFinalFenceRollsBackEvidence(t *testing.T) {
	ctx, pool, repo, fence, observation := nativeHealthSetup(t, providerintegrity.EnforcementEnforce)
	var before string
	require.NoError(t, pool.QueryRow(ctx, `SELECT to_jsonb(s)::text FROM fixture_source_state s WHERE fixture_id=$1`, fence.Authority.FixtureID).Scan(&before))
	_, err := pool.Exec(ctx, `CREATE FUNCTION fail_health_delivery() RETURNS trigger AS $$ BEGIN IF NEW.delivery_ordinal>OLD.delivery_ordinal THEN NEW.lease_until:=clock_timestamp()-interval '1 second'; END IF; RETURN NEW; END $$ LANGUAGE plpgsql;
		CREATE TRIGGER fail_health_delivery BEFORE UPDATE ON fixture_source_state FOR EACH ROW EXECUTE FUNCTION fail_health_delivery()`)
	require.NoError(t, err)
	delivery, _ := nextNativeEvidenceDelivery(t, ctx, repo, fence)
	zero := 0
	observation.Match.Score.Home = &zero
	delivery.Observation = &observation
	_, err = repo.PersistSourceDelivery(ctx, fence, delivery, time.Minute)
	require.ErrorIs(t, err, football.ErrSourceFence)
	var after string
	require.NoError(t, pool.QueryRow(ctx, `SELECT to_jsonb(s)::text FROM fixture_source_state s WHERE fixture_id=$1`, fence.Authority.FixtureID).Scan(&after))
	require.JSONEq(t, before, after)
}

// TestNativeHealthMigrationPreservesStateAndRejectsCorruption upgrades only
// the missing suffix; it never seeds native trust from legacy provider history.
func TestNativeHealthMigrationPreservesStateAndRejectsCorruption(t *testing.T) {
	ctx, pool, repo, fence, _ := nativeHealthSetup(t, providerintegrity.EnforcementEnforce)
	require.NoError(t, pool.Migrate(ctx, migrations.FS))
	var before, after string
	require.NoError(t, pool.QueryRow(ctx, `SELECT (to_jsonb(s)-'health_evidence')::text FROM fixture_source_state s WHERE fixture_id=$1`, fence.Authority.FixtureID).Scan(&before))
	_, err := pool.Exec(ctx, `ALTER TABLE fixture_source_state DROP CONSTRAINT fixture_source_state_health_check;
		ALTER TABLE fixture_source_state DROP COLUMN health_evidence;
		DROP TABLE football_source_health;
		DELETE FROM schema_migrations WHERE version>='20261116_03_native_source_health'`)
	require.NoError(t, err)
	require.NoError(t, pool.Migrate(ctx, migrations.FS))
	require.NoError(t, pool.Migrate(ctx, migrations.FS))
	require.NoError(t, pool.VerifyMigrations(ctx, migrations.FS))
	require.NoError(t, pool.QueryRow(ctx, `SELECT (to_jsonb(s)-'health_evidence')::text FROM fixture_source_state s WHERE fixture_id=$1`, fence.Authority.FixtureID).Scan(&after))
	require.JSONEq(t, before, after)
	var raw []byte
	require.NoError(t, pool.QueryRow(ctx, `SELECT health_evidence FROM fixture_source_state WHERE fixture_id=$1`, fence.Authority.FixtureID).Scan(&raw))
	require.Empty(t, raw)
	_, err = pool.Exec(ctx, `UPDATE fixture_source_state SET health_evidence='{"version":1,"state":{"Version":900}}' WHERE fixture_id=$1`, fence.Authority.FixtureID)
	require.NoError(t, err)
	_, err = repo.RefreshSourceHealth(ctx, fence.Authority)
	require.Error(t, err, "unknown nested evidence is not an empty healthy baseline")
}

// TestNativeHealthDoesNotInventAnInitialDelivery keeps enabling local policy
// from treating a previous component-only snapshot as fresh health evidence.
func TestNativeHealthDoesNotInventAnInitialDelivery(t *testing.T) {
	ctx, pool, _, fence, _ := nativeEventSetup(t)
	repo, err := pg.NewFootballSourceRepoWithHealth(pool, providerintegrity.EnforcementEnforce)
	require.NoError(t, err)
	decision, err := repo.RefreshSourceHealth(ctx, fence.Authority)
	require.NoError(t, err)
	require.Equal(t, providerintegrity.PolicyRejected, decision.AppliedPolicy)
	state, err := repo.CurrentSourceState(ctx, fence.Authority.FixtureID)
	require.NoError(t, err)
	persistNativeHealthSnapshot(t, ctx, repo, fence, *state.Observation)
	decision, err = repo.RefreshSourceHealth(ctx, fence.Authority)
	require.NoError(t, err)
	require.Equal(t, providerintegrity.PolicyTrusted, decision.AppliedPolicy)
}

// TestNativeHealthSourceGenerationResetsOldDestructiveCredit covers a source
// restriction and recovery that both happened before this fixture reread it.
func TestNativeHealthSourceGenerationResetsOldDestructiveCredit(t *testing.T) {
	ctx, pool, repo, fence, observation := nativeHealthSetup(t, providerintegrity.EnforcementEnforce)
	occurrence, evidence := nativeEpisode(t, ctx, repo, fence)
	positiveSince := *evidence.Since
	var raw []byte
	require.NoError(t, pool.QueryRow(ctx, `SELECT evidence FROM football_source_health WHERE source='espn'`).Scan(&raw))
	var source footballhealth.SourceState
	require.NoError(t, json.Unmarshal(raw, &source))
	source.Generation += 2
	raw, err := json.Marshal(source)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `UPDATE football_source_health SET generation=$1,evidence=$2 WHERE source='espn'`, source.Generation, raw)
	require.NoError(t, err)
	persistNativeHealthSnapshot(t, ctx, repo, fence, observation)
	require.NoError(t, pool.QueryRow(ctx, `SELECT evidence->'evidence' FROM source_occurrences WHERE id=$1`, occurrence.ID).Scan(&raw))
	var updated football.IncidentEvidence
	require.NoError(t, json.Unmarshal(raw, &updated))
	require.True(t, positiveSince.Equal(*updated.Since), "positive confirmation continuity survives a policy-only reset")
	require.NotNil(t, updated.DestructiveSince)
	require.True(t, updated.DestructiveSince.After(positiveSince), "old destructive time cannot bridge missed policy generations")
}

// TestNativeHealthWatchdogDoesNotInventDelivery proves database assessments
// cannot advance the receipt time used to certify whole-source recovery.
func TestNativeHealthWatchdogDoesNotInventDelivery(t *testing.T) {
	ctx, pool, repo, fence, observation := nativeHealthSetup(t, providerintegrity.EnforcementEnforce)
	read := func() time.Time {
		var at time.Time
		require.NoError(t, pool.QueryRow(ctx, `SELECT (health_evidence->>'delivered_at')::timestamptz FROM fixture_source_state WHERE fixture_id=$1`, fence.Authority.FixtureID).Scan(&at))
		return at
	}
	before := read()
	for range 3 {
		_, err := repo.RefreshSourceHealth(ctx, fence.Authority)
		require.NoError(t, err)
	}
	require.True(t, before.Equal(read()), "DB-only polls are not new source controls")
	persistNativeHealthSnapshot(t, ctx, repo, fence, observation)
	require.True(t, read().After(before), "a new ordered delivery supplies fresh evidence")
}

// TestNativeHealthHeartbeatsDoNotCertifyRecovery separates ordered transport
// liveness from an independent upstream match document, including upgrades.
func TestNativeHealthHeartbeatsDoNotCertifyRecovery(t *testing.T) {
	ctx, pool, repo, fence, observation := nativeHealthSetup(t, providerintegrity.EnforcementEnforce)
	read := func() *time.Time {
		var at *time.Time
		require.NoError(t, pool.QueryRow(ctx, `SELECT (health_evidence->>'document_at')::timestamptz FROM fixture_source_state WHERE fixture_id=$1`, fence.Authority.FixtureID).Scan(&at))
		return at
	}
	heartbeat := func() {
		d, _ := nextNativeEvidenceDelivery(t, ctx, repo, fence)
		d.Observation = nil
		d.WireMID--
		_, err := repo.PersistSourceDelivery(ctx, fence, d, time.Minute)
		require.NoError(t, err)
		_, err = repo.RefreshSourceHealth(ctx, fence.Authority)
		require.NoError(t, err)
	}
	first := read()
	require.NotNil(t, first)
	heartbeat()
	require.Equal(t, first, read())
	_, err := pool.Exec(ctx, `UPDATE fixture_source_state SET health_evidence=health_evidence-'document_at' WHERE fixture_id=$1`, fence.Authority.FixtureID)
	require.NoError(t, err)
	heartbeat()
	require.Nil(t, read())
	persistNativeHealthSnapshot(t, ctx, repo, fence, observation)
	require.True(t, read().After(*first))
}

// TestNativeHealthExpiredPeerRecovery exercises the real coverage join, probe
// upgrade, held watchdog restart and recovery generation in disposable Postgres.
func TestNativeHealthExpiredPeerRecovery(t *testing.T) {
	ctx, pool, _ := setupRepo(t)
	repo, err := pg.NewFootballSourceRepoWithHealth(pool, providerintegrity.EnforcementEnforce)
	require.NoError(t, err)
	var peers []football.SourceAuthority
	for i, id := range []football.MatchID{"401900001", "401900002", "401900003"} {
		in := nativeFeedImport()
		in.Match.Ref.ID, in.Match.Kickoff = id, in.ObservedAt
		created, err := repo.ImportFixture(ctx, in)
		require.NoError(t, err)
		target, err := repo.PrepareFixtureFeed(ctx, created.Binding, nativeFeedPolicy(in.ObservedAt))
		require.NoError(t, err)
		require.NotNil(t, target)
		peers = append(peers, target.Authority)
		session := claimRecoverySource(t, ctx, repo, target.Authority)
		in.Match.Phase = football.PhasePlaying
		if i == 2 {
			in.Match.Phase, in.Match.FinalStage = football.PhaseFinished, football.FinalStageRegulation
		}
		d := football.SourceDelivery{Ordinal: 2, Continuity: 1, State: football.AcquisitionReady, WireMID: 1,
			ReceivedAt: in.ObservedAt, Observation: &football.Observation{Match: in.Match,
				Inventory: football.IncidentInventory{State: football.InventoryComplete, Incidents: []football.Incident{}}}}
		_, err = repo.PersistSourceDelivery(ctx, session.Fence, d, time.Minute)
		require.NoError(t, err)
		if i == 2 {
			d.Ordinal, d.State, d.Observation = 3, football.AcquisitionUnavailable, nil
			d.Failure = &football.SourceFailure{Reason: football.SourceFailureProtocol, RetryAfter: time.Hour}
			_, err = repo.PersistSourceDelivery(ctx, session.Fence, d, time.Minute)
			require.NoError(t, err)
			require.NoError(t, repo.ReleaseSourceSession(ctx, session.Fence))
			held, err := repo.PrepareFixtureFeed(ctx, created.Binding, nativeFeedPolicy(in.ObservedAt))
			require.NoError(t, err)
			require.Nil(t, held, "watchdog must honor the parked reader's hold")
		}
	}
	var now time.Time
	require.NoError(t, pool.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now))
	source := footballhealth.SourceState{Version: footballhealth.Version, Generation: 1,
		Policy: providerintegrity.PolicyPositiveOnly, LastAt: now.Add(-35 * time.Second), IncidentAt: now.Add(-2 * time.Minute),
		Probes: []footballhealth.Probe{{At: now.Add(-70 * time.Second), Witnesses: 2}, {At: now.Add(-35 * time.Second), Witnesses: 2}}}
	raw, err := json.Marshal(source)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `UPDATE football_source_health SET generation=$1,policy=$2,last_assessed_at=$3,evidence=$4 WHERE source='espn'`,
		source.Generation, source.Policy, source.LastAt, raw)
	require.NoError(t, err)
	decision, err := repo.RefreshSourceHealth(ctx, peers[2])
	require.NoError(t, err)
	require.Equal(t, 3, decision.Requested)
	require.Equal(t, 2, decision.Ready)
	require.Equal(t, providerintegrity.PolicyTrusted, decision.SourcePolicy)
	require.EqualValues(t, 2, decision.SourceGeneration)
	require.Equal(t, providerintegrity.PolicyRejected, decision.AppliedPolicy, "expired peer must stay fenced")
}

// TestNativeHealthComponentRepositoryCannotBypassRuntimePolicy prevents an
// accidentally unconfigured caller from ignoring an authority's retained health.
func TestNativeHealthComponentRepositoryCannotBypassRuntimePolicy(t *testing.T) {
	ctx, pool, repo, fence, _ := nativeHealthSetup(t, providerintegrity.EnforcementEnforce)
	bare := pg.NewFootballSourceRepo(pool)
	delivery, _ := nextNativeEvidenceDelivery(t, ctx, repo, fence)
	_, err := bare.PersistSourceDelivery(ctx, fence, delivery, time.Minute)
	require.ErrorIs(t, err, football.ErrSourceFence)
	_, err = bare.ReconcileSourceFixture(ctx, fence.Authority, pg.NativeReconcileOptions{DestructiveAllowed: true})
	require.ErrorIs(t, err, football.ErrSourceFence)
	_, err = bare.ClaimSourceSession(ctx, fence.Authority, fence.Generation, uuid.New(), time.Minute)
	require.ErrorIs(t, err, football.ErrSourceFence)
}
