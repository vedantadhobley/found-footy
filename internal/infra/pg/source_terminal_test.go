// Ordered terminal-episode tests prove owner coalescing, transport gaps and migration cannot invent or hide grace anchors.
package pg_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/migrations"
)

// sourceTerminalDelivery supplies explicit complete source facts independently
// of any canonical fixture projection or completion decision.
func sourceTerminalDelivery(binding football.FixtureBinding, ordinal, mid int64, phase football.Phase) football.SourceDelivery {
	observation := footballSourceObservation(binding)
	observation.Match.Phase = phase
	if phase == football.PhaseFinished {
		observation.Match.FinalStage = football.FinalStageRegulation
	}
	return football.SourceDelivery{Ordinal: ordinal, Continuity: 1, State: football.AcquisitionReady,
		WireMID: mid, CheckpointMID: 10, ReceivedAt: time.Now().UTC(), Observation: observation}
}

// TestSourceTerminalEpisodeRecordsEveryReadyDelivery retains a terminal→live→
// terminal contradiction even when the owner reads only the last snapshot.
func TestSourceTerminalEpisodeRecordsEveryReadyDelivery(t *testing.T) {
	ctx, pool, repo, binding := setupFootballSource(t)
	authority := sourceAuthority(t, ctx, repo, binding)
	claim := claimRecoverySource(t, ctx, repo, authority)
	var before, after time.Time
	require.NoError(t, pool.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&before))
	delivery := sourceTerminalDelivery(binding, 2, 10, football.PhaseFinished)
	delivery.ReceivedAt = time.Date(2040, 1, 1, 0, 0, 0, 0, time.UTC)
	first, err := repo.PersistSourceDelivery(ctx, claim.Fence, delivery, time.Minute)
	require.NoError(t, err)
	require.NoError(t, pool.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&after))
	require.NotNil(t, first.TerminalSince)
	require.False(t, first.TerminalSince.Before(before), "provider/worker timestamp must not anchor terminal grace")
	require.False(t, first.TerminalSince.After(after))
	retry, err := repo.PersistSourceDelivery(ctx, claim.Fence, delivery, time.Minute)
	require.NoError(t, err)
	require.Equal(t, first.TerminalSince, retry.TerminalSince)
	require.Equal(t, first.LeaseUntil, retry.LeaseUntil, "receipt replay cannot renew acquisition")
	delivery = sourceTerminalDelivery(binding, 3, 11, football.PhasePlaying)
	resumed, err := repo.PersistSourceDelivery(ctx, claim.Fence, delivery, time.Minute)
	require.NoError(t, err)
	require.Nil(t, resumed.TerminalSince)
	delivery = sourceTerminalDelivery(binding, 4, 12, football.PhaseFinished)
	_, err = repo.PersistSourceDelivery(ctx, claim.Fence, delivery, time.Minute)
	require.NoError(t, err)
	latest, err := repo.CurrentSourceState(ctx, binding.FixtureID)
	require.NoError(t, err)
	require.NotNil(t, latest.TerminalSince)
	require.True(t, latest.TerminalSince.After(*first.TerminalSince), "hidden actual resumption must restart the terminal episode")
	require.EqualValues(t, 4, latest.Ordinal)
	for index, phase := range []football.Phase{football.PhaseUnknown, football.PhaseCancelled, football.PhaseAbandoned, football.PhaseAwarded} {
		delivery = sourceTerminalDelivery(binding, int64(5+index), int64(13+index), phase)
		state, err := repo.PersistSourceDelivery(ctx, claim.Fence, delivery, time.Minute)
		require.NoError(t, err)
		require.Equal(t, latest.TerminalSince, state.TerminalSince, "unknown status or another terminal variant cannot rebase an uninterrupted terminal episode")
	}
}

