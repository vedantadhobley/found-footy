// Source-storage regressions use disposable Postgres to prove canonical identity, reader fencing and correlated generation ownership.
package pg_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/infra/pg"
)

// setupFootballSource reuses the repository fixture; no external provider or production state is involved.
func setupFootballSource(t *testing.T) (context.Context, *pg.Pool, *pg.FootballSourceRepo, football.FixtureBinding) {
	t.Helper()
	ctx, pool, fixtures := setupRepo(t)
	binding := football.FixtureBinding{FixtureID: 9711, Match: football.MatchRef{Source: football.SourceESPN, ID: "401915306"}}
	require.NoError(t, fixtures.Insert(ctx, makeStaging(binding.FixtureID, time.Date(2026, 11, 7, 18, 0, 0, 0, time.UTC))))
	return ctx, pool, pg.NewFootballSourceRepo(pool), binding
}

// footballSourceObservation supplies explicit complete empty inventory without manufacturing clock precision.
func footballSourceObservation(binding football.FixtureBinding) *football.Observation {
	return &football.Observation{
		Match: football.Match{
			Ref: binding.Match, Kickoff: time.Date(2026, 11, 7, 18, 0, 0, 0, time.UTC),
			Home: football.Team{ID: "home", Name: "Home"}, Away: football.Team{ID: "away", Name: "Away"},
			Competition: football.Competition{ID: "league", Name: "League"}, Phase: football.PhaseScheduled,
		},
		Inventory: football.IncidentInventory{State: football.InventoryComplete, Incidents: []football.Incident{}},
	}
}

// sourceAuthority creates one explicit reviewed binding and initial owner for session tests.
func sourceAuthority(t *testing.T, ctx context.Context, repo *pg.FootballSourceRepo, binding football.FixtureBinding) football.SourceAuthority {
	t.Helper()
	require.NoError(t, repo.BindFixture(ctx, binding))
	authority, err := repo.AssignAuthority(ctx, binding, 0)
	require.NoError(t, err)
	return authority
}

