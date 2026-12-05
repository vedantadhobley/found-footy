// Legacy health source fences prevent fresh and cached evidence from crossing a native authority boundary.
package pg_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/domain/providerintegrity"
	"github.com/vedantadhobley/found-footy/internal/infra/pg"
)

// legacyHealthSnapshot captures only the legacy evidence namespace so source
// assignments cannot conceal unintended provider/fixture/receipt mutations.
func legacyHealthSnapshot(t *testing.T, ctx context.Context, pool *pg.Pool) string {
	t.Helper()
	var state string
	require.NoError(t, pool.QueryRow(ctx, `SELECT jsonb_build_object(
		'provider',(SELECT to_jsonb(p) FROM provider_health p WHERE id=1),
		'fixtures',(SELECT COALESCE(jsonb_agg(to_jsonb(f) ORDER BY fixture_id),'[]'::jsonb) FROM provider_fixture_health f),
		'polls',(SELECT COALESCE(jsonb_agg(to_jsonb(p) ORDER BY poll_id),'[]'::jsonb) FROM provider_health_polls p))::text`).Scan(&state))
	return state
}

// TestProviderHealthSourceFencePrecedesFreshAndCachedReceipts permits mappings
// but rejects a transferred fixture before changing or returning legacy health.
func TestProviderHealthSourceFencePrecedesFreshAndCachedReceipts(t *testing.T) {
	ctx, pool, fixtures := setupRepo(t)
	repo, sources := pg.NewProviderHealthRepo(pool), pg.NewFootballSourceRepo(pool)
	const transferredID, legacyID, nativeID = int64(997501), int64(997502), int64(997503)
	for _, id := range []int64{transferredID, legacyID, nativeID} {
		f := makeStaging(id, healthPoll(0).At)
		if id == nativeID {
			f.OriginSource = football.SourceESPN
		}
		require.NoError(t, fixtures.Insert(ctx, f))
	}
	binding := bindMutationESPNFixture(t, ctx, pool, transferredID)
	prior := healthPoll(0, healthObservation(transferredID, 65))
	_, err := repo.Observe(ctx, prior)
	require.NoError(t, err, "a reviewed mapping alone does not transfer health authority")
	failure := providerintegrity.FetchFailureEvidence{PollID: "legacy-failed-before-transfer", ObservedAt: healthPoll(1).At,
		Attempt: 1, Failures: []providerintegrity.HealthObservation{{FixtureID: transferredID, Availability: providerintegrity.AvailabilityTransport}}}
	require.NoError(t, repo.RecordFetchFailure(ctx, failure))
	_, err = sources.AssignAuthority(ctx, binding, 0)
	require.NoError(t, err, "ownership does not require a running reader")
	// An old release could have recorded native-origin health. Source fencing
	// must precede replaying such a receipt, not only new state writes.
	_, err = pool.Exec(ctx, `INSERT INTO provider_health_polls(poll_id,observed_at,result) VALUES('native-old-receipt',$1,'{}'::jsonb)`, healthPoll(2).At)
	require.NoError(t, err)
	before := legacyHealthSnapshot(t, ctx, pool)
	for _, poll := range []providerintegrity.HealthPoll{
		prior,
		healthPoll(3, healthObservation(transferredID, 66)),
		healthPoll(4, healthObservation(legacyID, 66), healthObservation(transferredID, 66)),
		healthPoll(5, healthObservation(nativeID, 66)),
		{ID: "native-old-receipt", At: healthPoll(2).At, Observations: []providerintegrity.HealthObservation{healthObservation(nativeID, 65)}},
	} {
		out, err := repo.Observe(ctx, poll)
		require.ErrorIs(t, err, football.ErrSourceFence)
		require.Equal(t, providerintegrity.HealthResult{}, out, "obsolete receipt cannot escape as a usable result")
		require.JSONEq(t, before, legacyHealthSnapshot(t, ctx, pool), "the whole mixed poll must roll back")
	}
	for _, operation := range []string{"cached", "new-attempt", "fresh-native", "mixed"} {
		attempt := failure
		switch operation {
		case "new-attempt":
			attempt.Attempt++
		case "fresh-native":
			attempt.PollID = "native-failure"
			attempt.Failures = []providerintegrity.HealthObservation{{FixtureID: nativeID, Availability: providerintegrity.AvailabilityContract}}
		case "mixed":
			attempt.PollID = "mixed-failure"
			attempt.Failures = append([]providerintegrity.HealthObservation{{FixtureID: legacyID, Availability: providerintegrity.AvailabilityTransport}}, attempt.Failures...)
		}
		require.ErrorIs(t, repo.RecordFetchFailure(ctx, attempt), football.ErrSourceFence, operation)
		require.JSONEq(t, before, legacyHealthSnapshot(t, ctx, pool))
	}
}

// TestProviderHealthSourceFenceWaitsForAuthorityCommit proves both success and
// failure evidence recheck ownership after a blocking native transfer commit.
func TestProviderHealthSourceFenceWaitsForAuthorityCommit(t *testing.T) {
	ctx, pool, fixtures := setupRepo(t)
	repo := pg.NewProviderHealthRepo(pool)
	for index, operation := range []string{"observe", "failure"} {
		t.Run(operation, func(t *testing.T) {
			id := int64(997510 + index)
			require.NoError(t, fixtures.Insert(ctx, makeStaging(id, healthPoll(0).At)))
			binding := bindMutationESPNFixture(t, ctx, pool, id)
			barrier, err := pool.Begin(ctx)
			require.NoError(t, err)
			defer func() { _ = barrier.Rollback(ctx) }()
			_, err = barrier.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, id)
			require.NoError(t, err)
			_, err = barrier.Exec(ctx, `INSERT INTO fixture_source_authorities(fixture_id,authority_epoch,source,external_id) VALUES($1,1,$2,$3)`, id, binding.Match.Source, binding.Match.ID)
			require.NoError(t, err)
			_, err = barrier.Exec(ctx, `INSERT INTO fixture_source_state(fixture_id,authority_epoch) VALUES($1,1)`, id)
			require.NoError(t, err)
			result := make(chan error, 1)
			go func() {
				if operation == "observe" {
					_, err := repo.Observe(ctx, healthPoll(0, healthObservation(id, 65)))
					result <- err
					return
				}
				result <- repo.RecordFetchFailure(ctx, providerintegrity.FetchFailureEvidence{PollID: "blocked-failure", ObservedAt: healthPoll(0).At, Attempt: 1,
					Failures: []providerintegrity.HealthObservation{{FixtureID: id, Availability: providerintegrity.AvailabilityTransport}}})
			}()
			require.Eventually(t, func() bool {
				var waiting bool
				err := pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pg_stat_activity WHERE datname=current_database() AND wait_event='advisory' AND query LIKE '%pg_advisory_xact_lock%')`).Scan(&waiting)
				return err == nil && waiting
			}, 5*time.Second, 10*time.Millisecond)
			require.NoError(t, barrier.Commit(ctx))
			select {
			case err := <-result:
				require.ErrorIs(t, err, football.ErrSourceFence)
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
		})
	}
	var polls, fixtureHealth int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM provider_health_polls`).Scan(&polls))
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM provider_fixture_health`).Scan(&fixtureHealth))
	require.Zero(t, polls)
	require.Zero(t, fixtureHealth)
}
