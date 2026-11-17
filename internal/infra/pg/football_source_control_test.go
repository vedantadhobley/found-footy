// Source recovery tests prove worker replacement cannot bypass committed provider holds or sticky access refusal.
package pg_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/infra/pg"
	"github.com/vedantadhobley/found-footy/migrations"
)

// claimRecoverySource starts a real ordered segment before testing a failure;
// an unavailable first update must not invent a catching-up baseline.
func claimRecoverySource(t *testing.T, ctx context.Context, repo *pg.FootballSourceRepo, authority football.SourceAuthority) football.SourceState {
	t.Helper()
	claim, err := repo.ClaimSourceSession(ctx, authority, 0, uuid.New(), time.Minute)
	require.NoError(t, err)
	state, err := repo.PersistSourceDelivery(ctx, claim.Fence, football.SourceDelivery{
		Ordinal: 1, Continuity: 1, State: football.AcquisitionCatchingUp, Baseline: true, ReceivedAt: time.Now().UTC(),
	}, time.Minute)
	require.NoError(t, err)
	return state
}

// TestFootballSourceRecoverySurvivesLostCompletionAndRelease anchors Retry-After
// to SQL time and keeps it authoritative after the activity result is lost.
func TestFootballSourceRecoverySurvivesLostCompletionAndRelease(t *testing.T) {
	ctx, pool, repo, binding := setupFootballSource(t)
	authority := sourceAuthority(t, ctx, repo, binding)
	claim := claimRecoverySource(t, ctx, repo, authority)
	var before, after time.Time
	require.NoError(t, pool.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&before))
	failure := football.SourceDelivery{Ordinal: 2, Continuity: 1, State: football.AcquisitionUnavailable,
		ReceivedAt: time.Date(2040, 1, 1, 0, 0, 0, 0, time.UTC),
		Failure:    &football.SourceFailure{Reason: football.SourceFailureRateLimited, RetryAfter: 10 * time.Minute}}
	failed, err := repo.PersistSourceDelivery(ctx, claim.Fence, failure, time.Minute)
	require.NoError(t, err)
	require.NoError(t, pool.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&after))
	require.NotNil(t, failed.RetryNotBefore)
	require.False(t, failed.RetryNotBefore.Before(before.Add(10*time.Minute)))
	require.False(t, failed.RetryNotBefore.After(after.Add(10*time.Minute)))
	require.Equal(t, football.SourceFailureRateLimited, failed.LastFailure)
	require.False(t, failed.AccessRefused)
	require.True(t, failed.RetryNotBefore.After(*failed.LeaseUntil), "a long hold is not a longer reader lease")

	receipt, err := repo.PersistSourceDelivery(ctx, claim.Fence, failure, time.Minute)
	require.NoError(t, err)
	require.Equal(t, failed.RetryNotBefore, receipt.RetryNotBefore, "same committed ordinal must not extend Retry-After")
	require.Equal(t, failed.LeaseUntil, receipt.LeaseUntil, "same committed ordinal must not renew lease")
	require.Equal(t, failed.Revision, receipt.Revision)
	shorter := failure
	shorter.Ordinal++
	shorter.Failure = &football.SourceFailure{Reason: football.SourceFailureHTTP, RetryAfter: time.Minute}
	shortened, err := repo.PersistSourceDelivery(ctx, claim.Fence, shorter, time.Minute)
	require.NoError(t, err)
	require.Equal(t, failed.RetryNotBefore, shortened.RetryNotBefore, "a shorter later hint cannot erase the existing hold")

	// Simulate losing the activity completion: only persisted state is consulted.
	held, err := repo.ClaimSourceSession(ctx, authority, claim.Fence.Generation, uuid.New(), time.Minute)
	require.ErrorIs(t, err, football.ErrSourceRecoveryHeld)
	require.Equal(t, failed.RetryNotBefore, held.RetryNotBefore)
	require.NoError(t, repo.ReleaseSourceSession(ctx, claim.Fence))
	held, err = repo.CurrentSourceState(ctx, binding.FixtureID)
	require.NoError(t, err)
	require.Equal(t, failed.RetryNotBefore, held.RetryNotBefore)
	_, err = repo.ClaimSourceSession(ctx, authority, claim.Fence.Generation, uuid.New(), time.Minute)
	require.ErrorIs(t, err, football.ErrSourceRecoveryHeld)

	// Database-time expiry is modeled without host sleeps or provider clocks.
	_, err = pool.Exec(ctx, `UPDATE fixture_source_state SET retry_not_before=clock_timestamp()-interval '1 second' WHERE fixture_id=$1`, binding.FixtureID)
	require.NoError(t, err)
	next, err := repo.ClaimSourceSession(ctx, authority, claim.Fence.Generation, uuid.New(), time.Minute)
	require.NoError(t, err)
	require.NotNil(t, next.RetryNotBefore, "claim is not a ready-source recovery proof")
	require.Equal(t, football.SourceFailureHTTP, next.LastFailure)
	delivery := football.SourceDelivery{Ordinal: 1, Continuity: 1, State: football.AcquisitionCatchingUp, Baseline: true, ReceivedAt: time.Now().UTC()}
	_, err = repo.PersistSourceDelivery(ctx, next.Fence, delivery, time.Minute)
	require.NoError(t, err)
	delivery.Ordinal, delivery.State, delivery.WireMID = 2, football.AcquisitionReady, 1
	delivery.Observation = footballSourceObservation(binding)
	ready, err := repo.PersistSourceDelivery(ctx, next.Fence, delivery, time.Minute)
	require.NoError(t, err)
	require.Nil(t, ready.RetryNotBefore)
	require.Equal(t, football.SourceFailureNone, ready.LastFailure)
}