// TestFootballSourceBindingAndAuthorityPreserveCanonicalIdentity rejects automatic rematches and stale owner transfers.
func TestFootballSourceBindingAndAuthorityPreserveCanonicalIdentity(t *testing.T) {
	ctx, pool, repo, binding := setupFootballSource(t)
	_, err := repo.ResolveFixture(ctx, binding.Match)
	require.ErrorIs(t, err, football.ErrSourceNotFound)
	require.NoError(t, repo.BindFixture(ctx, binding))
	require.NoError(t, repo.BindFixture(ctx, binding))
	resolved, err := repo.ResolveFixture(ctx, binding.Match)
	require.NoError(t, err)
	require.Equal(t, binding, resolved)
	_, err = repo.CurrentSourceState(ctx, binding.FixtureID)
	require.ErrorIs(t, err, football.ErrSourceNotFound, "a crosswalk is not an authority assignment")

	second := binding
	second.FixtureID++
	require.NoError(t, pg.NewFixtureRepo(pool).Insert(ctx, makeStaging(second.FixtureID, time.Now().UTC())))
	require.ErrorIs(t, repo.BindFixture(ctx, second), football.ErrSourceConflict)
	second = binding
	second.Match.ID = "another-source-match"
	require.ErrorIs(t, repo.BindFixture(ctx, second), football.ErrSourceConflict)
	_, err = pool.Exec(ctx, `UPDATE fixture_source_refs SET external_id='retargeted' WHERE fixture_id=$1`, binding.FixtureID)
	require.Error(t, err, "raw SQL must not rewrite reviewed match identity")

	first, err := repo.AssignAuthority(ctx, binding, 0)
	require.NoError(t, err)
	require.EqualValues(t, 1, first.Epoch)
	claim, err := repo.ClaimSourceSession(ctx, first, 0, uuid.New(), time.Minute)
	require.NoError(t, err)
	retry, err := repo.AssignAuthority(ctx, binding, 0)
	require.NoError(t, err)
	require.Equal(t, first, retry)
	current, err := repo.CurrentSourceState(ctx, binding.FixtureID)
	require.NoError(t, err)
	require.Equal(t, claim.Fence, current.Fence, "an assignment retry must not discard a reader")

	legacy := binding
	legacy.Match = football.MatchRef{Source: football.SourceAPIFootball, ID: "legacy-match"}
	require.NoError(t, repo.BindFixture(ctx, legacy))
	_, err = repo.AssignAuthority(ctx, legacy, 0)
	require.ErrorIs(t, err, football.ErrSourceFence)
	next, err := repo.AssignAuthority(ctx, legacy, 1)
	require.NoError(t, err)
	require.EqualValues(t, 2, next.Epoch)
	_, err = repo.ClaimSourceSession(ctx, first, 0, uuid.New(), time.Minute)
	require.ErrorIs(t, err, football.ErrSourceFence)
	var history int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM fixture_source_authorities WHERE fixture_id=$1`, binding.FixtureID).Scan(&history))
	require.Equal(t, 2, history)
	_, err = pool.Exec(ctx, `UPDATE fixture_source_authorities SET external_id='retargeted' WHERE fixture_id=$1`, binding.FixtureID)
	require.Error(t, err, "ownership history must remain immutable")
}

// TestFootballSourceClaimsFenceRetriesSuccessorsAndExpiredLeases evaluates expiry in SQL, with no wall-clock sleeps.
func TestFootballSourceClaimsFenceRetriesSuccessorsAndExpiredLeases(t *testing.T) {
	ctx, pool, repo, binding := setupFootballSource(t)
	authority := sourceAuthority(t, ctx, repo, binding)
	token := uuid.New()
	first, err := repo.ClaimSourceSession(ctx, authority, 0, token, time.Minute)
	require.NoError(t, err)
	retry, err := repo.ClaimSourceSession(ctx, authority, 0, token, time.Minute)
	require.NoError(t, err)
	require.Equal(t, first.Fence, retry.Fence)
	require.Equal(t, first.LeaseUntil, retry.LeaseUntil, "claim retry is not lease renewal")
	second, err := repo.ClaimSourceSession(ctx, authority, 1, uuid.New(), time.Minute)
	require.NoError(t, err)
	require.EqualValues(t, 2, second.Fence.Generation)
	delivery := football.SourceDelivery{Ordinal: 1, Continuity: 1, State: football.AcquisitionCatchingUp, Baseline: true, ReceivedAt: time.Now().UTC()}
	_, err = repo.PersistSourceDelivery(ctx, first.Fence, delivery, time.Minute)
	require.ErrorIs(t, err, football.ErrSourceFence)
	require.ErrorIs(t, repo.ReleaseSourceSession(ctx, first.Fence), football.ErrSourceFence)
	_, err = repo.ClaimSourceSession(ctx, authority, 0, token, time.Minute)
	require.ErrorIs(t, err, football.ErrSourceFence, "a superseded token must not reacquire through retry")
	_, err = repo.PersistSourceDelivery(ctx, second.Fence, delivery, time.Minute)
	require.NoError(t, err)
	delivery.Ordinal, delivery.WireMID, delivery.CheckpointMID = 2, 10, 10
	delivery.Observation = footballSourceObservation(binding)
	_, err = repo.PersistSourceDelivery(ctx, second.Fence, delivery, time.Minute)
	require.NoError(t, err)
	delivery.Ordinal, delivery.WireMID, delivery.State, delivery.Observation = 3, 11, football.AcquisitionReady, nil
	_, err = repo.PersistSourceDelivery(ctx, second.Fence, delivery, time.Minute)
	require.NoError(t, err)

	_, err = pool.Exec(ctx, `UPDATE fixture_source_state SET lease_until=clock_timestamp()-interval '1 second' WHERE fixture_id=$1`, binding.FixtureID)
	require.NoError(t, err)
	expired, err := repo.CurrentSourceState(ctx, binding.FixtureID)
	require.NoError(t, err)
	require.Equal(t, football.AcquisitionUnavailable, expired.State)
	var storedState string
	require.NoError(t, pool.QueryRow(ctx, `SELECT readiness FROM fixture_source_state WHERE fixture_id=$1`, binding.FixtureID).Scan(&storedState))
	require.Equal(t, "ready", storedState, "effective expiry must not trust the stored ready flag")
	_, err = repo.ClaimSourceSession(ctx, authority, 1, second.Fence.SessionID, time.Minute)
	require.ErrorIs(t, err, football.ErrSourceFence)
	_, err = repo.PersistSourceDelivery(ctx, second.Fence, delivery, time.Minute)
	require.ErrorIs(t, err, football.ErrSourceFence, "expired delivery retries cannot replay an otherwise matching receipt")
	third, err := repo.ClaimSourceSession(ctx, authority, 2, uuid.New(), time.Minute)
	require.NoError(t, err)
	require.EqualValues(t, 3, third.Fence.Generation)
	require.NoError(t, repo.ReleaseSourceSession(ctx, third.Fence))
	released, err := repo.CurrentSourceState(ctx, binding.FixtureID)
	require.NoError(t, err)
	require.Equal(t, football.AcquisitionUnavailable, released.State)
	require.Nil(t, released.Observation)
}

// TestFootballSourceDeliveriesOrderControlsAndReviseChangedFacts distinguishes persisted delivery order from wire MID and football revision.
func TestFootballSourceDeliveriesOrderControlsAndReviseChangedFacts(t *testing.T) {
	ctx, pool, repo, binding := setupFootballSource(t)
	authority := sourceAuthority(t, ctx, repo, binding)
	claim, err := repo.ClaimSourceSession(ctx, authority, 0, uuid.New(), time.Minute)
	require.NoError(t, err)
	d := football.SourceDelivery{Ordinal: 1, Continuity: 1, State: football.AcquisitionCatchingUp, Baseline: true, ReceivedAt: time.Now().UTC()}
	_, err = repo.PersistSourceDelivery(ctx, claim.Fence, d, time.Minute)
	require.NoError(t, err)
	d.Ordinal, d.State = 2, football.AcquisitionReady
	_, err = repo.PersistSourceDelivery(ctx, claim.Fence, d, time.Minute)
	require.ErrorIs(t, err, football.ErrSourceFence, "a heartbeat cannot manufacture a ready snapshot")
	d.State, d.WireMID, d.CheckpointMID, d.Observation = football.AcquisitionCatchingUp, 10, 10, footballSourceObservation(binding)
	checkpoint, err := repo.PersistSourceDelivery(ctx, claim.Fence, d, time.Minute)
	require.NoError(t, err)
	require.EqualValues(t, 1, checkpoint.Revision)
	retry, err := repo.PersistSourceDelivery(ctx, claim.Fence, d, time.Minute)
	require.NoError(t, err)
	require.Equal(t, checkpoint.LeaseUntil, retry.LeaseUntil)
	require.Equal(t, checkpoint.Revision, retry.Revision)
	conflict := d
	conflict.Baseline = false
	_, err = repo.PersistSourceDelivery(ctx, claim.Fence, conflict, time.Minute)
	require.ErrorIs(t, err, football.ErrSourceFence)
	conflict.Ordinal = 4
	_, err = repo.PersistSourceDelivery(ctx, claim.Fence, conflict, time.Minute)
	require.ErrorIs(t, err, football.ErrSourceFence)

	d.Ordinal, d.State, d.WireMID, d.Observation = 3, football.AcquisitionReady, 11, nil
	ready, err := repo.PersistSourceDelivery(ctx, claim.Fence, d, time.Minute)
	require.NoError(t, err, "a contiguous replay-end no-op can establish readiness after a checkpoint")
	require.NotNil(t, ready.Observation)
	d.Ordinal, d.Baseline = 4, false
	heartbeat, err := repo.PersistSourceDelivery(ctx, claim.Fence, d, time.Minute)
	require.NoError(t, err)
	require.Equal(t, ready.Revision, heartbeat.Revision)
	d.Ordinal, d.WireMID, d.Observation = 5, 12, footballSourceObservation(binding)
	unchanged, err := repo.PersistSourceDelivery(ctx, claim.Fence, d, time.Minute)
	require.NoError(t, err)
	require.Equal(t, ready.Revision, unchanged.Revision)
	d.Ordinal, d.WireMID = 6, 13
	one := 1
	d.Observation.Match.Score.Home = &one
	changed, err := repo.PersistSourceDelivery(ctx, claim.Fence, d, time.Minute)
	require.NoError(t, err)
	require.EqualValues(t, 2, changed.Revision)
	foreign := d
	foreign.Ordinal, foreign.WireMID, foreign.Observation = 7, 14, footballSourceObservation(binding)
	foreign.Observation.Match.Ref.ID = "foreign-match"
	_, err = repo.PersistSourceDelivery(ctx, claim.Fence, foreign, time.Minute)
	require.ErrorIs(t, err, football.ErrInvalidObservation)

	d.Ordinal, d.State, d.Observation = 7, football.AcquisitionUnavailable, nil
	_, err = repo.PersistSourceDelivery(ctx, claim.Fence, d, time.Minute)
	require.NoError(t, err)
	d.Ordinal, d.State, d.WireMID = 8, football.AcquisitionReady, 14
	_, err = repo.PersistSourceDelivery(ctx, claim.Fence, d, time.Minute)
	require.ErrorIs(t, err, football.ErrSourceFence, "a failed connection cannot recover readiness through a heartbeat")
	d.State = football.AcquisitionCatchingUp
	_, err = repo.PersistSourceDelivery(ctx, claim.Fence, d, time.Minute)
	require.ErrorIs(t, err, football.ErrSourceFence, "an intermediate control state cannot revive the same failed continuity")
	d.Ordinal, d.Continuity, d.State, d.Baseline = 8, 2, football.AcquisitionCatchingUp, true
	d.WireMID, d.CheckpointMID, d.Observation = 0, 0, nil
	rebaseline, err := repo.PersistSourceDelivery(ctx, claim.Fence, d, time.Minute)
	require.NoError(t, err)
	require.Nil(t, rebaseline.Observation, "a new continuity cannot reuse a prior connection's document")
	committed := d
	d.Ordinal, d.State = 9, football.AcquisitionReady
	_, err = repo.PersistSourceDelivery(ctx, claim.Fence, d, time.Minute)
	require.ErrorIs(t, err, football.ErrSourceFence)
	_, err = pool.Exec(ctx, `UPDATE fixture_source_state SET lease_until=clock_timestamp()-interval '1 second' WHERE fixture_id=$1`, binding.FixtureID)
	require.NoError(t, err)
	_, err = repo.PersistSourceDelivery(ctx, claim.Fence, committed, time.Minute)
	require.ErrorIs(t, err, football.ErrSourceFence, "expiry is checked before replaying a cached delivery")
}

// TestFootballSourceOccurrencesAreIdempotentAndFenced binds plays without creating canonical event generations.
func TestFootballSourceOccurrencesAreIdempotentAndFenced(t *testing.T) {
	ctx, pool, repo, binding := setupFootballSource(t)
	authority := sourceAuthority(t, ctx, repo, binding)
	first, err := repo.ClaimSourceSession(ctx, authority, 0, uuid.New(), time.Minute)
	require.NoError(t, err)
	ref := football.OccurrenceRef{Match: binding.Match, PlayID: "play-one"}
	_, err = repo.ResolveSourceOccurrence(ctx, ref)
	require.ErrorIs(t, err, football.ErrSourceNotFound)
	occurrence, err := repo.EnsureSourceOccurrence(ctx, first.Fence, ref.PlayID)
	require.NoError(t, err)
	retry, err := repo.EnsureSourceOccurrence(ctx, first.Fence, ref.PlayID)
	require.NoError(t, err)
	require.Equal(t, occurrence, retry)
	require.Equal(t, binding.FixtureID, occurrence.FixtureID)
	require.Zero(t, occurrence.LastGeneration)
	require.Nil(t, occurrence.CurrentEventID)
	_, err = repo.ClaimSourceSession(ctx, authority, 1, uuid.New(), time.Minute)
	require.NoError(t, err)
	_, err = repo.EnsureSourceOccurrence(ctx, first.Fence, ref.PlayID)
	require.ErrorIs(t, err, football.ErrSourceFence, "identity retries still require a live source owner")
	forged := first.Fence
	forged.Authority.FixtureID++
	_, err = repo.EnsureSourceOccurrence(ctx, forged, ref.PlayID)
	require.ErrorIs(t, err, football.ErrSourceFence)
	_, err = pool.Exec(ctx, `INSERT INTO source_occurrences(fixture_id,source,external_match_id,play_id)
		VALUES($1,'espn',$2,'foreign-owner')`, binding.FixtureID+1, binding.Match.ID)
	require.Error(t, err, "the source match cannot own an occurrence in a foreign fixture")
}

// TestFootballSourceOccurrenceExpiryDuringInsertRollsBack rechecks database-time ownership after SQL work, without relying on sleeps.
func TestFootballSourceOccurrenceExpiryDuringInsertRollsBack(t *testing.T) {
	ctx, pool, repo, binding := setupFootballSource(t)
	authority := sourceAuthority(t, ctx, repo, binding)
	claim, err := repo.ClaimSourceSession(ctx, authority, 0, uuid.New(), time.Minute)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `
		CREATE FUNCTION expire_source_lease_during_insert() RETURNS trigger AS $$
		BEGIN
			UPDATE fixture_source_state SET lease_until=clock_timestamp()-interval '1 second'
			WHERE fixture_id=NEW.fixture_id;
			RETURN NEW;
		END $$ LANGUAGE plpgsql;
		CREATE TRIGGER expire_source_lease_during_insert
		BEFORE INSERT ON source_occurrences
		FOR EACH ROW EXECUTE FUNCTION expire_source_lease_during_insert();
	`)
	require.NoError(t, err)
	_, err = repo.EnsureSourceOccurrence(ctx, claim.Fence, "expires-during-insert")
	require.ErrorIs(t, err, football.ErrSourceFence)
	var count int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM source_occurrences WHERE fixture_id=$1`, binding.FixtureID).Scan(&count))
	require.Zero(t, count, "expiry after insertion must roll back the new source occurrence")
	state, err := repo.CurrentSourceState(ctx, binding.FixtureID)
	require.NoError(t, err)
	require.Equal(t, claim.LeaseUntil, state.LeaseUntil, "the test trigger's lease mutation must roll back with the rejected insertion")
}

