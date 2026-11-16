// Provider source-fence regressions reject obsolete writes and cached effects without treating reviewed mappings as authority.
package pg_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/domain/providerintegrity"
	"github.com/vedantadhobley/found-footy/internal/infra/apifootball"
	"github.com/vedantadhobley/found-footy/internal/infra/pg"
)

// bindMutationESPNFixture records reviewed identity without implicitly transferring ownership.
func bindMutationESPNFixture(t *testing.T, ctx context.Context, pool *pg.Pool, fixtureID int64) football.FixtureBinding {
	t.Helper()
	binding := football.FixtureBinding{FixtureID: fixtureID, Match: football.MatchRef{Source: football.SourceESPN, ID: football.MatchID(fmt.Sprintf("reviewed-%d", fixtureID))}}
	require.NoError(t, pg.NewFootballSourceRepo(pool).BindFixture(ctx, binding))
	return binding
}

// requireMutationSourceFence proves no public-effect payload accompanies rejection.
func requireMutationSourceFence(t *testing.T, result providerintegrity.MutationResult, err error) {
	t.Helper()
	require.ErrorIs(t, err, football.ErrSourceFence)
	require.Equal(t, providerintegrity.MutationResult{}, result)
}

// TestProviderMutationActiveSourceFencePrecedesFreshAndCachedEffects preserves reviewed-only writes but refuses the old owner after assignment.
func TestProviderMutationActiveSourceFencePrecedesFreshAndCachedEffects(t *testing.T) {
	ctx, pool, fixtures := setupRepo(t)
	base := time.Date(2026, 11, 9, 15, 0, 0, 0, time.UTC)
	f := guardedActiveFixture(t, 99601, base, 44, 1, 0)
	require.NoError(t, fixtures.Insert(ctx, f))
	binding := bindMutationESPNFixture(t, ctx, pool, f.ID)
	observedAt := base.Add(30 * time.Second)
	candidate := *f
	minute := 45
	candidate.APIElapsed, candidate.LastPolledAt = &minute, &observedAt
	poll := providerintegrity.HealthPoll{ID: "source-fence-active", At: observedAt, Observations: []providerintegrity.HealthObservation{{
		FixtureID: f.ID, Availability: providerintegrity.AvailabilityUsable, BaselineLastPolled: copyTestTime(f.LastPolledAt),
		Comparison: providerintegrity.FixtureComparison{Stored: guardedFacts(f), Observed: guardedFacts(&candidate)},
	}}}
	health, err := pg.NewProviderHealthRepo(pool).Observe(ctx, poll)
	require.NoError(t, err)
	incoming := guardedEvent(f.ID, f.Home.ID, "Old-owner goal", observedAt)
	audit := guardedDetectedAudit(t, incoming)
	plan := providerintegrity.ActiveMutationPlan{
		Guard:   providerintegrity.ObservationGuard{ObservationID: poll.ID, ObservedAt: poll.At, ExpectedGeneration: health.Generation, RequireHealthReceipt: true},
		Fixture: &candidate, BaselineExists: true, BaselineLastPolled: copyTestTime(f.LastPolledAt),
		LocalPolicy: providerintegrity.PolicyTrusted, WorkflowID: poll.ID,
		Inserts: []providerintegrity.PlannedEventInsert{{Event: incoming, Audit: &audit}},
	}
	repo := pg.NewProviderMutationRepo(pool, providerintegrity.EnforcementShadow)
	first, err := repo.ApplyActive(ctx, plan)
	require.NoError(t, err, "reviewed identity alone must not transfer ownership")
	require.True(t, first.Applied)
	require.NotEmpty(t, first.NewNamedEventIDs, "cached receipt must carry a real post-commit effect")
	before, err := fixtures.Get(ctx, f.ID)
	require.NoError(t, err)
	retry, err := repo.ApplyActive(ctx, plan)
	require.NoError(t, err)
	requireMutationReceiptEqual(t, first, retry)
	_, err = pg.NewFootballSourceRepo(pool).AssignAuthority(ctx, binding, 0)
	require.NoError(t, err)
	// The new owner does not need a live reader for the old owner to lose writes.
	cached, err := repo.ApplyActive(ctx, plan)
	requireMutationSourceFence(t, cached, err)
	plan.Guard.ObservationID += "-fresh"
	plan.Guard.ObservedAt = observedAt.Add(30 * time.Second)
	plan.Fixture.LastPolledAt = &plan.Guard.ObservedAt
	fresh, err := repo.ApplyActive(ctx, plan)
	requireMutationSourceFence(t, fresh, err)
	after, err := fixtures.Get(ctx, f.ID)
	require.NoError(t, err)
	require.Equal(t, before, after)
	var receipts int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM provider_mutation_receipts WHERE fixture_id=$1`, f.ID).Scan(&receipts))
	require.Equal(t, 1, receipts, "source rejection must not create a retry receipt")
}

// TestProviderMutationPassiveSourceFencePrecedesFreshAndCachedEffects covers both ingest and staging under the same unconditional ownership rule.
func TestProviderMutationPassiveSourceFencePrecedesFreshAndCachedEffects(t *testing.T) {
	ctx, pool, fixtures := setupRepo(t)
	base := time.Date(2026, 11, 9, 16, 0, 0, 0, time.UTC)
	for i, mode := range []providerintegrity.MutationMode{providerintegrity.MutationModeIngest, providerintegrity.MutationModeStaging} {
		t.Run(string(mode), func(t *testing.T) {
			f := makeStaging(99610+int64(i), base.Add(time.Hour))
			// Runtime inputs are normalized; the shared CRUD helper deliberately
			// uses wire casing, which receipt decoding canonicalizes to lowercase.
			f.APIStatus.Short = apifootball.StatusNotStarted
			require.NoError(t, fixtures.Insert(ctx, f))
			binding := bindMutationESPNFixture(t, ctx, pool, f.ID)
			observedAt := base.Add(time.Duration(i) * time.Minute)
			candidate := *f
			candidate.Home.Name, candidate.LastPolledAt = "Reviewed legacy name", &observedAt
			plan := providerintegrity.FixtureMutationPlan{
				Guard: providerintegrity.ObservationGuard{ObservationID: "source-fence-" + string(mode), ObservedAt: observedAt},
				Mode:  mode, Fixture: &candidate, BaselineExists: true, LocalPolicy: providerintegrity.PolicyTrusted,
			}
			repo := pg.NewProviderMutationRepo(pool, providerintegrity.EnforcementShadow)
			first, err := repo.ApplyFixture(ctx, plan)
			require.NoError(t, err, "mapping without authority must keep the legacy writer eligible")
			require.True(t, first.Applied)
			require.NotNil(t, first.Fixture)
			before, err := fixtures.Get(ctx, f.ID)
			require.NoError(t, err)
			retry, err := repo.ApplyFixture(ctx, plan)
			require.NoError(t, err)
			requireMutationReceiptEqual(t, first, retry)
			_, err = pg.NewFootballSourceRepo(pool).AssignAuthority(ctx, binding, 0)
			require.NoError(t, err)
			cached, err := repo.ApplyFixture(ctx, plan)
			requireMutationSourceFence(t, cached, err)
			plan.Guard.ObservationID += "-fresh"
			plan.Guard.ObservedAt = observedAt.Add(30 * time.Second)
			plan.Fixture.LastPolledAt = &plan.Guard.ObservedAt
			fresh, err := repo.ApplyFixture(ctx, plan)
			requireMutationSourceFence(t, fresh, err)
			after, err := fixtures.Get(ctx, f.ID)
			require.NoError(t, err)
			require.Equal(t, before, after)
		})
	}
}

// TestProviderMutationRejectsNativeOriginWithoutAuthority also rejects a forged legacy origin on incoming plans.
func TestProviderMutationRejectsNativeOriginWithoutAuthority(t *testing.T) {
	ctx, pool, fixtures := setupRepo(t)
	created, err := pg.NewFootballSourceRepo(pool).ImportFixture(ctx, nativeFixtureImport())
	require.NoError(t, err)
	before, err := fixtures.Get(ctx, created.Binding.FixtureID)
	require.NoError(t, err)
	_, err = pg.NewFootballSourceRepo(pool).CurrentSourceState(ctx, before.ID)
	require.ErrorIs(t, err, football.ErrSourceNotFound)
	for _, origin := range []football.Source{"", football.SourceAPIFootball, football.SourceESPN} {
		candidate := *before
		candidate.OriginSource = origin
		at := before.LastPolledAt.Add(time.Minute)
		candidate.LastPolledAt = &at
		guard := providerintegrity.ObservationGuard{ObservationID: "native-origin-" + string(origin), ObservedAt: at}
		repo := pg.NewProviderMutationRepo(pool, providerintegrity.EnforcementShadow)
		for _, mode := range []providerintegrity.MutationMode{providerintegrity.MutationModeIngest, providerintegrity.MutationModeStaging} {
			result, err := repo.ApplyFixture(ctx, providerintegrity.FixtureMutationPlan{
				Guard: guard, Mode: mode, Fixture: &candidate, BaselineExists: true,
				BaselineLastPolled: copyTestTime(before.LastPolledAt), LocalPolicy: providerintegrity.PolicyTrusted,
			})
			requireMutationSourceFence(t, result, err)
		}
		guard.RequireHealthReceipt = true
		result, err := repo.ApplyActive(ctx, providerintegrity.ActiveMutationPlan{
			Guard: guard, Fixture: &candidate, BaselineExists: true, BaselineLastPolled: copyTestTime(before.LastPolledAt),
			LocalPolicy: providerintegrity.PolicyTrusted, WorkflowID: guard.ObservationID,
		})
		requireMutationSourceFence(t, result, err)
	}
	after, err := fixtures.Get(ctx, before.ID)
	require.NoError(t, err)
	require.Equal(t, before, after)
	var receipts int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM provider_mutation_receipts WHERE fixture_id=$1`, before.ID).Scan(&receipts))
	require.Zero(t, receipts)
}