// TestSourceTerminalEpisodeSurvivesGapsAndClaims keeps transport failure and
// historical checkpoints distinct from a current, ready proof of resumption.
func TestSourceTerminalEpisodeSurvivesGapsAndClaims(t *testing.T) {
	ctx, _, repo, binding := setupFootballSource(t)
	authority := sourceAuthority(t, ctx, repo, binding)
	claim := claimRecoverySource(t, ctx, repo, authority)
	terminal, err := repo.PersistSourceDelivery(ctx, claim.Fence, sourceTerminalDelivery(binding, 2, 10, football.PhaseFinished), time.Minute)
	require.NoError(t, err)
	failure := football.SourceDelivery{Ordinal: 3, Continuity: 1, State: football.AcquisitionUnavailable,
		WireMID: 10, CheckpointMID: 10, ReceivedAt: time.Now().UTC()}
	unavailable, err := repo.PersistSourceDelivery(ctx, claim.Fence, failure, time.Minute)
	require.NoError(t, err)
	require.Equal(t, terminal.TerminalSince, unavailable.TerminalSince)
	require.NoError(t, repo.ReleaseSourceSession(ctx, claim.Fence))
	released, err := repo.CurrentSourceState(ctx, binding.FixtureID)
	require.NoError(t, err)
	require.Equal(t, terminal.TerminalSince, released.TerminalSince)
	next, err := repo.ClaimSourceSession(ctx, authority, claim.Fence.Generation, uuid.New(), time.Minute)
	require.NoError(t, err)
	require.Equal(t, terminal.TerminalSince, next.TerminalSince)
	start := football.SourceDelivery{Ordinal: 1, Continuity: 1, State: football.AcquisitionCatchingUp,
		Baseline: true, ReceivedAt: time.Now().UTC()}
	_, err = repo.PersistSourceDelivery(ctx, next.Fence, start, time.Minute)
	require.NoError(t, err)
	checkpoint := sourceTerminalDelivery(binding, 2, 10, football.PhasePlaying)
	checkpoint.State, checkpoint.Baseline = football.AcquisitionCatchingUp, true
	historical, err := repo.PersistSourceDelivery(ctx, next.Fence, checkpoint, time.Minute)
	require.NoError(t, err)
	require.Equal(t, terminal.TerminalSince, historical.TerminalSince, "uncaught-up historical playing data is not current resumption")
	ready := football.SourceDelivery{Ordinal: 3, Continuity: 1, State: football.AcquisitionReady,
		WireMID: 11, CheckpointMID: 10, ReceivedAt: time.Now().UTC()}
	resumed, err := repo.PersistSourceDelivery(ctx, next.Fence, ready, time.Minute)
	require.NoError(t, err)
	require.Nil(t, resumed.TerminalSince, "caught-up unchanged playing snapshot is enough to prove resumption")
}

// TestSourceTerminalEpisodeResetsOnlyOnNewAuthority preserves an assignment
// receipt but cannot carry one provider authority's terminal history to another.
func TestSourceTerminalEpisodeResetsOnlyOnNewAuthority(t *testing.T) {
	ctx, _, repo, binding := setupFootballSource(t)
	authority := sourceAuthority(t, ctx, repo, binding)
	claim := claimRecoverySource(t, ctx, repo, authority)
	terminal, err := repo.PersistSourceDelivery(ctx, claim.Fence, sourceTerminalDelivery(binding, 2, 10, football.PhaseFinished), time.Minute)
	require.NoError(t, err)
	_, err = repo.AssignAuthority(ctx, binding, 0)
	require.NoError(t, err)
	retry, err := repo.CurrentSourceState(ctx, binding.FixtureID)
	require.NoError(t, err)
	require.Equal(t, terminal.TerminalSince, retry.TerminalSince)
	legacy := binding
	legacy.Match = football.MatchRef{Source: football.SourceAPIFootball, ID: "new-reviewed-owner"}
	require.NoError(t, repo.BindFixture(ctx, legacy))
	_, err = repo.AssignAuthority(ctx, legacy, authority.Epoch)
	require.NoError(t, err)
	reset, err := repo.CurrentSourceState(ctx, binding.FixtureID)
	require.NoError(t, err)
	require.Nil(t, reset.TerminalSince)
}

