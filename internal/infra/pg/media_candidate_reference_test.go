// Media candidate tests retain source identity through durable recovery and legacy retries.
package pg_test

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"

	discoveryactivity "github.com/vedantadhobley/found-footy/internal/activity/discovery"
	discoverycontract "github.com/vedantadhobley/found-footy/internal/contract/discovery"
	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/domain/video"
	"github.com/vedantadhobley/found-footy/internal/infra/pg"
	"github.com/vedantadhobley/found-footy/migrations"
)

// mediaCandidateFixture creates a genuine source-bound generation, not a rewritten legacy key.
func mediaCandidateFixture(t *testing.T) (context.Context, *pg.Pool, uuid.UUID, int64) {
	t.Helper()
	ctx, pool, fixtures := setupRepo(t)
	const fixtureID int64 = 9481
	seedFixture(t, ctx, fixtures, fixtureID)
	eventID := seedMediaNativeEvent(t, ctx, pool, fixtureID, "987654", "55509650")
	return ctx, pool, eventID, fixtureID
}

// seedMediaNativeEvent reuses native occurrence/generation fixtures and publishes its current pointer.
func seedMediaNativeEvent(t *testing.T, ctx context.Context, pool *pg.Pool, fixtureID int64, matchID, playID string) uuid.UUID {
	t.Helper()
	binding := football.FixtureBinding{FixtureID: fixtureID, Match: football.MatchRef{Source: football.SourceESPN, ID: football.MatchID(matchID)}}
	require.NoError(t, pg.NewFootballSourceRepo(pool).BindFixture(ctx, binding))
	occurrence := insertSourceOccurrence(t, ctx, pool, binding, playID)
	eventID := uuid.New()
	require.NoError(t, insertSourceEvent(ctx, pool, eventID, fixtureID, nil, occurrence, 1))
	_, err := pool.Exec(ctx, `UPDATE source_occurrences SET current_event_id=$2,current_generation=1 WHERE id=$1`, occurrence, eventID)
	require.NoError(t, err)
	return eventID
}

// espnCandidateEvidence uses stable public identity, never a CDN download URL.
func espnCandidateEvidence(eventID uuid.UUID, fixtureID int64) discoverycontract.CandidateEvidence {
	return discoverycontract.CandidateEvidence{
		EventID: eventID, FixtureID: fixtureID, SearchAttempt: 1, Query: "ESPN match videos",
		TweetURL: discoverycontract.ESPNPageURL("12345678"), TweetText: "A goal",
		Reference: &discoverycontract.CandidateReference{
			Source: discoverycontract.CandidateSourceESPN, ID: "12345678", MatchID: "987654", PlayID: "55509650",
		},
	}
}