// TestFootballSourceAccessRefusalIsSticky prevents a token, release or ordinary
// assignment retry from restarting refused access under the same authority.
func TestFootballSourceAccessRefusalIsSticky(t *testing.T) {
	ctx, _, repo, binding := setupFootballSource(t)
	authority := sourceAuthority(t, ctx, repo, binding)
	claim := claimRecoverySource(t, ctx, repo, authority)
	failure := football.SourceDelivery{Ordinal: 2, Continuity: 1, State: football.AcquisitionUnavailable,
		ReceivedAt: time.Now().UTC(), Failure: &football.SourceFailure{Reason: football.SourceFailureAccess}}
	failed, err := repo.PersistSourceDelivery(ctx, claim.Fence, failure, time.Minute)
	require.NoError(t, err)
	require.True(t, failed.AccessRefused)
	require.Equal(t, football.SourceFailureAccess, failed.LastFailure)
	require.Nil(t, failed.RetryNotBefore)
	retry, err := repo.PersistSourceDelivery(ctx, claim.Fence, failure, time.Minute)
	require.NoError(t, err, "receipt replay is allowed but cannot clear the refusal")
	require.True(t, retry.AccessRefused)
	_, err = repo.ClaimSourceSession(ctx, authority, 0, claim.Fence.SessionID, time.Minute)
	require.ErrorIs(t, err, football.ErrSourceRecoveryHeld)
	_, err = repo.ClaimSourceSession(ctx, authority, claim.Fence.Generation, uuid.New(), time.Minute)
	require.ErrorIs(t, err, football.ErrSourceRecoveryHeld)
	failure.Ordinal, failure.Continuity, failure.State = 3, 2, football.AcquisitionCatchingUp
	failure.Failure = nil
	_, err = repo.PersistSourceDelivery(ctx, claim.Fence, failure, time.Minute)
	require.ErrorIs(t, err, football.ErrSourceRecoveryHeld)
	require.NoError(t, repo.ReleaseSourceSession(ctx, claim.Fence))
	_, err = repo.AssignAuthority(ctx, binding, 0)
	require.NoError(t, err)
	_, err = repo.ClaimSourceSession(ctx, authority, claim.Fence.Generation, uuid.New(), time.Minute)
	require.ErrorIs(t, err, football.ErrSourceRecoveryHeld)

	// An explicitly reviewed new authority can reset the old source's controls.
	legacy := binding
	legacy.Match = football.MatchRef{Source: football.SourceAPIFootball, ID: "reviewed-legacy"}
	require.NoError(t, repo.BindFixture(ctx, legacy))
	_, err = repo.AssignAuthority(ctx, legacy, authority.Epoch)
	require.NoError(t, err)
	reset, err := repo.CurrentSourceState(ctx, binding.FixtureID)
	require.NoError(t, err)
	require.False(t, reset.AccessRefused)
	require.Nil(t, reset.RetryNotBefore)
	require.Equal(t, football.SourceFailureNone, reset.LastFailure)
}