// TestSourceTerminalEpisodeRollsBackWithExpiredDelivery prevents an otherwise
// valid source packet from changing grace after its final ownership check fails.
func TestSourceTerminalEpisodeRollsBackWithExpiredDelivery(t *testing.T) {
	ctx, pool, repo, binding := setupFootballSource(t)
	authority := sourceAuthority(t, ctx, repo, binding)
	claim := claimRecoverySource(t, ctx, repo, authority)
	_, err := pool.Exec(ctx, `CREATE FUNCTION expire_terminal_delivery() RETURNS trigger AS $$
		BEGIN IF NEW.delivery_ordinal=2 THEN NEW.lease_until:=clock_timestamp()-interval '1 second'; END IF; RETURN NEW; END
		$$ LANGUAGE plpgsql;
		CREATE TRIGGER expire_terminal_delivery BEFORE UPDATE ON fixture_source_state
		FOR EACH ROW EXECUTE FUNCTION expire_terminal_delivery();`)
	require.NoError(t, err)
	_, err = repo.PersistSourceDelivery(ctx, claim.Fence, sourceTerminalDelivery(binding, 2, 10, football.PhaseFinished), time.Minute)
	require.ErrorIs(t, err, football.ErrSourceFence)
	state, err := repo.CurrentSourceState(ctx, binding.FixtureID)
	require.NoError(t, err)
	require.Nil(t, state.TerminalSince)
	require.EqualValues(t, 1, state.Ordinal)
	require.Equal(t, claim.LeaseUntil, state.LeaseUntil, "failure must roll back the trigger's lease mutation too")
}

// TestMigrateSourceTerminalEpisodePreservesFactsWithoutInventingTime upgrades
// the durable suffix while retaining every unrelated state field exactly.
func TestMigrateSourceTerminalEpisodePreservesFactsWithoutInventingTime(t *testing.T) {
	ctx, pool, repo, binding := setupFootballSource(t)
	require.NoError(t, pool.Migrate(ctx, migrations.FS))
	authority := sourceAuthority(t, ctx, repo, binding)
	claim := claimRecoverySource(t, ctx, repo, authority)
	_, err := repo.PersistSourceDelivery(ctx, claim.Fence, sourceTerminalDelivery(binding, 2, 10, football.PhaseFinished), time.Minute)
	require.NoError(t, err)
	var before, after string
	require.NoError(t, pool.QueryRow(ctx, `SELECT (to_jsonb(s)-'terminal_since')::text
		FROM fixture_source_state s WHERE fixture_id=$1`, binding.FixtureID).Scan(&before))
	_, err = pool.Exec(ctx, `ALTER TABLE fixture_source_state DROP CONSTRAINT fixture_source_state_terminal_check;
		ALTER TABLE fixture_source_state DROP COLUMN terminal_since;
		DELETE FROM schema_migrations WHERE version>='20261116_02_preserve_source_terminal_episode';`)
	require.NoError(t, err)
	require.Error(t, pool.VerifyMigrations(ctx, migrations.FS))
	require.NoError(t, pool.Migrate(ctx, migrations.FS))
	require.NoError(t, pool.Migrate(ctx, migrations.FS))
	require.NoError(t, pool.VerifyMigrations(ctx, migrations.FS))
	require.NoError(t, pool.QueryRow(ctx, `SELECT (to_jsonb(s)-'terminal_since')::text
		FROM fixture_source_state s WHERE fixture_id=$1`, binding.FixtureID).Scan(&after))
	require.JSONEq(t, before, after, "migration must retain authority, lease, normalized terminal facts and cursors")
	state, err := repo.CurrentSourceState(ctx, binding.FixtureID)
	require.NoError(t, err)
	require.Nil(t, state.TerminalSince, "historical terminal receipt time cannot be reconstructed from latest facts")
	require.Equal(t, football.PhaseFinished, state.Observation.Match.Phase)
	_, err = pool.Exec(ctx, `UPDATE fixture_source_state SET terminal_since='infinity' WHERE fixture_id=$1`, binding.FixtureID)
	require.Error(t, err, "schema must reject unbounded grace timestamps")
}
