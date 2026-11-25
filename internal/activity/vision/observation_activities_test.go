// Observation activity tests exercise real Temporal origins with fake media, inference and durable ownership.
package vision

import (
	"context"
	"crypto/md5" //nolint:gosec // Test fixture identity mirrors the existing raw-file contract.
	"encoding/hex"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/testsuite"

	"github.com/vedantadhobley/found-footy/internal/config"
	discoverycontract "github.com/vedantadhobley/found-footy/internal/contract/discovery"
	dvision "github.com/vedantadhobley/found-footy/internal/domain/vision"
	"github.com/vedantadhobley/found-footy/internal/infra/llm"
	"github.com/vedantadhobley/found-footy/internal/infra/pg"
)

// observationModelCounter reuses the existing model fake while proving hits never dispatch another request.
type observationModelCounter struct {
	model    *fakeLLM
	calls    int
	deadline time.Time
}

// Chat counts the physical fake model requests, not event interpretations.
func (m *observationModelCounter) Chat(ctx context.Context, request llm.ChatRequest) (*llm.ChatResponse, error) {
	m.calls++
	m.deadline, _ = ctx.Deadline()
	return m.model.Chat(ctx, request)
}

// fakeObservationStore isolates activity behavior from the independently tested PostgreSQL transaction layer.
type fakeObservationStore struct {
	binding                              dvision.ObservationBinding
	result                               *dvision.ObservationResult
	owner                                uuid.UUID
	acquire                              func(pg.AcquireVisionObservationInput) (pg.VisionObservationSnapshot, error)
	read                                 func(string, uuid.UUID) (pg.VisionObservationSnapshot, error)
	acquires, reads, completes, failures int
	stage, class                         string
	retryable                            bool
	retryAfter                           time.Duration
	completeErr                          error
	requestTimeout                       time.Duration
}

// AcquireVisionObservation either owns one generation or returns its already committed generic result.
func (s *fakeObservationStore) AcquireVisionObservation(_ context.Context, in pg.AcquireVisionObservationInput) (pg.VisionObservationSnapshot, error) {
	s.acquires++
	if s.acquire != nil {
		return s.acquire(in)
	}
	s.binding = in.Binding
	if s.result != nil {
		s.binding.ObservationID = s.result.ID
		return pg.VisionObservationSnapshot{State: pg.VisionObservationReady, Binding: s.binding, Result: s.result}, nil
	}
	if s.binding.ObservationID == uuid.Nil {
		s.binding.ObservationID = uuid.New()
	}
	s.owner = in.OwnerToken
	timeout := in.Binding.Policy.RequestTimeout
	if s.requestTimeout > 0 {
		timeout = s.requestTimeout
	}
	return pg.VisionObservationSnapshot{State: pg.VisionObservationPending, Binding: s.binding,
		Acquired: true, Attempts: 1, RequestTimeout: timeout, LeaseUntil: time.Now().Add(timeout + 15*time.Second)}, nil
}

// ReadVisionObservation supplies no media or inference path during a durable join.
func (s *fakeObservationStore) ReadVisionObservation(_ context.Context, key string, id uuid.UUID) (pg.VisionObservationSnapshot, error) {
	s.reads++
	if s.read != nil {
		return s.read(key, id)
	}
	return pg.VisionObservationSnapshot{State: pg.VisionObservationReady, Binding: s.binding, Result: s.result}, nil
}

// CompleteVisionObservation retains the real call before its activity result is delivered.
func (s *fakeObservationStore) CompleteVisionObservation(_ context.Context, id, owner uuid.UUID, result dvision.ObservationResult) (pg.VisionObservationSnapshot, error) {
	s.completes++
	if id != s.binding.ObservationID || owner != s.owner {
		return pg.VisionObservationSnapshot{}, pg.ErrVisionObservationConflict
	}
	s.result = &result
	if s.completeErr != nil {
		return pg.VisionObservationSnapshot{}, s.completeErr
	}
	return pg.VisionObservationSnapshot{State: pg.VisionObservationReady, Binding: s.binding, Result: s.result}, nil
}

// FailVisionObservation records classification and defers retries without pretending a model failure is content evidence.
func (s *fakeObservationStore) FailVisionObservation(_ context.Context, _, _ uuid.UUID, stage, class string, retryable bool, retryAfter time.Duration) (pg.VisionObservationSnapshot, error) {
	s.failures++
	s.stage, s.class, s.retryable, s.retryAfter = stage, class, retryable, retryAfter
	if !retryable {
		return pg.VisionObservationSnapshot{State: pg.VisionObservationFailed, Binding: s.binding,
			FailureStage: stage, FailureClass: class}, nil
	}
	return pg.VisionObservationSnapshot{State: pg.VisionObservationPending, Binding: s.binding,
		NotBefore: time.Now().Add(max(retryAfter, s.binding.Policy.RetryInitial))}, nil
}