// TestFootballSourceConcurrentClaimsAndOccurrencesAdmitOneOwnerAndOneIdentity exercises the fixture-lock boundary with actual concurrent transactions.
func TestFootballSourceConcurrentClaimsAndOccurrencesAdmitOneOwnerAndOneIdentity(t *testing.T) {
	ctx, _, repo, binding := setupFootballSource(t)
	authority := sourceAuthority(t, ctx, repo, binding)
	type result struct {
		token uuid.UUID
		state football.SourceState
		err   error
	}
	results := make(chan result, 2)
	for range 2 {
		go func() {
			token := uuid.New()
			state, err := repo.ClaimSourceSession(ctx, authority, 0, token, time.Minute)
			results <- result{token: token, state: state, err: err}
		}()
	}
	var winner football.SourceState
	var loser uuid.UUID
	wins := 0
	for range 2 {
		got := <-results
		if got.err == nil {
			wins++
			winner = got.state
		} else {
			require.ErrorIs(t, got.err, football.ErrSourceFence)
			loser = got.token
		}
	}
	require.Equal(t, 1, wins)
	_, err := repo.ClaimSourceSession(ctx, authority, 0, loser, time.Minute)
	require.ErrorIs(t, err, football.ErrSourceFence)
	type occurrenceResult struct {
		occurrence football.SourceOccurrence
		err        error
	}
	identities := make(chan occurrenceResult, 2)
	for range 2 {
		go func() {
			occurrence, err := repo.EnsureSourceOccurrence(ctx, winner.Fence, "shared-play")
			identities <- occurrenceResult{occurrence: occurrence, err: err}
		}()
	}
	first, second := <-identities, <-identities
	require.NoError(t, first.err)
	require.NoError(t, second.err)
	require.Equal(t, first.occurrence.ID, second.occurrence.ID)
	require.NotEqual(t, uuid.Nil, first.occurrence.ID)
}

