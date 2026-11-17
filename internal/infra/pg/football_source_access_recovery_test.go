// Access-recovery regressions use disposable PostgreSQL to prove exact-state fencing, atomic audit and preserved admission controls.
package pg_test

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/domain/providerintegrity"
	"github.com/vedantadhobley/found-footy/internal/infra/pg"
)

// accessRecoveryFixture creates a real ordered denial and verified route without any network source.
func accessRecoveryFixture(t *testing.T, retry bool) (context.Context, *pg.Pool, *pg.FootballSourceRepo, football.SourceState, pg.SourceAccessRecoveryRequest) {
	t.Helper()
	ctx, pool, repo, binding := setupFootballSource(t)
	authority := sourceAuthority(t, ctx, repo, binding)
	_, err := pool.Exec(ctx, `UPDATE fixtures SET state='active',activated_at=clock_timestamp() WHERE id=$1`, binding.FixtureID)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `UPDATE fixture_source_refs SET reader_league='eng.1',route_observed_at=clock_timestamp() WHERE fixture_id=$1`, binding.FixtureID)
	require.NoError(t, err)
	repo, err = pg.NewFootballSourceRepoWithHealth(pool, providerintegrity.EnforcementShadow)
	require.NoError(t, err)
	claim := claimRecoverySource(t, ctx, repo, authority)
	ordinal := int64(2)
	if retry {
		_, err := repo.PersistSourceDelivery(ctx, claim.Fence, football.SourceDelivery{Ordinal: ordinal, Continuity: 1,
			State: football.AcquisitionUnavailable, ReceivedAt: time.Now().UTC(),
			Failure: &football.SourceFailure{Reason: football.SourceFailureRateLimited, RetryAfter: 10 * time.Minute}}, time.Minute)
		require.NoError(t, err)
		ordinal++
	}
	denied, err := repo.PersistSourceDelivery(ctx, claim.Fence, football.SourceDelivery{Ordinal: ordinal, Continuity: 1,
		State: football.AcquisitionUnavailable, ReceivedAt: time.Now().UTC(), Failure: &football.SourceFailure{Reason: football.SourceFailureAccess}}, time.Minute)
	require.NoError(t, err)
	plan, err := repo.PlanSourceAccessRecovery(ctx, binding.FixtureID)
	require.NoError(t, err)
	require.True(t, plan.Eligible)
	require.Len(t, plan.ExpectedToken, 64)
	request := pg.SourceAccessRecoveryRequest{FixtureID: binding.FixtureID, ExpectedToken: plan.ExpectedToken,
		OperationID: uuid.New(), AccessReviewed: true}
	return ctx, pool, repo, denied, request
}

// TestSourceAccessRecoveryRejectsMalformedRequestBeforeDatabase keeps invalid commands outside the transaction boundary.
func TestSourceAccessRecoveryRejectsMalformedRequestBeforeDatabase(t *testing.T) {
	repo := pg.NewFootballSourceRepo(nil)
	valid := pg.SourceAccessRecoveryRequest{FixtureID: 1, ExpectedToken: strings.Repeat("a", 64), OperationID: uuid.New(), AccessReviewed: true}
	for _, mutate := range []func(*pg.SourceAccessRecoveryRequest){
		func(r *pg.SourceAccessRecoveryRequest) { r.FixtureID = 0 },
		func(r *pg.SourceAccessRecoveryRequest) { r.ExpectedToken = "bad" },
		func(r *pg.SourceAccessRecoveryRequest) { r.ExpectedToken = strings.Repeat("A", 64) },
		func(r *pg.SourceAccessRecoveryRequest) { r.OperationID = uuid.Nil },
		func(r *pg.SourceAccessRecoveryRequest) { r.AccessReviewed = false },
	} {
		request := valid
		mutate(&request)
		_, err := repo.RecoverSourceAccess(context.Background(), request)
		require.ErrorIs(t, err, football.ErrSourceConflict)
	}
}