// completeObservationResponse supplies explicit unknown fields required by the reusable wire decoder.
func completeObservationResponse(soccer bool, clock any) string {
	frames := make([]map[string]any, 3)
	for i := range frames {
		frames[i] = map[string]any{"soccer": soccer, "screen": false, "clock": clock,
			"period_label": nil, "added": nil, "stoppage_clock": nil}
	}
	return framesJSON(frames...)
}

// observationActivityFixture retains the existing fake file and makes its raw identity independently checkable.
func observationActivityFixture(t *testing.T, response string) (*Activities, *fakeFFmpeg, *fakeLLM, *observationModelCounter, *fakeObservationStore, ObserveClipInput) {
	t.Helper()
	a, ff, model := newActivities(t, response, nil)
	model.model = "gemma-4-12b"
	model.info = llm.ResponseInfo{RequestID: "req_observation_original"}
	counter := &observationModelCounter{model: model}
	a.LLM = counter
	store := &fakeObservationStore{}
	a.Observations = store
	policy, err := NewObservationPolicy(config.VisionReuseConfig{Enabled: true, ModelRevision: "qualified-runtime-test"}, a.Cfg,
		config.LLMConfig{Endpoint: "http://control-joi.luv", APIVersionPath: "/v1", RequestTimeout: time.Minute}, model.model)
	require.NoError(t, err)
	a.ObservationRuntime = ObservationRuntime{Namespace: policy.Namespace, Model: policy.Model, ModelRevision: policy.ModelRevision}
	digest := md5.Sum([]byte("fake mp4 bytes")) //nolint:gosec // Fixture identity, not security.
	rawMD5 := hex.EncodeToString(digest[:])
	eventID := uuid.New()
	clip := dvision.ObservationClip{MD5: rawMD5, MediaFingerprint: "media-v1:" + strings.Repeat("a", 64),
		StagingKey: "staging/1/event/clip.mp4", HashVersion: "dhash-v2-gray640@0.1s", FrameHashes: []uint64{1, 2, 4},
		Width: 1280, Height: 720, DurationMS: int(ff.dur * 1000), SizeBytes: int64(len("fake mp4 bytes"))}
	in := ObserveClipInput{
		Validate: ValidateClipInput{EventID: eventID, FixtureID: 1, StagingKey: clip.StagingKey,
			APIElapsed: 23, MD5: rawMD5, CaptureEvidence: true},
		Evidence: discoverycontract.CandidateEvidence{EventID: eventID, FixtureID: 1, SearchAttempt: 1,
			Query: "unchanged query", TweetURL: "https://x.com/i/status/2124580610182389773"},
		WorkflowID: "event-" + eventID.String(), Policy: *policy, Clip: clip,
	}
	return a, ff, model, counter, store, in
}

// runObservationActivity provides genuine SDK activity identity without model or Temporal server access.
func runObservationActivity(t *testing.T, a *Activities, name string, in ObserveClipInput) (ObserveClipOutput, error) {
	t.Helper()
	var suite testsuite.WorkflowTestSuite
	env := suite.NewTestActivityEnvironment()
	env.RegisterActivity(a)
	value, err := env.ExecuteActivity(name, in)
	if err != nil {
		return ObserveClipOutput{}, err
	}
	var out ObserveClipOutput
	err = value.Get(&out)
	return out, err
}

// TestObserveClipFreshCallRetainsRequestAndProvenance proves the new lane does not change actual model inputs.
func TestObserveClipFreshCallRetainsRequestAndProvenance(t *testing.T) {
	a, ff, model, calls, store, in := observationActivityFixture(t, completeObservationResponse(true, "22:10"))
	out, err := runObservationActivity(t, a, "ObserveClip", in)
	require.NoError(t, err)
	require.Equal(t, 1, calls.calls)
	require.Equal(t, 1, store.completes)
	require.Zero(t, store.failures)
	require.NotNil(t, out.Validation)
	require.Equal(t, "verified", out.Validation.Outcome)
	require.NoError(t, out.Validation.Evidence.Validate())
	require.Equal(t, 2, out.Validation.Evidence.Version)
	require.False(t, out.Validation.Observation.Reused)
	require.NotEmpty(t, store.result.Origin.WorkflowID)
	require.NotEmpty(t, store.result.Origin.RunID)
	require.Positive(t, store.result.Origin.Attempt)
	require.Equal(t, model.info.RequestID, store.result.RequestID)
	require.Equal(t, in.Policy.Model, model.lastReq.Model)
	legacy := a.modelRequest(model.lastReq.Messages[0].Images)
	legacy.Model = in.Policy.Model
	require.Equal(t, legacy, model.lastReq)
	require.Equal(t, []float64{ff.dur * 0.25, ff.dur * 0.5, ff.dur * 0.75}, ff.positions)
}