// insertSourceOccurrence seeds identity only; generation selection is deliberately left to the future guarded canonical writer.
func insertSourceOccurrence(t *testing.T, ctx context.Context, pool *pg.Pool, binding football.FixtureBinding, play string) uuid.UUID {
	t.Helper()
	id := uuid.New()
	_, err := pool.Exec(ctx, `INSERT INTO source_occurrences(id,fixture_id,source,external_match_id,play_id,last_generation)
		VALUES($1,$2,$3,$4,$5,2)`, id, binding.FixtureID, binding.Match.Source, binding.Match.ID, play)
	require.NoError(t, err)
	return id
}

// insertSourceEvent preserves the ordinary event row as the application generation, without introducing another lifecycle table.
func insertSourceEvent(ctx context.Context, pool *pg.Pool, id uuid.UUID, fixtureID int64, key, occurrence, generation any) error {
	_, err := pool.Exec(ctx, `INSERT INTO events(id,fixture_id,natural_key,event_type,detail,team_id,team_name,minute,source_occurrence_id,source_generation)
		VALUES($1,$2,$3,'goal','normal goal',1,'Home',30,$4,$5)`, id, fixtureID, key, occurrence, generation)
	return err
}

// TestFootballSourceNativeBindingsRejectPartialAndCrossOwnedGenerations proves SQL NULL semantics cannot bypass identity ownership.
func TestFootballSourceNativeBindingsRejectPartialAndCrossOwnedGenerations(t *testing.T) {
	ctx, pool, repo, binding := setupFootballSource(t)
	require.NoError(t, repo.BindFixture(ctx, binding))
	first := insertSourceOccurrence(t, ctx, pool, binding, "play-one")
	second := insertSourceOccurrence(t, ctx, pool, binding, "play-two")
	legacy, native := uuid.New(), uuid.New()
	require.NoError(t, insertSourceEvent(ctx, pool, legacy, binding.FixtureID, "legacy_unchanged", nil, nil))
	require.NoError(t, insertSourceEvent(ctx, pool, native, binding.FixtureID, nil, first, 1))
	for _, values := range [][3]any{
		{nil, nil, nil}, {"legacy", first, 1}, {nil, first, nil}, {nil, nil, 1}, {nil, first, 0}, {nil, first, 1},
	} {
		require.Error(t, insertSourceEvent(ctx, pool, uuid.New(), binding.FixtureID, values[0], values[1], values[2]))
	}
	var key string
	require.NoError(t, pool.QueryRow(ctx, `SELECT natural_key FROM events WHERE id=$1`, legacy).Scan(&key))
	require.Equal(t, "legacy_unchanged", key)
	_, err := pool.Exec(ctx, `UPDATE events SET source_generation=2 WHERE id=$1`, native)
	require.Error(t, err, "an existing generation cannot be rebound")
	_, err = pool.Exec(ctx, `UPDATE source_occurrences SET play_id='changed' WHERE id=$1`, first)
	require.Error(t, err)

	other := binding
	other.FixtureID++
	other.Match.ID = "other-match"
	require.NoError(t, pg.NewFixtureRepo(pool).Insert(ctx, makeStaging(other.FixtureID, time.Now().UTC())))
	require.NoError(t, repo.BindFixture(ctx, other))
	_, err = pool.Exec(ctx, `INSERT INTO source_occurrences(fixture_id,source,external_match_id,play_id)
		VALUES($1,'espn',$2,'wrong-fixture')`, other.FixtureID, binding.Match.ID)
	require.Error(t, err, "existing match and fixture identities must still correlate")
	foreignOccurrence := insertSourceOccurrence(t, ctx, pool, other, "foreign-play")
	require.Error(t, insertSourceEvent(ctx, pool, uuid.New(), other.FixtureID, nil, first, 2))
	foreignEvent := uuid.New()
	require.NoError(t, insertSourceEvent(ctx, pool, foreignEvent, other.FixtureID, nil, foreignOccurrence, 1))
	for _, pointer := range []struct {
		occurrence uuid.UUID
		event      uuid.UUID
	}{{second, native}, {first, foreignEvent}} {
		tx, err := pool.Begin(ctx)
		require.NoError(t, err)
		_, err = tx.Exec(ctx, `UPDATE source_occurrences SET current_event_id=$2,current_generation=1 WHERE id=$1`, pointer.occurrence, pointer.event)
		require.NoError(t, err, "the correlated FK is intentionally deferred until commit")
		require.Error(t, tx.Commit(ctx))
	}
	_, err = pool.Exec(ctx, `UPDATE source_occurrences SET current_event_id=$2,current_generation=1 WHERE id=$1`, first, native)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `DELETE FROM fixtures WHERE id=$1`, binding.FixtureID)
	require.NoError(t, err, "a valid bidirectional binding must not prevent fixture cascade deletion")
	var remaining int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM source_occurrences WHERE fixture_id=$1`, binding.FixtureID).Scan(&remaining))
	require.Zero(t, remaining)
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM events WHERE fixture_id=$1`, binding.FixtureID).Scan(&remaining))
	require.Zero(t, remaining)
}
