// ESPN discovery integration tests bind catalog reads to durable event context and independent progress.
package pg_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	discoveryactivity "github.com/vedantadhobley/found-footy/internal/activity/discovery"
	discoverycontract "github.com/vedantadhobley/found-footy/internal/contract/discovery"
	twittercontract "github.com/vedantadhobley/found-footy/internal/contract/twittersearch"
	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/infra/espn"
	"github.com/vedantadhobley/found-footy/internal/infra/pg"
)

// mediaCatalogStub captures source-native match identity without network reads.
type mediaCatalogStub struct {
	clips []espn.MediaClip
	err   error
	calls []football.MatchID
}

// Media returns retained catalog evidence for the requested source identity.
func (s *mediaCatalogStub) Media(_ context.Context, matchID football.MatchID) ([]espn.MediaClip, error) {
	s.calls = append(s.calls, matchID)
	return s.clips, s.err
}

// mediaActivityContext supplies a reviewed source binding and a current scorer.
func mediaActivityContext(t *testing.T) (context.Context, *pg.Pool, uuid.UUID, int64, football.MatchID, time.Time) {
	t.Helper()
	ctx, pool, eventID, fixtureID := mediaCandidateFixture(t)
	matchID := football.MatchID("987654")
	err := pg.NewFootballSourceRepo(pool).BindFixture(ctx, football.FixtureBinding{
		FixtureID: fixtureID, Match: football.MatchRef{Source: football.SourceESPN, ID: matchID},
	})
	require.NoError(t, err)
	at := time.Now().UTC().Add(-time.Minute)
	_, err = pool.Exec(ctx, `UPDATE events SET player_name='Harry Kane', first_seen_at=$2 WHERE id=$1`, eventID, at)
	require.NoError(t, err)
	return ctx, pool, eventID, fixtureID, matchID, at
}

// availableMediaClip uses explicit unrestricted policies and a private synthetic locator.
func availableMediaClip(matchID football.MatchID, at time.Time) espn.MediaClip {
	return espn.MediaClip{
		ID: "12345678", MatchID: matchID, Title: "Harry Kane scores a great goal",
		PublishedAt: at, DurationSeconds: 35,
		Variants:           []espn.MediaVariant{{URL: "https://espnmedia-cdn.akamaized.net/espn/media/example.mp4?token=synthetic", Label: "HD"}},
		GeoRestrictions:    &espn.MediaGeoRestrictions{Type: "blacklist"},
		DeviceRestrictions: &espn.MediaDeviceRestrictions{Type: "blacklist"},
	}
}

// TestESPNMediaActivityCurrentEventMapping nominates with the native play rather than headline attribution.
func TestESPNMediaActivityCurrentEventMapping(t *testing.T) {
	ctx, pool, eventID, fixtureID, matchID, at := mediaActivityContext(t)
	clip := availableMediaClip(matchID, at)
	source := &mediaCatalogStub{clips: []espn.MediaClip{clip, clip}}
	a := &discoveryactivity.ESPNActivities{Pool: pool, Source: source, Country: "US", Device: "desktop"}
	out, err := a.SearchESPN(ctx, discoveryactivity.SearchESPNInput{EventID: eventID, FixtureID: fixtureID, Attempt: 4})
	require.NoError(t, err)
	require.Equal(t, []football.MatchID{matchID}, source.calls)
	require.Len(t, out.Candidates, 1, "duplicate catalog IDs must not create another sighting")
	expected := discoverycontract.CandidateEvidence{
		EventID: eventID, FixtureID: fixtureID, SearchAttempt: 4, Query: "espn:fixture:" + string(matchID),
		TweetURL: discoverycontract.ESPNPageURL(clip.ID), TweetText: clip.Title,
		VideoPageURL: discoverycontract.ESPNPageURL(clip.ID), DurationSeconds: 35, Username: "ESPN",
		Reference: &discoverycontract.CandidateReference{Source: discoverycontract.CandidateSourceESPN, ID: clip.ID, MatchID: string(matchID), PlayID: "55509650"},
	}
	require.Equal(t, expected, out.Candidates[0], "private media locators must not enter durable candidate evidence")

	_, err = pool.Exec(ctx, `UPDATE events SET player_name='Jamal Musiala' WHERE id=$1`, eventID)
	require.NoError(t, err)
	out, err = a.SearchESPN(ctx, discoveryactivity.SearchESPNInput{EventID: eventID, FixtureID: fixtureID, Attempt: 5})
	require.NoError(t, err)
	require.Len(t, out.Candidates, 1, "nomination is independent of mutable scorer names; fresh detail resolution verifies the expected play")
	require.Equal(t, "55509650", out.Candidates[0].Reference.PlayID)
	require.Len(t, source.calls, 1, "same-fixture reads should reuse one bounded catalog response")
}