// TestObserveClipReadyHitReevaluatesAnotherEvent shares visual facts but never another event's clock verdict.
func TestObserveClipReadyHitReevaluatesAnotherEvent(t *testing.T) {
	a, ff, model, calls, store, in := observationActivityFixture(t, completeObservationResponse(true, "22:10"))
	first, err := runObservationActivity(t, a, "ObserveClip", in)
	require.NoError(t, err)
	require.Equal(t, "verified", first.Validation.Outcome)
	in.Validate.EventID = uuid.New()
	in.Evidence.EventID = in.Validate.EventID
	in.Evidence.TweetURL = "https://x.com/i/status/2124580610182389774"
	in.WorkflowID = "event-" + in.Validate.EventID.String()
	in.Validate.APIElapsed = 64
	model.err = errors.New("cache hit must not call the model")
	second, err := runObservationActivity(t, a, "ObserveClip", in)
	require.NoError(t, err)
	require.Equal(t, "rejected", second.Validation.Outcome)
	require.Nil(t, second.Validation.Evidence)
	require.True(t, second.Validation.Observation.Reused)
	require.Equal(t, first.Validation.Frames, second.Validation.Frames)
	require.Equal(t, store.result.ID, second.Validation.Observation.Observation.ID)
	require.Nil(t, second.Validation.ModelResponse, "a hit cannot invent another current model call")
	require.Equal(t, 1, calls.calls)
	require.Equal(t, 1, store.completes)
	require.Len(t, ff.positions, 6, "first slice intentionally still prepares each caller's exact images")
}

// TestObserveClipRejectedContentStillCommitsGenericEvidence keeps deterministic rejection reusable without an accepted asset.
func TestObserveClipRejectedContentStillCommitsGenericEvidence(t *testing.T) {
	a, _, _, calls, store, in := observationActivityFixture(t, completeObservationResponse(false, nil))
	out, err := runObservationActivity(t, a, "ObserveClip", in)
	require.NoError(t, err)
	require.Equal(t, "rejected", out.Validation.Outcome)
	require.Nil(t, out.Validation.Evidence)
	require.NotNil(t, out.Validation.Observation)
	require.NoError(t, store.result.Validate())
	require.Equal(t, 1, store.completes)
	require.Equal(t, 1, calls.calls)
}

// TestObserveClipLostCompletionDoesNotRepeatInference recovers a committed response after its acknowledgement was lost.
func TestObserveClipLostCompletionDoesNotRepeatInference(t *testing.T) {
	a, _, model, calls, store, in := observationActivityFixture(t, completeObservationResponse(true, "22:10"))
	store.completeErr = errors.New("completion acknowledgement lost")
	_, err := runObservationActivity(t, a, "ObserveClip", in)
	require.Error(t, err)
	require.NotNil(t, store.result)
	original := *store.result
	store.completeErr = nil
	model.err = errors.New("must recover the committed observation")
	out, err := runObservationActivity(t, a, "ObserveClip", in)
	require.NoError(t, err)
	require.Equal(t, "verified", out.Validation.Outcome)
	require.True(t, out.Validation.Observation.Reused)
	require.Equal(t, original, out.Validation.Observation.Observation)
	require.Nil(t, out.Validation.ModelResponse)
	require.Equal(t, 1, calls.calls)
	require.Equal(t, 1, store.completes)
}

// TestObservationTerminalFailureKeepsOnlyRealOwnerCorrelation preserves the real failed call without inventing one for a joiner.
func TestObservationTerminalFailureKeepsOnlyRealOwnerCorrelation(t *testing.T) {
	a, _, model, _, store, in := observationActivityFixture(t, `{}`)
	_, err := runObservationActivity(t, a, "ObserveClip", in)
	var application *temporal.ApplicationError
	require.ErrorAs(t, err, &application)
	var detail FailureDetail
	require.NoError(t, application.Details(&detail))
	require.Equal(t, &model.info, detail.ModelResponse)
	store.binding.ObservationID = uuid.New()
	// A failed shared result has no successful observation or current request.
	_, err = a.resolveObservation(context.Background(), store.binding, pg.VisionObservationSnapshot{
		State: pg.VisionObservationFailed, FailureStage: string(FailureParse), FailureClass: string(FailureInvalidJSON),
	}, nil, true)
	require.ErrorAs(t, err, &application)
	detail = FailureDetail{}
	require.NoError(t, application.Details(&detail))
	require.Nil(t, detail.ModelResponse)
}