// TestFootballSourceRecoveryRejectsInvalidControls verifies both typed input
// validation and the SQL guard without mutating accepted acquisition facts.
func TestFootballSourceRecoveryRejectsInvalidControls(t *testing.T) {
	ctx, pool, repo, binding := setupFootballSource(t)
	authority := sourceAuthority(t, ctx, repo, binding)
	_, err := pool.Exec(ctx, `UPDATE fixture_source_state SET last_failure='access_denied' WHERE fixture_id=$1`, binding.FixtureID)
	require.Error(t, err, "historical access errors require an actual reader generation")
	claim := claimRecoverySource(t, ctx, repo, authority)
	for _, invalid := range []football.SourceDelivery{
		{State: football.AcquisitionUnavailable, Failure: &football.SourceFailure{}},
		{State: football.AcquisitionUnavailable, Failure: &football.SourceFailure{Reason: "unknown"}},
		{State: football.AcquisitionUnavailable, Failure: &football.SourceFailure{Reason: football.SourceFailureHTTP, RetryAfter: -time.Nanosecond}},
		{State: football.AcquisitionReady, Failure: &football.SourceFailure{Reason: football.SourceFailureHTTP}},
	} {
		invalid.Ordinal, invalid.Continuity, invalid.ReceivedAt = 2, 1, time.Now().UTC()
		_, err := repo.PersistSourceDelivery(ctx, claim.Fence, invalid, time.Minute)
		require.ErrorIs(t, err, football.ErrSourceFence)
	}
	for _, statement := range []string{
		`UPDATE fixture_source_state SET last_failure='invented' WHERE fixture_id=$1`,
		`UPDATE fixture_source_state SET retry_not_before='infinity',last_failure='http' WHERE fixture_id=$1`,
		`UPDATE fixture_source_state SET access_refused=true WHERE fixture_id=$1`,
	} {
		_, err := pool.Exec(ctx, statement, binding.FixtureID)
		require.Error(t, err)
	}
	state, err := repo.CurrentSourceState(ctx, binding.FixtureID)
	require.NoError(t, err)
	require.EqualValues(t, 1, state.Ordinal)
	require.Equal(t, football.SourceFailureNone, state.LastFailure)
	require.Nil(t, state.RetryNotBefore)
	// The last source failure remains historical after an explicitly reviewed
	// recovery. Admission uses the sticky flag/deadline, not this diagnostic.
	_, err = pool.Exec(ctx, `UPDATE fixture_source_state SET last_failure='access_denied' WHERE fixture_id=$1`, binding.FixtureID)
	require.NoError(t, err)
	state, err = repo.CurrentSourceState(ctx, binding.FixtureID)
	require.NoError(t, err)
	require.Equal(t, football.SourceFailureAccess, state.LastFailure)
	require.False(t, state.AccessRefused)
}

// TestMigrateFootballSourceRecoveryPreservesExistingState upgrades the actual
// suffix and repeats startup verification without inventing historical failures.
func TestMigrateFootballSourceRecoveryPreservesExistingState(t *testing.T) {
	ctx, pool, repo, binding := setupFootballSource(t)
	require.NoError(t, pool.Migrate(ctx, migrations.FS))
	authority := sourceAuthority(t, ctx, repo, binding)
	claim := claimRecoverySource(t, ctx, repo, authority)
	delivery := football.SourceDelivery{Ordinal: 2, Continuity: 1, State: football.AcquisitionReady,
		WireMID: 10, CheckpointMID: 10, ReceivedAt: time.Now().UTC(), Observation: footballSourceObservation(binding)}
	_, err := repo.PersistSourceDelivery(ctx, claim.Fence, delivery, time.Minute)
	require.NoError(t, err)
	var before, after string
	require.NoError(t, pool.QueryRow(ctx, `SELECT (to_jsonb(s)-'retry_not_before'-'access_refused'-'last_failure')::text
		FROM fixture_source_state s WHERE fixture_id=$1`, binding.FixtureID).Scan(&before))
	_, err = pool.Exec(ctx, `ALTER TABLE fixture_source_state DROP CONSTRAINT fixture_source_state_recovery_check;
		ALTER TABLE fixture_source_state DROP COLUMN retry_not_before;
		ALTER TABLE fixture_source_state DROP COLUMN access_refused;
		ALTER TABLE fixture_source_state DROP COLUMN last_failure;
		DELETE FROM schema_migrations WHERE version>='20261116_01_preserve_source_recovery_controls';`)
	require.NoError(t, err)
	require.Error(t, pool.VerifyMigrations(ctx, migrations.FS))
	require.NoError(t, pool.Migrate(ctx, migrations.FS))
	require.NoError(t, pool.Migrate(ctx, migrations.FS))
	require.NoError(t, pool.VerifyMigrations(ctx, migrations.FS))
	require.NoError(t, pool.QueryRow(ctx, `SELECT (to_jsonb(s)-'retry_not_before'-'access_refused'-'last_failure')::text
		FROM fixture_source_state s WHERE fixture_id=$1`, binding.FixtureID).Scan(&after))
	require.JSONEq(t, before, after, "authority, snapshot, cursor, revision and ready lease must survive unchanged")
	state, err := repo.CurrentSourceState(ctx, binding.FixtureID)
	require.NoError(t, err)
	require.Equal(t, football.AcquisitionReady, state.State)
	require.Equal(t, claim.Fence, state.Fence)
	require.False(t, state.AccessRefused)
	require.Nil(t, state.RetryNotBefore)
	require.Equal(t, football.SourceFailureNone, state.LastFailure)
}