// TestESPNMediaActivityRequiresCurrentGeneration rejects stale UUIDs before any source acquisition.
func TestESPNMediaActivityRequiresCurrentGeneration(t *testing.T) {
	ctx, pool, eventID, fixtureID, matchID, at := mediaActivityContext(t)
	var occurrence uuid.UUID
	require.NoError(t, pool.QueryRow(ctx, `SELECT source_occurrence_id FROM events WHERE id=$1`, eventID).Scan(&occurrence))
	current := uuid.New()
	require.NoError(t, insertSourceEvent(ctx, pool, current, fixtureID, nil, occurrence, 2))
	_, err := pool.Exec(ctx, `UPDATE source_occurrences SET current_event_id=$2,current_generation=2 WHERE id=$1`, occurrence, current)
	require.NoError(t, err)
	source := &mediaCatalogStub{clips: []espn.MediaClip{availableMediaClip(matchID, at)}}
	a := &discoveryactivity.ESPNActivities{Pool: pool, Source: source, Country: "US", Device: "desktop"}
	out, err := a.SearchESPN(ctx, discoveryactivity.SearchESPNInput{EventID: eventID, FixtureID: fixtureID, Attempt: 1})
	require.NoError(t, err)
	require.Empty(t, out.Candidates, "a still-present old generation is not a discovery target")
	require.Empty(t, source.calls)
	out, err = a.SearchESPN(ctx, discoveryactivity.SearchESPNInput{EventID: current, FixtureID: fixtureID, Attempt: 1})
	require.NoError(t, err)
	require.Len(t, out.Candidates, 1)
	require.Equal(t, current, out.Candidates[0].EventID)
	require.Equal(t, "55509650", out.Candidates[0].Reference.PlayID)
}

// TestESPNMediaActivityRemovedAndMismatchedEvents never reads source metadata
// for a removed event, a different parent fixture, or an unbound fixture.
func TestESPNMediaActivityRemovedAndMismatchedEvents(t *testing.T) {
	ctx, pool, eventID, fixtureID, matchID, at := mediaActivityContext(t)
	source := &mediaCatalogStub{clips: []espn.MediaClip{availableMediaClip(matchID, at)}}
	a := &discoveryactivity.ESPNActivities{Pool: pool, Source: source, Country: "US", Device: "desktop"}
	out, err := a.SearchESPN(ctx, discoveryactivity.SearchESPNInput{EventID: eventID, FixtureID: fixtureID + 1, Attempt: 1})
	require.NoError(t, err)
	require.Empty(t, out.Candidates)
	_, err = pool.Exec(ctx, `UPDATE events SET removed=true, removed_reason='var', removed_at=NOW() WHERE id=$1`, eventID)
	require.NoError(t, err)
	out, err = a.SearchESPN(ctx, discoveryactivity.SearchESPNInput{EventID: eventID, FixtureID: fixtureID, Attempt: 1})
	require.NoError(t, err)
	require.Empty(t, out.Candidates)
	otherFixture := fixtureID + 1
	seedFixture(t, ctx, pg.NewFixtureRepo(pool), otherFixture)
	otherEvent := seedIntegrityEvent(t, ctx, pool, otherFixture, "unbound-media")
	out, err = a.SearchESPN(ctx, discoveryactivity.SearchESPNInput{EventID: otherEvent, FixtureID: otherFixture, Attempt: 1})
	require.NoError(t, err)
	require.Empty(t, out.Candidates)
	require.Empty(t, source.calls)
}

