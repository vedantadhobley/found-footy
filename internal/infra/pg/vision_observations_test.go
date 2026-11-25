// Real PostgreSQL tests protect shared inference budgets, exact generations and candidate references.
package pg_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	discovery "github.com/vedantadhobley/found-footy/internal/contract/discovery"
	"github.com/vedantadhobley/found-footy/internal/domain/vision"
	"github.com/vedantadhobley/found-footy/internal/infra/pg"
	"github.com/vedantadhobley/found-footy/migrations"
)

// observationTestPolicy is an offline model contract, never a live gateway activation.
func observationTestPolicy() vision.ObservationPolicy {
	return vision.ObservationPolicy{Version: 1, Enabled: true, Namespace: "test.control.local", Model: "test-model", ModelRevision: "offline-revision", Prompt: "test prompt", Schema: `{"type":"object"}`, SchemaName: "frames", SchemaStrict: true, SamplerVersion: vision.ObservationSamplerVersion, DecoderVersion: vision.ObservationDecoderVersion, FrameFractions: []float64{0.1, 0.5, 0.9}, FrameQuality: 2, Evaluator: vision.EvaluatorVersion, ToleranceMinutes: 1, RequestTimeout: time.Second, ReuseTTL: 4 * time.Hour, LeaseDuration: 16 * time.Second, RetryInitial: time.Second, PollInterval: 2 * time.Second, FailureCooldown: time.Minute, MaxModelAttempts: 3}
}

// observationTestInput creates one exact pending event/checklist with its own evaluation context.
func observationTestInput(t *testing.T, ctx context.Context, pool *pg.Pool, fixtureID int64, policy vision.ObservationPolicy) pg.AcquireVisionObservationInput {
	t.Helper()
	eventID := uuid.New()
	workflowID := "event-" + eventID.String()
	_, err := pool.Exec(ctx, `INSERT INTO events(id,fixture_id,natural_key,event_type,detail,team_id,team_name,minute) VALUES($1,$2,$3,'goal','normal goal',40,'Team',50)`, eventID, fixtureID, eventID.String())
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `INSERT INTO event_downstream_workflows(event_id,workflow_type,workflow_id) VALUES($1,'discovery',$2)`, eventID, workflowID)
	require.NoError(t, err)
	pinned, err := pool.ResolveVisionObservationPolicy(ctx, eventID, workflowID, &policy)
	require.NoError(t, err)
	require.NotNil(t, pinned)
	contract, err := pinned.Contract()
	require.NoError(t, err)
	manifest := vision.ObservationManifest{Version: 1, MediaIdentity: "raw-md5:" + strings.Repeat("a", 32), Contract: contract, Images: []vision.ObservationImage{{SHA256: strings.Repeat("b", 64), MIMEType: "image/jpeg"}, {SHA256: strings.Repeat("c", 64), MIMEType: "image/jpeg"}, {SHA256: strings.Repeat("d", 64), MIMEType: "image/jpeg"}}}
	key, err := manifest.Key()
	require.NoError(t, err)
	evidence := discovery.CandidateEvidence{EventID: eventID, FixtureID: fixtureID, SearchAttempt: 1, Query: "test query", TweetURL: "https://x.com/i/status/1111111111111111111", VideoPageURL: "https://x.com/i/status/1111111111111111111"}
	binding := vision.ObservationBinding{Version: 1, EventID: eventID, FixtureID: fixtureID, TweetURL: evidence.TweetURL, Key: key, Policy: *pinned, Manifest: manifest, Clip: vision.ObservationClip{MD5: strings.Repeat("a", 32), StagingKey: "staging/" + eventID.String(), HashVersion: "hash-v1", FrameHashes: []uint64{1, 2, 3}, Width: 1920, Height: 1080, DurationMS: 10000, SizeBytes: 1024}, FramePositions: []float64{1, 5, 9}, Expected: vision.Expected{Elapsed: 50}}
	require.NoError(t, binding.ValidatePrepared())
	return pg.AcquireVisionObservationInput{Evidence: evidence, WorkflowID: workflowID, Binding: binding, OwnerToken: uuid.New()}
}