// TestMediaCandidateReferenceRecovery proves new and historical candidates share
// one recovery path without changing a legacy nil-reference payload.
func TestMediaCandidateReferenceRecovery(t *testing.T) {
	ctx, pool, eventID, fixtureID := mediaCandidateFixture(t)
	const workflowID = "media-reference-recovery"
	if _, err := pool.Exec(ctx, `
		INSERT INTO event_downstream_workflows (event_id, workflow_type, workflow_id, metadata)
		VALUES ($1, 'discovery', $2, '{"sources":{"espn":{"polls_completed":3}}}'::jsonb)
	`, eventID, workflowID); err != nil {
		t.Fatalf("seed checklist: %v", err)
	}
	candidates := []discoverycontract.CandidateEvidence{
		{EventID: eventID, FixtureID: fixtureID, SearchAttempt: 1, Query: "legacy",
			TweetURL: "https://x.com/u/status/1", VideoPageURL: "legacy video"},
		{EventID: eventID, FixtureID: fixtureID, SearchAttempt: 1, Query: "explicit Twitter",
			TweetURL: "https://x.com/u/status/2", Reference: &discoverycontract.CandidateReference{
				Source: discoverycontract.CandidateSourceTwitter, ID: "2",
			}},
		espnCandidateEvidence(eventID, fixtureID),
	}
	repo := pg.NewCandidateRepo(pool)
	for _, candidate := range candidates {
		inserted, err := repo.Observe(ctx, candidate)
		if err != nil || !inserted {
			t.Fatalf("observe = %v, %v", inserted, err)
		}
		inserted, err = repo.Observe(ctx, candidate)
		if err != nil || inserted {
			t.Fatalf("retry observe = %v, %v", inserted, err)
		}
	}
	if err := repo.Complete(ctx, candidates[2], discoverycontract.OutcomeRejected, "test", nil); err != nil {
		t.Fatalf("complete ESPN candidate: %v", err)
	}
	activities := &discoveryactivity.Activities{Pool: pool}
	state, err := activities.LoadEventRecoveryState(ctx, discoveryactivity.LoadEventRecoveryStateInput{
		EventID: eventID, WorkflowType: "discovery", WorkflowID: workflowID,
	})
	if err != nil {
		t.Fatalf("recover: %v", err)
	}
	if state.ESPNPollsCompleted != 3 || state.AttemptsCompleted != 0 || state.UnavailableAttempts != 0 {
		t.Fatalf("source-specific progress = %+v", state)
	}
	if len(state.Candidates) != len(candidates) {
		t.Fatalf("recovered %d candidates, want %d", len(state.Candidates), len(candidates))
	}
	byURL := make(map[string]discoveryactivity.RecoveryCandidate, len(state.Candidates))
	for _, candidate := range state.Candidates {
		byURL[candidate.TweetURL] = candidate
	}
	for i, expected := range candidates {
		got, ok := byURL[expected.TweetURL]
		if !ok || !reflect.DeepEqual(got.Evidence, expected) || got.Pending != (i != 2) {
			t.Errorf("recovered candidate %d = %+v, want %+v", i, got, expected)
		}
	}
	var historicalNull bool
	if err := pool.QueryRow(ctx, `
		SELECT source_ref IS NULL FROM event_search_candidates
		WHERE event_id=$1 AND tweet_url=$2
	`, eventID, candidates[0].TweetURL).Scan(&historicalNull); err != nil || !historicalNull {
		t.Fatalf("legacy source_ref remains SQL NULL = %v, %v", historicalNull, err)
	}
}

// TestMediaCandidateReferenceImmutable rejects contradictory source-native
// retries while preserving update-only legacy terminal payloads.
func TestMediaCandidateReferenceImmutable(t *testing.T) {
	ctx, pool, eventID, fixtureID := mediaCandidateFixture(t)
	repo := pg.NewCandidateRepo(pool)
	candidate := espnCandidateEvidence(eventID, fixtureID)
	if inserted, err := repo.Observe(ctx, candidate); err != nil || !inserted {
		t.Fatalf("observe = %v, %v", inserted, err)
	}
	changed := candidate
	reference := *candidate.Reference
	reference.MatchID = "987655"
	changed.Reference = &reference
	if _, err := repo.Observe(ctx, changed); err == nil {
		t.Fatal("contradictory observation succeeded")
	}
	if err := repo.Complete(ctx, changed, discoverycontract.OutcomeFailed, "test", nil); err == nil {
		t.Fatal("contradictory completion succeeded")
	}
	legacy := candidate
	legacy.Reference = nil
	if inserted, err := repo.Observe(ctx, legacy); err != nil || inserted {
		t.Fatalf("nil-reference retry = %v, %v", inserted, err)
	}
	if err := repo.CompleteLegacy(ctx, eventID, candidate.TweetURL, discoverycontract.OutcomeRejected, "test", nil); err != nil {
		t.Fatalf("legacy completion: %v", err)
	}
	var raw []byte
	var outcome string
	if err := pool.QueryRow(ctx, `
		SELECT source_ref, outcome_class FROM event_search_candidates
		WHERE event_id=$1 AND tweet_url=$2
	`, eventID, candidate.TweetURL).Scan(&raw, &outcome); err != nil {
		t.Fatalf("read reference: %v", err)
	}
	var stored discoverycontract.CandidateReference
	if err := json.Unmarshal(raw, &stored); err != nil || stored != *candidate.Reference || outcome != "rejected" {
		t.Fatalf("stored reference=%+v outcome=%s, error=%v", stored, outcome, err)
	}
}