// TestESPNMediaActivityUnavailableIsNotEmpty retains source failures as errors
// instead of a usable empty catalog or a successful candidate observation.
func TestESPNMediaActivityUnavailableIsNotEmpty(t *testing.T) {
	ctx, pool, eventID, fixtureID, _, _ := mediaActivityContext(t)
	want := errors.New("retained source failure")
	source := &mediaCatalogStub{err: want}
	a := &discoveryactivity.ESPNActivities{Pool: pool, Source: source, Country: "US", Device: "desktop"}
	out, err := a.SearchESPN(ctx, discoveryactivity.SearchESPNInput{EventID: eventID, FixtureID: fixtureID, Attempt: 1})
	require.ErrorIs(t, err, want)
	require.Empty(t, out.Candidates)
}

// TestESPNMediaProgressIsIndependent preserves Twitter budgets and other
// source metadata while accepting only monotonic ESPN poll checkpoints.
func TestESPNMediaProgressIsIndependent(t *testing.T) {
	ctx, pool, eventID, _ := mediaCandidateFixture(t)
	const workflowID = "source-progress-independent"
	_, err := pool.Exec(ctx, `
		INSERT INTO event_downstream_workflows (event_id, workflow_type, workflow_id, metadata)
		VALUES ($1,'discovery',$2,'{"attempts_completed":6,"unavailable_attempts":2,"sources":{"other":{"retained":true}}}'::jsonb)
	`, eventID, workflowID)
	require.NoError(t, err)
	a := &discoveryactivity.ESPNActivities{Pool: pool}
	progress := discoveryactivity.RecordESPNProgressInput{EventID: eventID, WorkflowID: workflowID, PollsCompleted: 4, State: "available"}
	require.NoError(t, a.RecordESPNProgress(ctx, progress))
	require.NoError(t, a.RecordESPNProgress(ctx, progress), "exact retries remain idempotent")
	older := progress
	older.PollsCompleted, older.State = 2, "unavailable"
	require.NoError(t, a.RecordESPNProgress(ctx, older), "an older existing checkpoint is a valid no-op")
	var state string
	var other bool
	require.NoError(t, pool.QueryRow(ctx, `
		SELECT metadata#>>'{sources,espn,state}', (metadata#>>'{sources,other,retained}')::boolean
		FROM event_downstream_workflows WHERE event_id=$1 AND workflow_id=$2
	`, eventID, workflowID).Scan(&state, &other))
	require.Equal(t, "available", state)
	require.True(t, other)
	recovery := &discoveryactivity.Activities{Pool: pool}
	got, err := recovery.LoadEventRecoveryState(ctx, discoveryactivity.LoadEventRecoveryStateInput{
		EventID: eventID, WorkflowType: "discovery", WorkflowID: workflowID,
	})
	require.NoError(t, err)
	require.Equal(t, 6, got.AttemptsCompleted)
	require.Equal(t, 2, got.UnavailableAttempts)
	require.Equal(t, 4, got.ESPNPollsCompleted)
	require.NoError(t, recovery.RecordDiscoveryProgress(ctx, discoveryactivity.RecordDiscoveryProgressInput{
		EventID: eventID, WorkflowType: "discovery", WorkflowID: workflowID, Attempt: 7,
		LastSearchState: twittercontract.ResultRendered,
	}))
	got, err = recovery.LoadEventRecoveryState(ctx, discoveryactivity.LoadEventRecoveryStateInput{
		EventID: eventID, WorkflowType: "discovery", WorkflowID: workflowID,
	})
	require.NoError(t, err)
	require.Equal(t, 7, got.AttemptsCompleted)
	require.Equal(t, 4, got.ESPNPollsCompleted, "Twitter checkpoint writes must not reset ESPN progress")
}

// TestESPNMediaProgressMissingOwnershipFails distinguishes a stale retry from
// work that never acquired its required downstream ownership row.
func TestESPNMediaProgressMissingOwnershipFails(t *testing.T) {
	ctx, pool, eventID, _ := mediaCandidateFixture(t)
	a := &discoveryactivity.ESPNActivities{Pool: pool}
	err := a.RecordESPNProgress(ctx, discoveryactivity.RecordESPNProgressInput{
		EventID: eventID, WorkflowID: "missing-checklist", PollsCompleted: 1, State: "available",
	})
	require.Error(t, err, "missing checklist must not masquerade as successful progress")
}