// observationTestResult represents successful extraction whose false content observations may reject an event.
func observationTestResult(in pg.AcquireVisionObservationInput, id uuid.UUID) vision.ObservationResult {
	return vision.ObservationResult{Version: 1, ID: id, Key: in.Binding.Key, Manifest: in.Binding.Manifest, Frames: []vision.FrameObservation{{}, {}, {}}, ObservedAt: time.Now().UTC(), Model: in.Binding.Policy.Model, Origin: vision.EvaluationOrigin{WorkflowID: in.WorkflowID, RunID: "real-test-run", ActivityID: "real-test-attempt", Attempt: 1}, RequestID: "test-request"}
}

// readyObservationRetry removes only a disposable test cooldown while preserving its attempt counter.
func readyObservationRetry(t *testing.T, ctx context.Context, pool *pg.Pool, id uuid.UUID) {
	t.Helper()
	_, err := pool.Exec(ctx, `UPDATE vision_observations SET created_at=clock_timestamp()-interval '1 hour',not_before=clock_timestamp()-interval '1 second',lease_until=NULL WHERE id=$1`, id)
	require.NoError(t, err)
}

// TestVisionObservationStore covers cross-event ownership, stable completion and protected expiry.
func TestVisionObservationStore(t *testing.T) {
	ctx, pool, fixtures := setupRepo(t)
	require.NoError(t, fixtures.Insert(ctx, makeStaging(9511, time.Now())))
	policy := observationTestPolicy()
	first := observationTestInput(t, ctx, pool, 9511, policy)
	first.Binding.Clip.FrameHashes[0] = 1<<63 + 1
	otherPolicy := policy
	otherPolicy.ToleranceMinutes = 2
	otherPolicy.RequestTimeout = 2 * time.Second
	otherPolicy.LeaseDuration = 17 * time.Second
	second := observationTestInput(t, ctx, pool, 9511, otherPolicy)
	second.Binding.Expected.Elapsed = 75
	inputs := []pg.AcquireVisionObservationInput{first, second}
	out := make([]pg.VisionObservationSnapshot, 2)
	errs := make([]error, 2)
	var wg sync.WaitGroup
	for i := range inputs {
		wg.Add(1)
		go func(i int) { defer wg.Done(); out[i], errs[i] = pool.AcquireVisionObservation(ctx, inputs[i]) }(i)
	}
	wg.Wait()
	require.NoError(t, errs[0])
	require.NoError(t, errs[1])
	require.Equal(t, out[0].Binding.ObservationID, out[1].Binding.ObservationID)
	require.NotEqual(t, out[0].Acquired, out[1].Acquired)
	owner := 0
	if out[1].Acquired {
		owner = 1
	}
	require.Equal(t, inputs[owner].Binding.Policy.RequestTimeout, out[0].RequestTimeout)
	require.Equal(t, inputs[owner].Binding.Policy.RequestTimeout, out[1].RequestTimeout)
	id := out[owner].Binding.ObservationID
	require.Equal(t, first.Binding.Expected, out[0].Binding.Expected)
	require.Equal(t, second.Binding.Expected, out[1].Binding.Expected)
	mutated := inputs[0]
	mutated.Binding.Clip.FrameHashes = append([]uint64(nil), inputs[0].Binding.Clip.FrameHashes...)
	mutated.Binding.Clip.FrameHashes[0]++
	_, err := pool.AcquireVisionObservation(ctx, mutated)
	require.ErrorIs(t, err, pg.ErrVisionObservationConflict, "large dense-hash integers must compare exactly")
	again, err := pool.AcquireVisionObservation(ctx, inputs[owner])
	require.NoError(t, err)
	require.False(t, again.Acquired)
	require.Equal(t, 1, again.Attempts)
	inserted, err := pg.NewCandidateRepo(pool).Observe(ctx, inputs[owner].Evidence)
	require.NoError(t, err)
	require.False(t, inserted)
	var bindingID *uuid.UUID
	require.NoError(t, pool.QueryRow(ctx, `SELECT vision_observation_id FROM event_search_candidates WHERE event_id=$1`, inputs[owner].Evidence.EventID).Scan(&bindingID))
	require.NotNil(t, bindingID)
	require.Equal(t, id, *bindingID, "late observation cannot reset processing")
	result := observationTestResult(inputs[owner], id)
	require.NoError(t, result.Validate())
	ready, err := pool.CompleteVisionObservation(ctx, id, inputs[owner].OwnerToken, result)
	require.NoError(t, err)
	require.Equal(t, pg.VisionObservationReady, ready.State)
	_, err = pool.CompleteVisionObservation(ctx, id, inputs[owner].OwnerToken, result)
	require.NoError(t, err)
	_, err = pool.CompleteVisionObservation(ctx, id, uuid.New(), result)
	require.ErrorIs(t, err, pg.ErrVisionObservationConflict)
	read, err := pool.ReadVisionObservation(ctx, first.Binding.Key, id)
	require.NoError(t, err)
	require.False(t, read.Result.Frames[0].Soccer)
	_, err = pool.Exec(ctx, `UPDATE vision_observations SET expires_at=completed_at WHERE id=$1`, id)
	require.NoError(t, err)
	_, err = pool.ReadVisionObservation(ctx, first.Binding.Key, id)
	require.NoError(t, err, "bound ready generation survives reuse expiry")
	third := observationTestInput(t, ctx, pool, 9511, policy)
	waiting, err := pool.AcquireVisionObservation(ctx, third)
	require.NoError(t, err)
	require.True(t, waiting.ProtectedGeneration)
	require.Equal(t, uuid.Nil, waiting.Binding.ObservationID)
	removed, err := pool.CleanupVisionObservations(ctx, 10)
	require.NoError(t, err)
	require.Zero(t, removed)
	for _, in := range inputs {
		require.NoError(t, pg.NewCandidateRepo(pool).Complete(ctx, in.Evidence, discovery.OutcomeRejected, "test", nil))
	}
	var refs int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM event_search_candidates WHERE vision_observation_id=$1`, id).Scan(&refs))
	require.Zero(t, refs)
	fresh, err := pool.AcquireVisionObservation(ctx, third)
	require.NoError(t, err)
	require.True(t, fresh.Acquired)
	require.NotEqual(t, id, fresh.Binding.ObservationID)
	require.Equal(t, 1, fresh.Attempts)
	_, err = pool.ReadVisionObservation(ctx, first.Binding.Key, id)
	require.ErrorIs(t, err, pg.ErrVisionObservationMissing)
	newID := fresh.Binding.ObservationID
	malformed := observationTestResult(third, newID)
	malformed.Frames = malformed.Frames[:2]
	badJSON, err := json.Marshal(malformed)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `UPDATE vision_observations SET state='ready',lease_until=NULL,completed_at=clock_timestamp(),result=$2::jsonb WHERE id=$1`, newID, badJSON)
	require.Error(t, err, "SQL rejects partial ready observations")
	_, err = pool.Exec(ctx, `UPDATE vision_observations SET attempts=4 WHERE id=$1`, newID)
	require.Error(t, err, "SQL is the ultimate three-attempt cap")
	_, err = pool.CompleteVisionObservation(ctx, newID, third.OwnerToken, observationTestResult(third, newID))
	require.NoError(t, err)
	require.NoError(t, pg.NewCandidateRepo(pool).Complete(ctx, third.Evidence, discovery.OutcomeRejected, "test", nil))
	_, err = pool.Exec(ctx, `UPDATE vision_observations SET expires_at=completed_at WHERE id=$1`, newID)
	require.NoError(t, err)
	fourth := observationTestInput(t, ctx, pool, 9511, policy)
	fourth.Binding.Clip.MD5 = strings.Repeat("e", 32)
	fourth.Binding.Manifest.MediaIdentity = "raw-md5:" + fourth.Binding.Clip.MD5
	fourth.Binding.Key, err = fourth.Binding.Manifest.Key()
	require.NoError(t, err)
	_, err = pool.AcquireVisionObservation(ctx, fourth)
	require.NoError(t, err)
	_, err = pool.ReadVisionObservation(ctx, third.Binding.Key, newID)
	require.ErrorIs(t, err, pg.ErrVisionObservationMissing, "acquiring another key opportunistically purges expired unreferenced work")
}

// TestVisionObservationLostOwnersExhaustWithoutRefund keeps three uncertain sends one finite retry unit.
func TestVisionObservationLostOwnersExhaustWithoutRefund(t *testing.T) {
	ctx, pool, fixtures := setupRepo(t)
	require.NoError(t, fixtures.Insert(ctx, makeStaging(9515, time.Now())))
	in := observationTestInput(t, ctx, pool, 9515, observationTestPolicy())
	var id uuid.UUID
	for attempt := 1; attempt <= 3; attempt++ {
		in.OwnerToken = uuid.New()
		got, err := pool.AcquireVisionObservation(ctx, in)
		require.NoError(t, err)
		require.True(t, got.Acquired)
		require.Equal(t, attempt, got.Attempts)
		if id == uuid.Nil {
			id = got.Binding.ObservationID
		}
		require.Equal(t, id, got.Binding.ObservationID)
		_, err = pool.Exec(ctx, `UPDATE vision_observations SET created_at=clock_timestamp()-interval '1 hour',lease_until=clock_timestamp()-interval '1 second' WHERE id=$1`, id)
		require.NoError(t, err)
	}
	in.OwnerToken = uuid.New()
	failed, err := pool.AcquireVisionObservation(ctx, in)
	require.NoError(t, err)
	require.Equal(t, pg.VisionObservationFailed, failed.State)
	require.False(t, failed.Acquired)
	require.Equal(t, 3, failed.Attempts)
	require.Equal(t, "model_request", failed.FailureStage)
	require.Equal(t, "timeout", failed.FailureClass)
}

// TestVisionObservationSharedFailureBudget prevents waiters, takeovers and cooldown from refunding attempts.
func TestVisionObservationSharedFailureBudget(t *testing.T) {
	ctx, pool, fixtures := setupRepo(t)
	require.NoError(t, fixtures.Insert(ctx, makeStaging(9512, time.Now())))
	in := observationTestInput(t, ctx, pool, 9512, observationTestPolicy())
	var id uuid.UUID
	for attempt := 1; attempt <= 3; attempt++ {
		in.OwnerToken = uuid.New()
		got, err := pool.AcquireVisionObservation(ctx, in)
		require.NoError(t, err)
		require.True(t, got.Acquired)
		require.Equal(t, attempt, got.Attempts)
		if id == uuid.Nil {
			id = got.Binding.ObservationID
		}
		require.Equal(t, id, got.Binding.ObservationID)
		failed, err := pool.FailVisionObservation(ctx, id, in.OwnerToken, "request", "transport", true, 5*time.Second)
		require.NoError(t, err)
		require.Equal(t, attempt, failed.Attempts)
		_, err = pool.FailVisionObservation(ctx, id, in.OwnerToken, "request", "transport", true, 5*time.Second)
		require.NoError(t, err, "lost failure completion cannot spend another attempt")
		if attempt < 3 {
			require.Equal(t, pg.VisionObservationPending, failed.State)
			require.WithinDuration(t, time.Now().Add(5*time.Second), failed.NotBefore, time.Second)
			readyObservationRetry(t, ctx, pool, id)
		} else {
			require.Equal(t, pg.VisionObservationFailed, failed.State)
			require.Nil(t, failed.Result)
		}
	}
	readyObservationRetry(t, ctx, pool, id)
	in.OwnerToken = uuid.New()
	failed, err := pool.AcquireVisionObservation(ctx, in)
	require.NoError(t, err)
	require.Equal(t, pg.VisionObservationFailed, failed.State)
	require.False(t, failed.Acquired)
	require.Equal(t, 3, failed.Attempts)
	newInput := observationTestInput(t, ctx, pool, 9512, observationTestPolicy())
	wait, err := pool.AcquireVisionObservation(ctx, newInput)
	require.NoError(t, err)
	require.True(t, wait.ProtectedGeneration)
	require.NoError(t, pg.NewCandidateRepo(pool).Complete(ctx, in.Evidence, discovery.OutcomeFailed, "vision_error", nil))
	fresh, err := pool.AcquireVisionObservation(ctx, newInput)
	require.NoError(t, err)
	require.True(t, fresh.Acquired)
	require.Equal(t, 1, fresh.Attempts)
	require.NotEqual(t, id, fresh.Binding.ObservationID)
}

// TestVisionObservationTakeoverAndRemoval fences stale workers and releases only the removed event's reference.
func TestVisionObservationTakeoverAndRemoval(t *testing.T) {
	ctx, pool, fixtures := setupRepo(t)
	require.NoError(t, fixtures.Insert(ctx, makeStaging(9513, time.Now())))
	in := observationTestInput(t, ctx, pool, 9513, observationTestPolicy())
	first, err := pool.AcquireVisionObservation(ctx, in)
	require.NoError(t, err)
	id := first.Binding.ObservationID
	otherPolicy := observationTestPolicy()
	otherPolicy.RequestTimeout = 2 * time.Second
	otherPolicy.LeaseDuration = 17 * time.Second
	other := observationTestInput(t, ctx, pool, 9513, otherPolicy)
	joined, err := pool.AcquireVisionObservation(ctx, other)
	require.NoError(t, err)
	require.False(t, joined.Acquired)
	_, err = pool.Exec(ctx, `DELETE FROM vision_observations WHERE id=$1`, id)
	require.Error(t, err, "pending-candidate foreign key must prevent direct deletion")
	_, err = pool.ReadVisionObservation(ctx, in.Binding.Key, uuid.New())
	require.ErrorIs(t, err, pg.ErrVisionObservationMissing)
	_, err = pool.FailVisionObservation(ctx, uuid.Nil, in.OwnerToken, "model_request", "timeout", true, 0)
	require.ErrorIs(t, err, pg.ErrVisionObservationConflict)
	_, err = pool.Exec(ctx, `UPDATE vision_observations SET created_at=clock_timestamp()-interval '1 hour',lease_until=clock_timestamp()-interval '1 second' WHERE id=$1`, id)
	require.NoError(t, err)
	other.OwnerToken = uuid.New()
	takeover, err := pool.AcquireVisionObservation(ctx, other)
	require.NoError(t, err)
	require.True(t, takeover.Acquired)
	require.Equal(t, 2, takeover.Attempts)
	require.Equal(t, time.Second, takeover.RequestTimeout, "takeover cannot extend the first owner's inference deadline")
	_, err = pool.CompleteVisionObservation(ctx, id, in.OwnerToken, observationTestResult(in, id))
	require.ErrorIs(t, err, pg.ErrVisionObservationConflict)
	_, removed, err := pg.NewEventRepo(pool).RegisterEventAbsence(ctx, in.Evidence.EventID, "remove-test")
	require.NoError(t, err)
	require.True(t, removed)
	require.NoError(t, pg.NewCandidateRepo(pool).Complete(ctx, in.Evidence, discovery.OutcomeFailed, "canceled", nil))
	var reason string
	var reference *uuid.UUID
	require.NoError(t, pool.QueryRow(ctx, `SELECT reject_reason,vision_observation_id FROM event_search_candidates WHERE event_id=$1`, in.Evidence.EventID).Scan(&reason, &reference))
	require.Equal(t, "event_removed", reason)
	require.Nil(t, reference)
	var refs int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM event_search_candidates WHERE vision_observation_id=$1`, id).Scan(&refs))
	require.Equal(t, 1, refs)
	ready, err := pool.CompleteVisionObservation(ctx, id, other.OwnerToken, observationTestResult(other, id))
	require.NoError(t, err)
	require.Equal(t, pg.VisionObservationReady, ready.State)
	// Only this disposable corruption test removes the FK: ordinary cleanup cannot lose a binding.
	_, err = pool.Exec(ctx, `ALTER TABLE event_search_candidates DROP CONSTRAINT event_search_candidates_vision_observation_id_fkey`)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `DELETE FROM vision_observations WHERE id=$1`, id)
	require.NoError(t, err)
	_, err = pool.AcquireVisionObservation(ctx, other)
	require.ErrorIs(t, err, pg.ErrVisionObservationMissing, "a lost bound generation must not turn into a fresh retry budget")
	var rows int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM vision_observations`).Scan(&rows))
	require.Zero(t, rows)
}

// TestVisionObservationPolicyAndAtomicRollback verifies pinned disable decisions and all-or-nothing bindings.
func TestVisionObservationPolicyAndAtomicRollback(t *testing.T) {
	ctx, pool, fixtures := setupRepo(t)
	require.NoError(t, fixtures.Insert(ctx, makeStaging(9514, time.Now())))
	policy := observationTestPolicy()
	in := observationTestInput(t, ctx, pool, 9514, policy)
	changed := policy
	changed.ModelRevision = "changed"
	pinned, err := pool.ResolveVisionObservationPolicy(ctx, in.Evidence.EventID, in.WorkflowID, &changed)
	require.NoError(t, err)
	require.True(t, policy.Equal(*pinned))
	require.Equal(t, policy.Schema, pinned.Schema, "JSONB must preserve exact schema request bytes")
	_, err = pool.Exec(ctx, `CREATE FUNCTION fail_observation_binding_test() RETURNS trigger AS $$ BEGIN IF NEW.vision_observation_id IS NOT NULL THEN RAISE EXCEPTION 'test rollback'; END IF; RETURN NEW; END $$ LANGUAGE plpgsql; CREATE TRIGGER fail_observation_binding_test BEFORE UPDATE ON event_search_candidates FOR EACH ROW EXECUTE FUNCTION fail_observation_binding_test()`)
	require.NoError(t, err)
	_, err = pool.AcquireVisionObservation(ctx, in)
	require.Error(t, err)
	var observations, candidates int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM vision_observations`).Scan(&observations))
	require.Zero(t, observations)
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM event_search_candidates`).Scan(&candidates))
	require.Zero(t, candidates)
	_, err = pool.Exec(ctx, `DROP TRIGGER fail_observation_binding_test ON event_search_candidates; DROP FUNCTION fail_observation_binding_test()`)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `UPDATE event_downstream_workflows SET metadata='{"search_window":{}}' WHERE event_id=$1`, in.Evidence.EventID)
	require.NoError(t, err)
	disabled, err := pool.ResolveVisionObservationPolicy(ctx, in.Evidence.EventID, in.WorkflowID, &policy)
	require.NoError(t, err)
	require.Nil(t, disabled)
	_, err = pool.Exec(ctx, `UPDATE event_downstream_workflows SET metadata=metadata-'search_window' WHERE event_id=$1`, in.Evidence.EventID)
	require.NoError(t, err)
	disabled, err = pool.ResolveVisionObservationPolicy(ctx, in.Evidence.EventID, in.WorkflowID, &policy)
	require.NoError(t, err)
	require.Nil(t, disabled, "explicit null cannot become enabled after restart")
}

// TestVisionObservationCancellationPreservesTerminal retains committed placement and releases only pending work.
func TestVisionObservationCancellationPreservesTerminal(t *testing.T) {
	ctx, pool, fixtures := setupRepo(t)
	require.NoError(t, fixtures.Insert(ctx, makeStaging(9516, time.Now())))
	in := observationTestInput(t, ctx, pool, 9516, observationTestPolicy())
	_, err := pool.AcquireVisionObservation(ctx, in)
	require.NoError(t, err)
	assetID := uuid.New()
	_, err = pool.Exec(ctx, `INSERT INTO video_assets(id,event_id,fixture_id,s3_bucket,s3_key,md5,frame_hashes,width,height,duration_ms,file_size_bytes,popularity) VALUES($1,$2,$3,'test','test',decode(repeat('a',32),'hex'),decode(repeat('a',16),'hex'),1920,1080,10000,1024,7)`, assetID, in.Evidence.EventID, in.Evidence.FixtureID)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `UPDATE event_search_candidates SET outcome_class='promoted',observed_asset_id=$2,credited_asset_id=$2,outcome_detail='{"committed":true}',outcome_at=clock_timestamp() WHERE event_id=$1`, in.Evidence.EventID, assetID)
	require.NoError(t, err)
	repo := pg.NewCandidateRepo(pool)
	require.NoError(t, repo.CompletePending(ctx, in.Evidence, discovery.OutcomeFailed, "canceled", json.RawMessage(`{"lost_completion":true}`)))
	var outcome, detail string
	var credited, observed uuid.UUID
	var reference *uuid.UUID
	var popularity int
	require.NoError(t, pool.QueryRow(ctx, `SELECT outcome_class,outcome_detail::text,credited_asset_id,observed_asset_id,vision_observation_id FROM event_search_candidates WHERE event_id=$1`, in.Evidence.EventID).Scan(&outcome, &detail, &credited, &observed, &reference))
	require.Equal(t, "promoted", outcome)
	require.JSONEq(t, `{"committed":true}`, detail)
	require.Equal(t, assetID, credited)
	require.Equal(t, assetID, observed)
	require.Nil(t, reference)
	require.NoError(t, pool.QueryRow(ctx, `SELECT popularity FROM video_assets WHERE id=$1`, assetID).Scan(&popularity))
	require.Equal(t, 7, popularity)
	pending := in
	pending.OwnerToken = uuid.New()
	pending.Evidence.TweetURL = "https://x.com/i/status/2222222222222222222"
	pending.Evidence.VideoPageURL = pending.Evidence.TweetURL
	pending.Binding.TweetURL = pending.Evidence.TweetURL
	_, err = pool.AcquireVisionObservation(ctx, pending)
	require.NoError(t, err)
	require.NoError(t, repo.CompletePending(ctx, pending.Evidence, discovery.OutcomeFailed, "canceled", nil))
	require.NoError(t, pool.QueryRow(ctx, `SELECT outcome_class,vision_observation_id FROM event_search_candidates WHERE event_id=$1 AND tweet_url=$2`, pending.Evidence.EventID, pending.Evidence.TweetURL).Scan(&outcome, &reference))
	require.Equal(t, "failed", outcome)
	require.Nil(t, reference)
}

// TestVisionObservationMigrationReapplyAndVerification exercises the real immutable suffix and drift checks.
func TestVisionObservationMigrationReapplyAndVerification(t *testing.T) {
	ctx, pool, _ := setupRepo(t)
	_, err := pool.Exec(ctx, `ALTER TABLE event_search_candidates DROP COLUMN vision_processing CASCADE; ALTER TABLE event_search_candidates DROP COLUMN vision_observation_id CASCADE; DROP TABLE vision_observations; DROP FUNCTION release_candidate_vision_observation() CASCADE`)
	require.NoError(t, err)
	require.NoError(t, pool.Migrate(ctx, migrations.FS))
	require.NoError(t, pool.Migrate(ctx, migrations.FS))
	require.NoError(t, pool.VerifyMigrations(ctx, migrations.FS))
	_, err = pool.Exec(ctx, `ALTER TABLE vision_observations DROP CONSTRAINT vision_observations_attempts_check`)
	require.NoError(t, err)
	err = pool.VerifyMigrations(ctx, migrations.FS)
	require.Error(t, err)
	require.False(t, errors.Is(err, pg.ErrVisionObservationMissing))
}