// TestMediaCandidateReferenceRequiresExactNativePlay prevents one scorer's nearby goals sharing evidence.
func TestMediaCandidateReferenceRequiresExactNativePlay(t *testing.T) {
	ctx, pool, event53, fixtureID := mediaCandidateFixture(t)
	event55 := seedMediaNativeEvent(t, ctx, pool, fixtureID, "987654", "55509729")
	_, err := pool.Exec(ctx, `UPDATE events SET player_name='Valiente',minute=CASE WHEN id=$1 THEN 53 ELSE 55 END WHERE id IN($1,$2)`, event53, event55)
	require.NoError(t, err)
	repo := pg.NewCandidateRepo(pool)
	for _, test := range []struct {
		name        string
		id          uuid.UUID
		match, play string
	}{
		{"55 clip on 53 goal", event53, "987654", "55509729"},
		{"53 clip on 55 goal", event55, "987654", "55509650"},
		{"another match", event53, "987655", "55509650"},
	} {
		t.Run(test.name, func(t *testing.T) {
			evidence := espnCandidateEvidence(test.id, fixtureID)
			evidence.Reference.MatchID, evidence.Reference.PlayID = test.match, test.play
			inserted, err := repo.Observe(ctx, evidence)
			require.Error(t, err)
			require.False(t, inserted)
			require.Error(t, repo.Complete(ctx, evidence, discoverycontract.OutcomePromoted, "", nil))
			var count int
			require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM event_search_candidates WHERE event_id=$1`, test.id).Scan(&count))
			require.Zero(t, count, "reference rejection must precede the candidate write")
		})
	}
	legacyEvent := seedIntegrityEvent(t, ctx, pool, fixtureID, "legacy-no-native-media")
	_, err = repo.Observe(ctx, espnCandidateEvidence(legacyEvent, fixtureID))
	require.Error(t, err, "a fixture mapping alone cannot invent a native event/play binding")
	evidence := espnCandidateEvidence(event53, fixtureID)
	inserted, err := repo.Observe(ctx, evidence)
	require.NoError(t, err)
	require.True(t, inserted)
	first := evidence
	first.Reference = nil
	first.Query, first.SearchAttempt = "retry cannot rewrite first observation", 8
	inserted, err = repo.Observe(ctx, first)
	require.NoError(t, err)
	require.False(t, inserted)
	var query, play string
	var attempt int
	require.NoError(t, pool.QueryRow(ctx, `SELECT query,search_attempt,source_ref->>'play_id' FROM event_search_candidates WHERE event_id=$1`, event53).Scan(&query, &attempt, &play))
	require.Equal(t, evidence.Query, query)
	require.Equal(t, evidence.SearchAttempt, attempt)
	require.Equal(t, "55509650", play)
}

// TestMediaCandidateHistoricalGenerationRetainsEvidence does not gate late outcomes on a current pointer.
func TestMediaCandidateHistoricalGenerationRetainsEvidence(t *testing.T) {
	ctx, pool, oldEvent, fixtureID := mediaCandidateFixture(t)
	var occurrence uuid.UUID
	require.NoError(t, pool.QueryRow(ctx, `SELECT source_occurrence_id FROM events WHERE id=$1`, oldEvent).Scan(&occurrence))
	newEvent := uuid.New()
	require.NoError(t, insertSourceEvent(ctx, pool, newEvent, fixtureID, nil, occurrence, 2))
	_, err := pool.Exec(ctx, `UPDATE source_occurrences SET current_event_id=$2,current_generation=2 WHERE id=$1`, occurrence, newEvent)
	require.NoError(t, err)
	repo := pg.NewCandidateRepo(pool)
	evidence := espnCandidateEvidence(oldEvent, fixtureID)
	inserted, err := repo.Observe(ctx, evidence)
	require.NoError(t, err)
	require.True(t, inserted, "historical occurrence identity is valid even after its current pointer moves")
	_, err = pool.Exec(ctx, `UPDATE events SET removed=true,removed_reason='var',removed_at=NOW() WHERE id=$1`, oldEvent)
	require.NoError(t, err)
	require.NoError(t, repo.Complete(ctx, evidence, discoverycontract.OutcomePromoted, "", nil))
	var outcome, reason, play string
	require.NoError(t, pool.QueryRow(ctx, `SELECT outcome_class,reject_reason,source_ref->>'play_id' FROM event_search_candidates WHERE event_id=$1`, oldEvent).Scan(&outcome, &reason, &play))
	require.Equal(t, "rejected", outcome)
	require.Equal(t, discoverycontract.RejectReasonEventRemoved, reason)
	require.Equal(t, evidence.Reference.PlayID, play)
	evidence.EventID = newEvent
	inserted, err = repo.Observe(ctx, evidence)
	require.NoError(t, err)
	require.True(t, inserted, "the new UUID keeps separate evidence for the same native play")
}

// TestMediaCandidatePlacementRetainsPlayBinding preserves evidence through atomic accepted placement.
func TestMediaCandidatePlacementRetainsPlayBinding(t *testing.T) {
	ctx, pool, eventID, fixtureID := mediaCandidateFixture(t)
	assets, shares := pg.NewAssetRepo(pool), pg.NewShareRepo(pool)
	winner := insertPlacementAsset(t, assets, eventID, fixtureID, "espn-play-binding", 1)
	insertPlacementShare(t, shares, winner, 1)
	evidence := espnCandidateEvidence(eventID, fixtureID)
	placement := video.ClipPlacement{
		EventID: eventID, FixtureID: fixtureID, ObservedAssetID: winner.ID, WinnerAssetID: winner.ID, Verified: true,
		Candidates: []video.PlacementCandidate{{Evidence: evidence, Outcome: discoverycontract.OutcomeDuplicate}},
	}
	repo := pg.NewPlacementRepo(pool)
	_, err := repo.CommitClipPlacement(ctx, placement)
	require.NoError(t, err)
	_, err = repo.CommitClipPlacement(ctx, placement)
	require.NoError(t, err)
	var raw []byte
	var outcome string
	require.NoError(t, pool.QueryRow(ctx, `SELECT source_ref,outcome_class FROM event_search_candidates WHERE event_id=$1`, eventID).Scan(&raw, &outcome))
	var stored discoverycontract.CandidateReference
	require.NoError(t, json.Unmarshal(raw, &stored))
	require.Equal(t, *evidence.Reference, stored)
	require.Equal(t, "duplicate", outcome)
	wrong := *evidence.Reference
	wrong.PlayID = "55509729"
	placement.Candidates[0].Evidence.Reference = &wrong
	_, err = repo.CommitClipPlacement(ctx, placement)
	require.Error(t, err, "accepted placement cannot change the native evidence binding")
}

// TestMediaCandidateReferenceLegacyAbsenceCannotChooseESPN refuses to retrofit
// an ESPN resolver onto evidence which recovery still interprets as Twitter.
func TestMediaCandidateReferenceLegacyAbsenceCannotChooseESPN(t *testing.T) {
	ctx, pool, eventID, fixtureID := mediaCandidateFixture(t)
	repo := pg.NewCandidateRepo(pool)
	espn := espnCandidateEvidence(eventID, fixtureID)
	legacy := espn
	legacy.Reference = nil
	if inserted, err := repo.Observe(ctx, legacy); err != nil || !inserted {
		t.Fatalf("legacy observation = %v, %v", inserted, err)
	}
	if _, err := repo.Observe(ctx, espn); err == nil {
		t.Fatal("ESPN reference was accepted over a legacy-only observation")
	}
	if err := repo.Complete(ctx, espn, discoverycontract.OutcomePromoted, "", nil); err == nil {
		t.Fatal("ESPN completion was accepted over a legacy-only observation")
	}
	if inserted, err := repo.Observe(ctx, legacy); err != nil || inserted {
		t.Fatalf("historical nil-reference retry = %v, %v", inserted, err)
	}
	var legacyPending bool
	if err := pool.QueryRow(ctx, `
		SELECT source_ref IS NULL AND outcome_class='pending'
		FROM event_search_candidates WHERE event_id=$1 AND tweet_url=$2
	`, eventID, espn.TweetURL).Scan(&legacyPending); err != nil || !legacyPending {
		t.Fatalf("legacy reference and outcome retained = %v, %v", legacyPending, err)
	}
	twitter := legacy
	twitter.TweetURL = "https://x.com/u/status/12345678"
	if inserted, err := repo.Observe(ctx, twitter); err != nil || !inserted {
		t.Fatalf("legacy Twitter observation = %v, %v", inserted, err)
	}
	twitter.Reference = &discoverycontract.CandidateReference{Source: discoverycontract.CandidateSourceTwitter, ID: "12345678"}
	if inserted, err := repo.Observe(ctx, twitter); err != nil || inserted {
		t.Fatalf("explicit Twitter identity on historical observation = %v, %v", inserted, err)
	}
}

// TestMediaCandidateReferenceRemovalAndCrossEventScope retains source identity
// when removal wins and does not deduplicate a native clip across distinct events.
func TestMediaCandidateReferenceRemovalAndCrossEventScope(t *testing.T) {
	ctx, pool, eventID, fixtureID := mediaCandidateFixture(t)
	if _, err := pool.Exec(ctx, `
		UPDATE events SET removed=true, removed_reason='var', removed_at=NOW()
		WHERE id=$1
	`, eventID); err != nil {
		t.Fatalf("remove event: %v", err)
	}
	repo := pg.NewCandidateRepo(pool)
	candidate := espnCandidateEvidence(eventID, fixtureID)
	if err := repo.Complete(ctx, candidate, discoverycontract.OutcomePromoted, "", nil); err != nil {
		t.Fatalf("complete removed observation: %v", err)
	}
	var outcome, reason, source string
	if err := pool.QueryRow(ctx, `
		SELECT outcome_class, reject_reason, source_ref->>'source'
		FROM event_search_candidates WHERE event_id=$1 AND tweet_url=$2
	`, eventID, candidate.TweetURL).Scan(&outcome, &reason, &source); err != nil {
		t.Fatalf("read removed observation: %v", err)
	}
	if outcome != "rejected" || reason != discoverycontract.RejectReasonEventRemoved || source != "espn" {
		t.Fatalf("removed candidate = %q/%q/%q", outcome, reason, source)
	}
	otherEvent := seedMediaNativeEvent(t, ctx, pool, fixtureID, "987654", "55509729")
	candidate.EventID = otherEvent
	reference := *candidate.Reference
	reference.PlayID = "55509729"
	candidate.Reference = &reference
	if inserted, err := repo.Observe(ctx, candidate); err != nil || !inserted {
		t.Fatalf("observe same clip for independent event = %v, %v", inserted, err)
	}
	var playID string
	require.NoError(t, pool.QueryRow(ctx, `SELECT source_ref->>'play_id' FROM event_search_candidates WHERE event_id=$1 AND tweet_url=$2`, otherEvent, candidate.TweetURL).Scan(&playID))
	require.Equal(t, reference.PlayID, playID)
}

// TestMediaCandidateReferenceDatabaseBounds proves malformed references cannot
// bypass the adapter through direct SQL or nullable CHECK expression results.
func TestMediaCandidateReferenceDatabaseBounds(t *testing.T) {
	ctx, pool, eventID, fixtureID := mediaCandidateFixture(t)
	page := discoverycontract.ESPNPageURL("12345678")
	cases := []struct {
		name, reference, page string
	}{
		{"JSON null", `null`, page},
		{"array", `[]`, page},
		{"empty object", `{}`, page},
		{"unknown source", `{"source":"other","id":"12345678"}`, page},
		{"nonstring source", `{"source":true,"id":"12345678"}`, page},
		{"numeric ID", `{"source":"espn","id":12345678,"match_id":"987654","play_id":"55509650"}`, page},
		{"zero ID", `{"source":"espn","id":"0","match_id":"987654","play_id":"55509650"}`, discoverycontract.ESPNPageURL("0")},
		{"leading zero", `{"source":"espn","id":"0123","match_id":"987654","play_id":"55509650"}`, discoverycontract.ESPNPageURL("0123")},
		{"long ID", `{"source":"espn","id":"` + strings.Repeat("1", 33) + `","match_id":"987654","play_id":"55509650"}`, discoverycontract.ESPNPageURL(strings.Repeat("1", 33))},
		{"missing match", `{"source":"espn","id":"12345678","play_id":"55509650"}`, page},
		{"null match", `{"source":"espn","id":"12345678","match_id":null,"play_id":"55509650"}`, page},
		{"missing play", `{"source":"espn","id":"12345678","match_id":"987654"}`, page},
		{"null play", `{"source":"espn","id":"12345678","match_id":"987654","play_id":null}`, page},
		{"numeric play", `{"source":"espn","id":"12345678","match_id":"987654","play_id":55509650}`, page},
		{"zero play", `{"source":"espn","id":"12345678","match_id":"987654","play_id":"0"}`, page},
		{"leading zero play", `{"source":"espn","id":"12345678","match_id":"987654","play_id":"055509650"}`, page},
		{"long play", `{"source":"espn","id":"12345678","match_id":"987654","play_id":"` + strings.Repeat("1", 33) + `"}`, page},
		{"wrong page ID", `{"source":"espn","id":"12345678","match_id":"987654","play_id":"55509650"}`, discoverycontract.ESPNPageURL("12345679")},
		{"signed page", `{"source":"espn","id":"12345678","match_id":"987654","play_id":"55509650"}`, page + "?token=not-a-real-token"},
		{"extra locator", `{"source":"espn","id":"12345678","match_id":"987654","play_id":"55509650","url":"https://example.invalid/media"}`, page},
		{"Twitter wrong ID", `{"source":"twitter","id":"12345678"}`, "https://x.com/u/status/12345679"},
		{"Twitter match", `{"source":"twitter","id":"12345678","match_id":"987654"}`, "https://x.com/u/status/12345678"},
		{"Twitter play", `{"source":"twitter","id":"12345678","play_id":"55509650"}`, "https://x.com/u/status/12345678"},
		{"Twitter empty play", `{"source":"twitter","id":"12345678","play_id":""}`, "https://x.com/u/status/12345678"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := pool.Exec(ctx, `
				INSERT INTO event_search_candidates (
					event_id, fixture_id, search_attempt, query, tweet_url, video_page_url, source_ref
				) VALUES ($1,$2,1,'q',$3,'',$4::jsonb)
			`, eventID, fixtureID, tc.page, tc.reference)
			var pgError *pgconn.PgError
			if !errors.As(err, &pgError) || pgError.Code != "23514" || pgError.ConstraintName != "event_search_candidates_source_reference" {
				t.Fatalf("invalid reference error = %v, want source-reference CHECK failure", err)
			}
		})
	}
	invalid := espnCandidateEvidence(eventID, fixtureID)
	invalid.Reference.MatchID = ""
	if _, err := pg.NewCandidateRepo(pool).Observe(ctx, invalid); err == nil {
		t.Fatal("adapter accepted missing match identity")
	}
}

// TestMediaCandidateReferenceMigration preserves legacy observations while
// adding the nullable source column and durable identity constraint.
func TestMediaCandidateReferenceMigration(t *testing.T) {
	ctx, pool, _ := setupMigrationPool(t)
	if err := pool.Migrate(ctx, migrations.FS); err != nil {
		t.Fatalf("adopt fresh schema: %v", err)
	}
	fixtures := pg.NewFixtureRepo(pool)
	const fixtureID int64 = 9482
	seedFixture(t, ctx, fixtures, fixtureID)
	eventID := seedIntegrityEvent(t, ctx, pool, fixtureID, "legacy-media-migration")
	if _, err := pool.Exec(ctx, `
		INSERT INTO event_search_candidates (
			event_id, fixture_id, search_attempt, query, tweet_url, video_page_url
		) VALUES ($1,$2,1,'legacy','https://x.com/u/status/1','old-video')
	`, eventID, fixtureID); err != nil {
		t.Fatalf("seed legacy candidate: %v", err)
	}
	// Rewind the whole ledger suffix so later migrations cannot create an
	// artificial gap ahead of the historical source-column upgrade under test.
	if _, err := pool.Exec(ctx, `
		ALTER TABLE event_search_candidates DROP COLUMN source_ref CASCADE;
		DELETE FROM schema_migrations WHERE version >= '20261121_01_media_candidates'
	`); err != nil {
		t.Fatalf("model old durable schema: %v", err)
	}
	if err := pool.Migrate(ctx, migrations.FS); err != nil {
		t.Fatalf("apply media candidate migration: %v", err)
	}
	if err := pool.VerifyMigrations(ctx, migrations.FS); err != nil {
		t.Fatalf("verify media candidate migration: %v", err)
	}
	var historicalNull bool
	if err := pool.QueryRow(ctx, `
		SELECT source_ref IS NULL FROM event_search_candidates WHERE event_id=$1
	`, eventID).Scan(&historicalNull); err != nil || !historicalNull {
		t.Fatalf("legacy candidate after migration = %v, %v", historicalNull, err)
	}
	nativeID := seedMediaNativeEvent(t, ctx, pool, fixtureID, "987654", "55509650")
	if inserted, err := pg.NewCandidateRepo(pool).Observe(ctx, espnCandidateEvidence(nativeID, fixtureID)); err != nil || !inserted {
		t.Fatalf("post-migration native observation = %v, %v", inserted, err)
	}
	if _, err := pool.Exec(ctx, `
		UPDATE event_search_candidates SET source_ref='{}'::jsonb
		WHERE event_id=$1 AND source_ref IS NOT NULL
	`, nativeID); err == nil {
		t.Fatal("migrated source-reference constraint accepted an empty identity")
	}
	if _, err := pool.Exec(ctx, `
		ALTER TABLE event_search_candidates DROP CONSTRAINT event_search_candidates_source_reference
	`); err != nil {
		t.Fatalf("model constraint drift: %v", err)
	}
	if err := pool.VerifyMigrations(ctx, migrations.FS); err == nil {
		t.Fatal("startup verification accepted missing source-reference protection")
	}
}
