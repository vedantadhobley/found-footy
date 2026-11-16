// Evidence regressions exercise real ordered writes without waiting for wall-clock confirmation windows.
package pg_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/infra/pg"
)

// nextNativeEvidenceDelivery starts from the actual current cursor, never a fabricated source revision.
func nextNativeEvidenceDelivery(t *testing.T, ctx context.Context, repo *pg.FootballSourceRepo, fence football.SourceFence) (football.SourceDelivery, *football.Observation) {
	t.Helper()
	state, err := repo.CurrentSourceState(ctx, fence.Authority.FixtureID)
	require.NoError(t, err)
	raw, err := json.Marshal(state.Observation)
	require.NoError(t, err)
	var snapshot football.Observation
	require.NoError(t, json.Unmarshal(raw, &snapshot))
	d := state.SourceDelivery
	d.Ordinal++
	d.WireMID++
	d.Observation = &snapshot
	d.ReceivedAt = time.Now().UTC()
	d.DestructiveAllowed = true
	return d, &snapshot
}

// TestSourceEvidenceRetainsHiddenContradiction pins the source change that latest-only owner reads would otherwise overlook.
func TestSourceEvidenceRetainsHiddenContradiction(t *testing.T) {
	ctx, pool, repo, fence, command := nativeEventSetup(t)
	ref := football.OccurrenceRef{Match: fence.Authority.Match, PlayID: "native-goal"}
	before, err := repo.ResolveSourceOccurrence(ctx, ref)
	require.NoError(t, err)
	require.NotNil(t, before.Evidence)
	require.Equal(t, football.EvidencePresent, before.Evidence.State)
	first := *before.Evidence.Since
	d, snapshot := nextNativeEvidenceDelivery(t, ctx, repo, fence)
	positive := snapshot.Inventory.Incidents[0]
	snapshot.Inventory.Incidents = []football.Incident{{Ref: ref, State: football.IncidentWithdrawn}}
	_, err = repo.PersistSourceDelivery(ctx, fence, d, time.Minute)
	require.NoError(t, err)
	withdrawn, err := repo.ResolveSourceOccurrence(ctx, ref)
	require.NoError(t, err)
	require.Equal(t, football.EvidenceWithdrawn, withdrawn.Evidence.State)
	d, snapshot = nextNativeEvidenceDelivery(t, ctx, repo, fence)
	snapshot.Inventory.Incidents = []football.Incident{positive}
	// A forged transport receipt cannot move application evidence into the past.
	d.ReceivedAt = time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
	_, err = repo.PersistSourceDelivery(ctx, fence, d, time.Minute)
	require.NoError(t, err)
	after, err := repo.ResolveSourceOccurrence(ctx, ref)
	require.NoError(t, err)
	require.Equal(t, football.EvidencePresent, after.Evidence.State)
	require.True(t, after.Evidence.Since.After(first), "return must restart the full minute even before an owner read")
	require.True(t, !after.Evidence.Since.Before(withdrawn.Evidence.UpdatedAt))
	require.True(t, after.Evidence.Since.Year() > 2020, "source receipt time must not backdate database evidence")
	require.Equal(t, command.OccurrenceID, after.ID)
	var events int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM events`).Scan(&events))
	require.Zero(t, events, "ordered collection does not create canonical generations")
}

// TestSourceEvidenceMetadataQuietControlsAndCoverage preserves qualified credit only when relevant evidence remains usable.
func TestSourceEvidenceMetadataQuietControlsAndCoverage(t *testing.T) {
	ctx, _, repo, fence, _ := nativeEventSetup(t)
	ref := football.OccurrenceRef{Match: fence.Authority.Match, PlayID: "native-goal"}
	before, err := repo.ResolveSourceOccurrence(ctx, ref)
	require.NoError(t, err)
	d, snapshot := nextNativeEvidenceDelivery(t, ctx, repo, fence)
	minute := 27
	snapshot.Inventory.State = football.InventoryPartial
	snapshot.Inventory.Incidents[0].Clock = football.Clock{Minute: &minute, Period: football.PeriodFirstHalf}
	snapshot.Inventory.Incidents[0].Actor.ID = "identified-player"
	_, err = repo.PersistSourceDelivery(ctx, fence, d, time.Minute)
	require.NoError(t, err)
	enriched, err := repo.ResolveSourceOccurrence(ctx, ref)
	require.NoError(t, err)
	require.True(t, enriched.Evidence.Since.Equal(*before.Evidence.Since), "clock/ID enrichment must not restart positive credit")
	d, _ = nextNativeEvidenceDelivery(t, ctx, repo, fence)
	d.Observation = nil
	d.WireMID-- // Quiet source control retains the wire cursor.
	_, err = repo.PersistSourceDelivery(ctx, fence, d, time.Minute)
	require.NoError(t, err)
	quiet, err := repo.ResolveSourceOccurrence(ctx, ref)
	require.NoError(t, err)
	require.True(t, quiet.Evidence.Since.Equal(*before.Evidence.Since))
	d, snapshot = nextNativeEvidenceDelivery(t, ctx, repo, fence)
	snapshot.Inventory.Incidents = []football.Incident{}
	_, err = repo.PersistSourceDelivery(ctx, fence, d, time.Minute)
	require.NoError(t, err)
	partial, err := repo.ResolveSourceOccurrence(ctx, ref)
	require.NoError(t, err)
	require.Equal(t, football.EvidenceUncertain, partial.Evidence.State)
	require.Nil(t, partial.Evidence.Since, "partial omission must not earn removal credit")
	d, snapshot = nextNativeEvidenceDelivery(t, ctx, repo, fence)
	snapshot.Inventory.State = football.InventoryComplete
	one := 1
	snapshot.Match.Score.Home = &one
	_, err = repo.PersistSourceDelivery(ctx, fence, d, time.Minute)
	require.NoError(t, err)
	contradiction, err := repo.ResolveSourceOccurrence(ctx, ref)
	require.NoError(t, err)
	require.Equal(t, football.EvidenceUncertain, contradiction.Evidence.State, "score still requires the omitted goal")
	d, snapshot = nextNativeEvidenceDelivery(t, ctx, repo, fence)
	zero := 0
	snapshot.Match.Score.Home = &zero
	_, err = repo.PersistSourceDelivery(ctx, fence, d, time.Minute)
	require.NoError(t, err)
	absent, err := repo.ResolveSourceOccurrence(ctx, ref)
	require.NoError(t, err)
	require.Equal(t, football.EvidenceOmitted, absent.Evidence.State)
	require.NotNil(t, absent.Evidence.Since)
	d, _ = nextNativeEvidenceDelivery(t, ctx, repo, fence)
	d.Observation = nil
	d.WireMID--
	d.DestructiveAllowed = false
	_, err = repo.PersistSourceDelivery(ctx, fence, d, time.Minute)
	require.NoError(t, err)
	held, err := repo.ResolveSourceOccurrence(ctx, ref)
	require.NoError(t, err)
	require.Nil(t, held.Evidence.Since, "untrusted semantic policy cannot earn destructive credit")
}

// TestSourceEvidenceRollsBackWithDeliveryAndRejectsExpiredWriter binds evidence to the same transaction and lease as the snapshot.
func TestSourceEvidenceRollsBackWithDeliveryAndRejectsExpiredWriter(t *testing.T) {
	ctx, pool, repo, fence, _ := nativeEventSetup(t)
	ref := football.OccurrenceRef{Match: fence.Authority.Match, PlayID: "native-goal"}
	before, err := repo.ResolveSourceOccurrence(ctx, ref)
	require.NoError(t, err)
	state, err := repo.CurrentSourceState(ctx, fence.Authority.FixtureID)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `CREATE FUNCTION expire_during_native_evidence() RETURNS trigger AS $$ BEGIN
		UPDATE fixture_source_state SET lease_until=clock_timestamp()-interval '1 second' WHERE fixture_id=NEW.fixture_id;
		RETURN NEW; END $$ LANGUAGE plpgsql;
		CREATE TRIGGER expire_during_native_evidence BEFORE UPDATE ON source_occurrences FOR EACH ROW EXECUTE FUNCTION expire_during_native_evidence()`)
	require.NoError(t, err)
	d, snapshot := nextNativeEvidenceDelivery(t, ctx, repo, fence)
	snapshot.Inventory.Incidents[0].Actor.Name = "Different scorer"
	_, err = repo.PersistSourceDelivery(ctx, fence, d, time.Minute)
	require.ErrorIs(t, err, football.ErrSourceFence)
	after, err := repo.ResolveSourceOccurrence(ctx, ref)
	require.NoError(t, err)
	require.Equal(t, before, after, "expired write must roll back already reduced evidence")
	current, err := repo.CurrentSourceState(ctx, fence.Authority.FixtureID)
	require.NoError(t, err)
	require.Equal(t, state.Ordinal, current.Ordinal)
	_, err = pool.Exec(ctx, `DROP TRIGGER expire_during_native_evidence ON source_occurrences; DROP FUNCTION expire_during_native_evidence()`)
	require.NoError(t, err)
	_, err = repo.ClaimSourceSession(ctx, fence.Authority, fence.Generation, uuid.New(), time.Minute)
	require.NoError(t, err)
	reset, err := repo.ResolveSourceOccurrence(ctx, ref)
	require.NoError(t, err)
	require.Equal(t, football.EvidenceUncertain, reset.Evidence.State)
	require.Nil(t, reset.Evidence.Since)
	require.Equal(t, before.Evidence.Incident, reset.Evidence.Incident, "a successor clears credit, not diagnostic facts")
}