// TestSourceAccessRecoveryPreservesRetryAndHealth revokes the old writer while retaining factual failure and semantic policy.
func TestSourceAccessRecoveryPreservesRetryAndHealth(t *testing.T) {
	ctx, pool, repo, denied, request := accessRecoveryFixture(t, true)
	var healthBefore, sourceBefore string
	require.NoError(t, pool.QueryRow(ctx, `SELECT health_evidence::text FROM fixture_source_state WHERE fixture_id=$1`, request.FixtureID).Scan(&healthBefore))
	require.NoError(t, pool.QueryRow(ctx, `SELECT to_jsonb(h)::text FROM football_source_health h WHERE source='espn'`).Scan(&sourceBefore))
	plan, err := repo.PlanSourceAccessRecovery(ctx, request.FixtureID)
	require.NoError(t, err)
	unchanged, err := repo.CurrentSourceState(ctx, request.FixtureID)
	require.NoError(t, err)
	require.Equal(t, denied, unchanged, "dry run grants no time, reader or audit")
	result, err := repo.RecoverSourceAccess(ctx, request)
	require.NoError(t, err)
	require.True(t, result.Applied)
	require.False(t, result.AlreadyApplied)
	require.False(t, result.Current.Expected.AccessRefused)
	require.True(t, result.Current.Blocked, "existing Retry-After remains authoritative")
	require.Equal(t, plan.Expected.RetryNotBefore, result.Current.Expected.RetryNotBefore)
	require.Equal(t, football.SourceFailureAccess, result.Current.Expected.Failure, "operator recovery does not fabricate a source result")
	after, err := repo.CurrentSourceState(ctx, request.FixtureID)
	require.NoError(t, err)
	require.Equal(t, denied.Fence.Authority, after.Fence.Authority)
	require.Equal(t, denied.Fence.Generation+1, after.Fence.Generation)
	require.Equal(t, request.OperationID, after.Fence.SessionID)
	require.Equal(t, denied.Revision, after.Revision)
	require.Equal(t, denied.TerminalSince, after.TerminalSince)
	require.Zero(t, after.Ordinal)
	require.Zero(t, after.Continuity)
	require.Nil(t, after.Observation)
	require.False(t, after.DestructiveAllowed)
	var healthAfter, sourceAfter string
	require.NoError(t, pool.QueryRow(ctx, `SELECT health_evidence::text FROM fixture_source_state WHERE fixture_id=$1`, request.FixtureID).Scan(&healthAfter))
	require.NoError(t, pool.QueryRow(ctx, `SELECT to_jsonb(h)::text FROM football_source_health h WHERE source='espn'`).Scan(&sourceAfter))
	require.Equal(t, healthBefore, healthAfter)
	require.Equal(t, sourceBefore, sourceAfter)
	require.ErrorIs(t, repo.ReleaseSourceSession(ctx, denied.Fence), football.ErrSourceFence)
	_, err = repo.ClaimSourceSession(ctx, after.Fence.Authority, after.Fence.Generation, uuid.New(), time.Minute)
	require.ErrorIs(t, err, football.ErrSourceRecoveryHeld)
}

// TestSourceAccessRecoveryOldReceiptCannotClearNewRefusal treats retries as historical receipts, not another unblock.
func TestSourceAccessRecoveryOldReceiptCannotClearNewRefusal(t *testing.T) {
	ctx, pool, repo, denied, request := accessRecoveryFixture(t, false)
	first, err := repo.RecoverSourceAccess(ctx, request)
	require.NoError(t, err)
	claim, err := repo.ClaimSourceSession(ctx, denied.Fence.Authority, first.Receipt.AfterFence.Generation, uuid.New(), time.Minute)
	require.NoError(t, err)
	_, err = repo.PersistSourceDelivery(ctx, claim.Fence, football.SourceDelivery{Ordinal: 1, Continuity: 1,
		State: football.AcquisitionCatchingUp, ReceivedAt: time.Now().UTC(), Baseline: true}, time.Minute)
	require.NoError(t, err)
	newDenial, err := repo.PersistSourceDelivery(ctx, claim.Fence, football.SourceDelivery{Ordinal: 2, Continuity: 1,
		State: football.AcquisitionUnavailable, ReceivedAt: time.Now().UTC(), Failure: &football.SourceFailure{Reason: football.SourceFailureAccess}}, time.Minute)
	require.NoError(t, err)
	repeated, err := repo.RecoverSourceAccess(ctx, request)
	require.NoError(t, err)
	require.False(t, repeated.Applied)
	require.True(t, repeated.AlreadyApplied)
	require.Equal(t, first.Receipt, repeated.Receipt)
	require.True(t, repeated.Current.Expected.AccessRefused)
	require.True(t, repeated.Current.Blocked)
	current, err := repo.CurrentSourceState(ctx, request.FixtureID)
	require.NoError(t, err)
	require.Equal(t, newDenial, current)
	stale := request
	stale.OperationID = uuid.New()
	_, err = repo.RecoverSourceAccess(ctx, stale)
	require.ErrorIs(t, err, football.ErrSourceFence)
	var audits int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM event_log WHERE event_type='fixture.source_access_recovered'`).Scan(&audits))
	require.Equal(t, 1, audits)
}

// TestSourceAccessRecoveryRejectsNewerObservedState prevents a stale dry run clearing an unreviewed route, reader or hint.
func TestSourceAccessRecoveryRejectsNewerObservedState(t *testing.T) {
	for _, statement := range []string{
		`UPDATE fixture_source_refs SET reader_league='eng.2',route_observed_at=route_observed_at+interval '1 second' WHERE fixture_id=$1`,
		`UPDATE fixture_source_refs SET route_observed_at=route_observed_at+interval '1 second' WHERE fixture_id=$1`,
		`UPDATE fixture_source_state SET session_generation=session_generation+1,session_id=gen_random_uuid() WHERE fixture_id=$1`,
		`UPDATE fixture_source_state SET delivery_ordinal=delivery_ordinal+1 WHERE fixture_id=$1`,
		`UPDATE fixture_source_state SET retry_not_before=clock_timestamp()+interval '1 hour' WHERE fixture_id=$1`,
	} {
		t.Run(statement, func(t *testing.T) {
			ctx, pool, repo, _, request := accessRecoveryFixture(t, false)
			_, err := pool.Exec(ctx, statement, request.FixtureID)
			require.NoError(t, err)
			_, err = repo.RecoverSourceAccess(ctx, request)
			require.ErrorIs(t, err, football.ErrSourceFence)
			var audits int
			require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM event_log WHERE event_type='fixture.source_access_recovered'`).Scan(&audits))
			require.Zero(t, audits)
		})
	}
}

