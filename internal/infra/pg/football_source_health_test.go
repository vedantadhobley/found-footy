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
	result, err := repo.ReconcileSourceFixture(ctx, fence.Authority, pg.NativeReconcileOptions{LifecycleEnabled: true, DestructiveAllowed: true, ConfirmationWindow: time.Nanosecond})
	require.NoError(t, err)
	require.Len(t, result.Events, 1)
	require.True(t, result.Events[0].DownstreamTriggered)
	require.NotNil(t, result.Health)
	require.Equal(t, providerintegrity.PolicyTrusted, result.Health.AppliedPolicy)
	return ctx, pool, repo, fence, observation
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