// TestObserveClipPendingAndProtectedJoinsReleaseExecution returns durable wait instructions instead of sleeping or inferring.
func TestObserveClipPendingAndProtectedJoinsReleaseExecution(t *testing.T) {
	for _, protected := range []bool{false, true} {
		t.Run(map[bool]string{false: "live owner", true: "protected expired generation"}[protected], func(t *testing.T) {
			a, _, _, calls, store, in := observationActivityFixture(t, completeObservationResponse(true, "22:10"))
			store.acquire = func(request pg.AcquireVisionObservationInput) (pg.VisionObservationSnapshot, error) {
				binding := request.Binding
				if !protected {
					binding.ObservationID = uuid.New()
				}
				return pg.VisionObservationSnapshot{State: pg.VisionObservationPending, Binding: binding,
					ProtectedGeneration: protected, NotBefore: time.Now().Add(30 * time.Second), LeaseUntil: time.Now().Add(time.Minute)}, nil
			}
			out, err := runObservationActivity(t, a, "ObserveClip", in)
			if protected {
				var application *temporal.ApplicationError
				require.ErrorAs(t, err, &application)
				require.True(t, application.NonRetryable())
				var detail FailureDetail
				require.NoError(t, application.Details(&detail))
				require.Equal(t, FailureObservation, detail.Stage)
				require.Equal(t, FailureGenerationProtected, detail.Class)
				require.Zero(t, calls.calls)
				return
			}
			require.NoError(t, err)
			require.Nil(t, out.Validation)
			require.NotNil(t, out.Binding)
			require.True(t, out.NotBefore.After(time.Now()))
			require.Equal(t, protected, out.Retry)
			require.Zero(t, calls.calls)
			require.Zero(t, store.completes)
		})
	}
}

// TestObservationRuntimeChangesRefuseNewInferenceButPermitReadyReads prevents new gateway deployments from impersonating old revisions.
func TestObservationRuntimeChangesRefuseNewInferenceButPermitReadyReads(t *testing.T) {
	for _, field := range []string{"namespace", "model", "revision", "missing revision"} {
		t.Run(field, func(t *testing.T) {
			a, _, _, calls, store, in := observationActivityFixture(t, completeObservationResponse(true, "22:10"))
			switch field {
			case "namespace":
				a.ObservationRuntime.Namespace += "/changed"
			case "model":
				a.ObservationRuntime.Model = "another-model"
			case "revision":
				a.ObservationRuntime.ModelRevision = "another-revision"
			case "missing revision":
				a.ObservationRuntime.ModelRevision = ""
			}
			_, err := runObservationActivity(t, a, "ObserveClip", in)
			require.Error(t, err)
			require.Zero(t, calls.calls)
			require.Equal(t, 1, store.failures)
			require.False(t, store.retryable)
		})
	}
	a, _, _, calls, store, in := observationActivityFixture(t, completeObservationResponse(true, "22:10"))
	_, err := runObservationActivity(t, a, "ObserveClip", in)
	require.NoError(t, err)
	a.ObservationRuntime = ObservationRuntime{}
	in.Binding = &store.binding
	out, err := runObservationActivity(t, a, "ReadClipObservation", in)
	require.NoError(t, err)
	require.Equal(t, "verified", out.Validation.Outcome)
	require.Equal(t, 1, calls.calls)
}

// TestObservationTakeoverCannotOutliveSharedLease uses the first owner's runtime limit, not a longer later-caller policy.
func TestObservationTakeoverCannotOutliveSharedLease(t *testing.T) {
	a, _, _, calls, store, in := observationActivityFixture(t, completeObservationResponse(true, "22:10"))
	store.requestTimeout = 15 * time.Second
	started := time.Now()
	_, err := runObservationActivity(t, a, "ObserveClip", in)
	require.NoError(t, err)
	require.True(t, calls.deadline.Before(started.Add(16*time.Second)))
	require.True(t, calls.deadline.After(started.Add(14*time.Second)))
}