// TestSourceAccessRecoveryConcurrentRetryCommitsOnce proves the fixture lock and receipt index serialize duplicate commands.
func TestSourceAccessRecoveryConcurrentRetryCommitsOnce(t *testing.T) {
	ctx, pool, repo, denied, request := accessRecoveryFixture(t, false)
	var group sync.WaitGroup
	results, failures := make(chan pg.SourceAccessRecoveryResult, 2), make(chan error, 2)
	for range 2 {
		group.Go(func() { result, err := repo.RecoverSourceAccess(ctx, request); results <- result; failures <- err })
	}
	group.Wait()
	applied, repeated := 0, 0
	for range 2 {
		require.NoError(t, <-failures)
		result := <-results
		if result.Applied {
			applied++
		}
		if result.AlreadyApplied {
			repeated++
		}
	}
	require.Equal(t, 1, applied)
	require.Equal(t, 1, repeated)
	state, err := repo.CurrentSourceState(ctx, request.FixtureID)
	require.NoError(t, err)
	require.Equal(t, denied.Fence.Generation+1, state.Fence.Generation)
	conflict := request
	conflict.ExpectedToken = strings.Repeat("b", 64)
	_, err = repo.RecoverSourceAccess(ctx, conflict)
	require.ErrorIs(t, err, football.ErrSourceConflict)
	var audits int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM event_log WHERE event_type='fixture.source_access_recovered'`).Scan(&audits))
	require.Equal(t, 1, audits)
}

// TestSourceAccessRecoveryAuditFailureRollsBackState ensures an audit failure cannot leave an unaudited unblock.
func TestSourceAccessRecoveryAuditFailureRollsBackState(t *testing.T) {
	ctx, pool, repo, denied, request := accessRecoveryFixture(t, false)
	_, err := pool.Exec(ctx, `CREATE FUNCTION reject_access_recovery_audit() RETURNS trigger AS $$
		BEGIN IF NEW.event_type='fixture.source_access_recovered' THEN RAISE EXCEPTION 'forced access audit failure'; END IF; RETURN NEW; END $$ LANGUAGE plpgsql;
		CREATE TRIGGER reject_access_recovery_audit BEFORE INSERT ON event_log FOR EACH ROW EXECUTE FUNCTION reject_access_recovery_audit()`)
	require.NoError(t, err)
	_, err = repo.RecoverSourceAccess(ctx, request)
	require.ErrorContains(t, err, "forced access audit failure")
	state, err := repo.CurrentSourceState(ctx, request.FixtureID)
	require.NoError(t, err)
	require.Equal(t, denied, state)
	_, err = pool.Exec(ctx, `DROP TRIGGER reject_access_recovery_audit ON event_log`)
	require.NoError(t, err)
	result, err := repo.RecoverSourceAccess(ctx, request)
	require.NoError(t, err)
	require.True(t, result.Applied)
}

// TestSourceAccessRecoveryRetainsCanonicalHistory keeps accepted events,
// checklist ownership and tweet cutoffs while dropping unfinished timer credit.
func TestSourceAccessRecoveryRetainsCanonicalHistory(t *testing.T) {
	ctx, pool, repo, fence, _ := nativeEventSetup(t)
	_, err := pool.Exec(ctx, `UPDATE fixture_source_refs SET reader_league='eng.1',route_observed_at=clock_timestamp() WHERE fixture_id=$1`, fence.Authority.FixtureID)
	require.NoError(t, err)
	state, err := repo.CurrentSourceState(ctx, fence.Authority.FixtureID)
	require.NoError(t, err)
	observation := *state.Observation
	observation.Match.Phase, observation.Match.FinalStage = football.PhaseFinished, football.FinalStageRegulation
	_, err = repo.PersistSourceDelivery(ctx, fence, football.SourceDelivery{Ordinal: state.Ordinal + 1, Continuity: state.Continuity,
		State: football.AcquisitionReady, WireMID: state.WireMID + 1, CheckpointMID: state.CheckpointMID,
		ReceivedAt: time.Now().UTC(), Observation: &observation}, time.Minute)
	require.NoError(t, err)
	occurrence, evidence := nativeEpisode(t, ctx, repo, fence)
	writeNativeEpisode(t, ctx, pool, occurrence.ID, evidence, 70*time.Second, false)
	confirmed, err := repo.ReconcileSourceFixture(ctx, fence.Authority, pg.NativeReconcileOptions{})
	require.NoError(t, err)
	require.Len(t, confirmed.EventsToDiscover, 1)
	eventBefore, err := pg.NewEventRepo(pool).Get(ctx, confirmed.EventsToDiscover[0].ID)
	require.NoError(t, err)
	var checklistBefore, routeBefore string
	require.NoError(t, pool.QueryRow(ctx, `SELECT jsonb_agg(to_jsonb(d) ORDER BY workflow_id)::text
		FROM event_downstream_workflows d WHERE event_id=$1`, eventBefore.ID).Scan(&checklistBefore))
	require.NoError(t, pool.QueryRow(ctx, `SELECT jsonb_build_array(reader_league,route_observed_at,play_observed_at)::text
		FROM fixture_source_refs WHERE fixture_id=$1`, fence.Authority.FixtureID).Scan(&routeBefore))
	state, err = repo.CurrentSourceState(ctx, fence.Authority.FixtureID)
	require.NoError(t, err)
	require.NotNil(t, state.TerminalSince)
	denial := football.SourceDelivery{Ordinal: state.Ordinal + 1, Continuity: state.Continuity,
		State: football.AcquisitionUnavailable, WireMID: state.WireMID, CheckpointMID: state.CheckpointMID,
		ReceivedAt: time.Now().UTC(), Failure: &football.SourceFailure{Reason: football.SourceFailureAccess}}
	denied, err := repo.PersistSourceDelivery(ctx, fence, denial, time.Minute)
	require.NoError(t, err)
	_, beforeEvidence := nativeEpisode(t, ctx, repo, fence)
	plan, err := repo.PlanSourceAccessRecovery(ctx, fence.Authority.FixtureID)
	require.NoError(t, err)
	result, err := repo.RecoverSourceAccess(ctx, pg.SourceAccessRecoveryRequest{FixtureID: fence.Authority.FixtureID,
		ExpectedToken: plan.ExpectedToken, OperationID: uuid.New(), AccessReviewed: true})
	require.NoError(t, err)
	require.True(t, result.Applied)
	_, afterEvidence := nativeEpisode(t, ctx, repo, result.Receipt.AfterFence)
	require.Equal(t, beforeEvidence.FirstSeenAt, afterEvidence.FirstSeenAt)
	require.Nil(t, afterEvidence.Since)
	require.Nil(t, afterEvidence.DestructiveSince)
	current, err := repo.CurrentSourceState(ctx, fence.Authority.FixtureID)
	require.NoError(t, err)
	require.Equal(t, denied.TerminalSince, current.TerminalSince)
	require.Equal(t, denied.Revision, current.Revision)
	eventAfter, err := pg.NewEventRepo(pool).Get(ctx, eventBefore.ID)
	require.NoError(t, err)
	require.Equal(t, eventBefore, eventAfter)
	var checklistAfter, routeAfter string
	require.NoError(t, pool.QueryRow(ctx, `SELECT jsonb_agg(to_jsonb(d) ORDER BY workflow_id)::text
		FROM event_downstream_workflows d WHERE event_id=$1`, eventBefore.ID).Scan(&checklistAfter))
	require.NoError(t, pool.QueryRow(ctx, `SELECT jsonb_build_array(reader_league,route_observed_at,play_observed_at)::text
		FROM fixture_source_refs WHERE fixture_id=$1`, fence.Authority.FixtureID).Scan(&routeAfter))
	require.Equal(t, checklistBefore, checklistAfter)
	require.Equal(t, routeBefore, routeAfter)
	_, err = repo.PersistSourceDelivery(ctx, fence, denial, time.Minute)
	require.ErrorIs(t, err, football.ErrSourceFence)
}