// TestReadMissingGenerationCannotRefundAttempts settles broken bindings without inference or unbounded retries.
func TestReadMissingGenerationCannotRefundAttempts(t *testing.T) {
	a, _, _, calls, store, in := observationActivityFixture(t, completeObservationResponse(true, "22:10"))
	_, err := runObservationActivity(t, a, "ObserveClip", in)
	require.NoError(t, err)
	in.Binding = &store.binding
	store.read = func(string, uuid.UUID) (pg.VisionObservationSnapshot, error) {
		return pg.VisionObservationSnapshot{}, pg.ErrVisionObservationMissing
	}
	_, err = runObservationActivity(t, a, "ReadClipObservation", in)
	var application *temporal.ApplicationError
	require.ErrorAs(t, err, &application)
	require.True(t, application.NonRetryable())
	var detail FailureDetail
	require.NoError(t, application.Details(&detail))
	require.Equal(t, FailureObservation, detail.Stage)
	require.Equal(t, FailureInputCorrupted, detail.Class)
	require.True(t, detail.Valid())
	require.Equal(t, 1, calls.calls)
}

// TestReadClipObservationDoesNotPrepareOrInfer confirms a ready read works with every expensive dependency disabled.
func TestReadClipObservationDoesNotPrepareOrInfer(t *testing.T) {
	a, ff, model, calls, store, in := observationActivityFixture(t, completeObservationResponse(true, "22:10"))
	_, err := runObservationActivity(t, a, "ObserveClip", in)
	require.NoError(t, err)
	in.Binding = &store.binding
	a.S3 = fakeS3{err: errors.New("read must not fetch")}
	ff.probeErr, ff.extractErr = errors.New("read must not probe"), errors.New("read must not extract")
	model.err = errors.New("read must not infer")
	out, err := runObservationActivity(t, a, "ReadClipObservation", in)
	require.NoError(t, err)
	require.Equal(t, "verified", out.Validation.Outcome)
	require.True(t, out.Validation.Observation.Reused)
	require.NoError(t, out.Validation.Evidence.Validate())
	require.Equal(t, 1, calls.calls)
	require.Equal(t, 1, store.reads)
	require.Len(t, ff.positions, 3)
}

// TestObserveClipModelFailuresStayInfrastructure retains retry guidance and refuses malformed or wrong-model ready evidence.
func TestObserveClipModelFailuresStayInfrastructure(t *testing.T) {
	for _, name := range []string{"retryable", "incomplete response", "wrong model"} {
		t.Run(name, func(t *testing.T) {
			a, _, model, calls, store, in := observationActivityFixture(t, completeObservationResponse(true, "22:10"))
			switch name {
			case "retryable":
				model.err = &llm.ResponseError{Info: llm.ResponseInfo{RequestID: "req_unavailable", RetryAfter: 7 * time.Second}, Err: llm.ErrUnavailable}
			case "incomplete response":
				model.resp = framesJSON(map[string]any{"soccer": true}, map[string]any{"soccer": true}, map[string]any{"soccer": true})
			case "wrong model":
				model.model = "wrong-served-model"
			}
			out, err := runObservationActivity(t, a, "ObserveClip", in)
			require.Equal(t, 1, calls.calls)
			require.Equal(t, 1, store.failures)
			require.Zero(t, store.completes)
			require.Nil(t, store.result)
			if name == "retryable" {
				require.NoError(t, err)
				require.Nil(t, out.Validation)
				require.True(t, out.Retry)
				require.True(t, store.retryable)
				require.Equal(t, 7*time.Second, store.retryAfter)
				require.Equal(t, string(FailureRequest), store.stage)
				require.Equal(t, string(FailureUnavailable), store.class)
				return
			}
			require.Error(t, err)
			var app *temporal.ApplicationError
			require.ErrorAs(t, err, &app)
			require.True(t, app.NonRetryable())
			require.False(t, store.retryable)
			require.Equal(t, string(FailureParse), store.stage)
			require.Equal(t, string(FailureInvalidJSON), store.class)
		})
	}
}

// TestObserveClipRefusesStagedIdentityMismatch prevents source bytes from inheriting another file's reuse key.
func TestObserveClipRefusesStagedIdentityMismatch(t *testing.T) {
	for _, name := range []string{"raw digest", "size"} {
		t.Run(name, func(t *testing.T) {
			a, ff, _, calls, store, in := observationActivityFixture(t, completeObservationResponse(true, "22:10"))
			if name == "raw digest" {
				in.Clip.MD5 = strings.Repeat("a", 32)
				in.Validate.MD5 = in.Clip.MD5
			} else {
				in.Clip.SizeBytes++
			}
			_, err := runObservationActivity(t, a, "ObserveClip", in)
			require.Error(t, err)
			require.Zero(t, calls.calls)
			require.Zero(t, store.acquires)
			require.Empty(t, ff.positions)
		})
	}
}
