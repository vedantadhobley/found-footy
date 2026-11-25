// Observation identity tests prevent sampled coincidence or policy drift from authorizing model reuse.
package vision

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// testObservationPolicy builds the effective current request without depending on the LLM adapter.
func testObservationPolicy() ObservationPolicy {
	temperature := float32(0)
	return ObservationPolicy{
		Version: ObservationVersion, Enabled: true, Namespace: "http://control-joi.luv/v1",
		Model: "gemma-4-12b", ModelRevision: "qualified-test-runtime-v1", Prompt: DefaultPrompt,
		Schema: string(ResponseSchema), SchemaName: "frame_validation", SchemaStrict: true,
		Temperature: &temperature, ReasoningEffort: "none", SamplerVersion: ObservationSamplerVersion,
		DecoderVersion: ObservationDecoderVersion, FrameFractions: []float64{0.25, 0.5, 0.75}, FrameQuality: 3,
		Evaluator: EvaluatorVersion, ToleranceMinutes: 1, RequestTimeout: time.Minute,
		ReuseTTL: 4 * time.Hour, LeaseDuration: 75 * time.Second, RetryInitial: 2 * time.Second,
		PollInterval: 2 * time.Second, FailureCooldown: 30 * time.Second, MaxModelAttempts: 3,
	}
}

// testObservationManifest retains three image digests and the full versioned exact-media identity.
func testObservationManifest(t *testing.T) ObservationManifest {
	t.Helper()
	contract, err := testObservationPolicy().Contract()
	require.NoError(t, err)
	return ObservationManifest{Version: ObservationVersion, MediaIdentity: "encoded:media-v1:" + strings.Repeat("a", 64),
		Contract: contract, Images: []ObservationImage{
			{SHA256: strings.Repeat("1", 64), MIMEType: "image/jpeg"},
			{SHA256: strings.Repeat("2", 64), MIMEType: "image/jpeg"},
			{SHA256: strings.Repeat("3", 64), MIMEType: "image/jpeg"},
		}}
}

// testObservationBinding is a prepared caller receipt with its own clip hashes and event clock.
func testObservationBinding(t *testing.T) ObservationBinding {
	t.Helper()
	manifest := testObservationManifest(t)
	key, err := manifest.Key()
	require.NoError(t, err)
	return ObservationBinding{Version: ObservationVersion, EventID: uuid.New(), FixtureID: 1,
		TweetURL: "https://x.com/i/status/2124580610182389773", ObservationID: uuid.New(),
		Key: key, Policy: testObservationPolicy(), Manifest: manifest,
		Clip: ObservationClip{MD5: strings.Repeat("b", 32), MediaFingerprint: "media-v1:" + strings.Repeat("a", 64),
			StagingKey: "staging/1/event/tweet.mp4", HashVersion: "dhash-v2-gray640@0.1s", FrameHashes: []uint64{1, 2, 3},
			Width: 1920, Height: 1080, DurationMS: 8000, SizeBytes: 1_000_000},
		FramePositions: []float64{2, 4, 6}, Expected: Expected{Elapsed: 23},
	}
}

// testObservationResult records one real call without borrowing any event verdict.
func testObservationResult(t *testing.T) ObservationResult {
	t.Helper()
	binding := testObservationBinding(t)
	return ObservationResult{Version: ObservationVersion, ID: binding.ObservationID,
		Key: binding.Key, Manifest: binding.Manifest, Frames: rep(frame(true, false, "22:10", "", ""), 3),
		ObservedAt: time.Now().UTC(), Model: binding.Policy.Model,
		Origin:    EvaluationOrigin{WorkflowID: "event-original", RunID: "original-run", ActivityID: "vision-1", Attempt: 1},
		RequestID: "req_original"}
}

// TestObservationKeyRequiresExactMedia proves identical samples never join different full-media identities.
func TestObservationKeyRequiresExactMedia(t *testing.T) {
	base := testObservationManifest(t)
	key, err := base.Key()
	require.NoError(t, err)
	for name, identity := range map[string]string{
		"another encoded file": "encoded:media-v1:" + strings.Repeat("b", 64),
		"another version":      "encoded:media-v2:" + strings.Repeat("a", 64),
		"raw fallback":         "raw-md5:" + strings.Repeat("a", 32),
		"another raw fallback": "raw-md5:" + strings.Repeat("b", 32),
	} {
		t.Run(name, func(t *testing.T) {
			changed := testObservationManifest(t)
			changed.MediaIdentity = identity
			other, err := changed.Key()
			require.NoError(t, err)
			require.NotEqual(t, key, other)
		})
	}
	first, err := ObservationMediaIdentity(strings.Repeat("1", 32), "media-v1:"+strings.Repeat("a", 64))
	require.NoError(t, err)
	second, err := ObservationMediaIdentity(strings.Repeat("2", 32), "media-v1:"+strings.Repeat("a", 64))
	require.NoError(t, err)
	require.Equal(t, first, second, "metadata-only file differences retain their existing encoded-media identity")
	for _, invalid := range []string{"", "dhash:123", "encoded:media-v3:" + strings.Repeat("a", 64), "raw-md5:bad"} {
		changed := testObservationManifest(t)
		changed.MediaIdentity = invalid
		_, err := changed.Key()
		require.Error(t, err)
	}
	_, err = ObservationMediaIdentity(strings.Repeat("a", 32), "media-v3:"+strings.Repeat("a", 64))
	require.Error(t, err, "a malformed present identity cannot silently become raw fallback")
}

// TestObservationKeyPinsEveryEffectiveInput keeps contract, image ordering and explicit defaults distinct.
func TestObservationKeyPinsEveryEffectiveInput(t *testing.T) {
	key, err := testObservationManifest(t).Key()
	require.NoError(t, err)
	for name, mutate := range map[string]func(*ObservationManifest){
		"image bytes":         func(m *ObservationManifest) { m.Images[0].SHA256 = strings.Repeat("4", 64) },
		"image order":         func(m *ObservationManifest) { m.Images[0], m.Images[1] = m.Images[1], m.Images[0] },
		"gateway":             func(m *ObservationManifest) { m.Contract.Namespace = "http://another-gateway/v1" },
		"model":               func(m *ObservationManifest) { m.Contract.Model = "another-model" },
		"revision":            func(m *ObservationManifest) { m.Contract.ModelRevision = "qualified-v2" },
		"prompt":              func(m *ObservationManifest) { m.Contract.PromptSHA256 = strings.Repeat("9", 64) },
		"schema":              func(m *ObservationManifest) { m.Contract.SchemaSHA256 = strings.Repeat("8", 64) },
		"schema name":         func(m *ObservationManifest) { m.Contract.SchemaName = "another_schema" },
		"strictness":          func(m *ObservationManifest) { m.Contract.SchemaStrict = false },
		"temperature default": func(m *ObservationManifest) { m.Contract.Temperature = nil },
		"reasoning default":   func(m *ObservationManifest) { m.Contract.ReasoningEffort = "" },
		"token limit":         func(m *ObservationManifest) { limit := 100; m.Contract.MaxTokens = &limit },
		"stop limit":          func(m *ObservationManifest) { m.Contract.Stop = []string{"END"} },
		"sampler":             func(m *ObservationManifest) { m.Contract.SamplerVersion = "vision-samples-v2" },
		"decoder":             func(m *ObservationManifest) { m.Contract.DecoderVersion = "vision-observations-v2" },
		"quality":             func(m *ObservationManifest) { m.Contract.FrameQuality = 4 },
		"fractions":           func(m *ObservationManifest) { m.Contract.FrameFractions[0] = 0.2 },
	} {
		t.Run(name, func(t *testing.T) {
			changed := testObservationManifest(t)
			mutate(&changed)
			other, err := changed.Key()
			require.NoError(t, err)
			require.NotEqual(t, key, other)
		})
	}
	changed := testObservationPolicy()
	changed.ToleranceMinutes, changed.Evaluator = 0, "another-event-evaluator"
	contract, err := changed.Contract()
	require.NoError(t, err)
	manifest := testObservationManifest(t)
	manifest.Contract = contract
	other, err := manifest.Key()
	require.NoError(t, err)
	require.Equal(t, key, other, "event interpretation must not change generic model input identity")
}

// TestObservationPolicySurvivesJSONBNormalization preserves exact schema bytes as a scalar through durable round trips.
func TestObservationPolicySurvivesJSONBNormalization(t *testing.T) {
	policy := testObservationPolicy()
	require.NoError(t, policy.Validate())
	encoded, err := json.Marshal(policy)
	require.NoError(t, err)
	var normalized map[string]any
	require.NoError(t, json.Unmarshal(encoded, &normalized))
	encoded, err = json.Marshal(normalized)
	require.NoError(t, err)
	var restored ObservationPolicy
	require.NoError(t, json.Unmarshal(encoded, &restored))
	require.Equal(t, policy.Schema, restored.Schema, "the schema string preserves exact constrained-generation input")
	require.True(t, policy.Equal(restored))
	before, err := policy.Fingerprint()
	require.NoError(t, err)
	after, err := restored.Fingerprint()
	require.NoError(t, err)
	require.Equal(t, before, after)
	beforeContract, err := policy.Contract()
	require.NoError(t, err)
	afterContract, err := restored.Contract()
	require.NoError(t, err)
	require.Equal(t, beforeContract, afterContract)
	var schema any
	require.NoError(t, json.Unmarshal([]byte(policy.Schema), &schema))
	compacted, err := json.Marshal(schema)
	require.NoError(t, err)
	restored.Schema = string(compacted)
	require.NotEqual(t, policy.Schema, restored.Schema)
	require.False(t, policy.Equal(restored))
	changed, err := restored.Contract()
	require.NoError(t, err)
	require.NotEqual(t, beforeContract.SchemaSHA256, changed.SchemaSHA256, "schema order/format changes conservatively invalidate reuse")
}

// TestObservationValidationRejectsIncompleteContracts keeps disabled policy distinct from permission to dispatch.
func TestObservationValidationRejectsIncompleteContracts(t *testing.T) {
	disabled := ObservationPolicy{Version: ObservationVersion}
	require.NoError(t, disabled.Validate())
	_, err := disabled.Contract()
	require.Error(t, err)
	for name, mutate := range map[string]func(*ObservationPolicy){
		"revision":              func(p *ObservationPolicy) { p.ModelRevision = "" },
		"lease":                 func(p *ObservationPolicy) { p.LeaseDuration = p.RequestTimeout },
		"budget":                func(p *ObservationPolicy) { p.MaxModelAttempts = 4 },
		"ttl":                   func(p *ObservationPolicy) { p.ReuseTTL = 0 },
		"schema":                func(p *ObservationPolicy) { p.Schema = "null" },
		"namespace":             func(p *ObservationPolicy) { p.Namespace = "http://gateway /v1" },
		"namespace credentials": func(p *ObservationPolicy) { p.Namespace = "http://user:password@gateway/v1" },
		"namespace query":       func(p *ObservationPolicy) { p.Namespace = "http://gateway/v1?key=private" },
		"fractions":             func(p *ObservationPolicy) { p.FrameFractions[1] = math.NaN() },
	} {
		t.Run(name, func(t *testing.T) {
			policy := testObservationPolicy()
			mutate(&policy)
			require.Error(t, policy.Validate())
		})
	}
}

// TestObservationBindingRetainsCallerContext fences generation assignment and rejects drift on restoration.
func TestObservationBindingRetainsCallerContext(t *testing.T) {
	binding := testObservationBinding(t)
	require.NoError(t, binding.Validate())
	binding.ObservationID = uuid.Nil
	require.NoError(t, binding.ValidatePrepared())
	require.Error(t, binding.Validate())
	for name, mutate := range map[string]func(*ObservationBinding){
		"identity": func(b *ObservationBinding) { b.EventID = uuid.Nil },
		"key":      func(b *ObservationBinding) { b.Key = strings.Repeat("f", 64) },
		"media":    func(b *ObservationBinding) { b.Clip.MediaFingerprint = "" },
		"policy":   func(b *ObservationBinding) { b.Policy.Prompt = "different prompt" },
		"samples":  func(b *ObservationBinding) { b.FramePositions[2] = 9 },
		"staging":  func(b *ObservationBinding) { b.Clip.StagingKey = "staging/../other.mp4" },
		"locator":  func(b *ObservationBinding) { b.Clip.StagingKey = "https://cdn.example/signed?key=private" },
		"hashes":   func(b *ObservationBinding) { b.Clip.FrameHashes = nil },
	} {
		t.Run(name, func(t *testing.T) {
			binding := testObservationBinding(t)
			mutate(&binding)
			require.Error(t, binding.Validate())
		})
	}
}

// TestObservationResultsRemainGeneric allows each event to interpret the same successful model call differently.
func TestObservationResultsRemainGeneric(t *testing.T) {
	result := testObservationResult(t)
	require.NoError(t, result.Validate())
	require.Equal(t, OutcomeVerified, Evaluate(result.Frames, Expected{Elapsed: 23}, 1).Outcome)
	require.Equal(t, OutcomeRejected, Evaluate(result.Frames, Expected{Elapsed: 64}, 1).Outcome)
	for name, mutate := range map[string]func(*ObservationResult){
		"generation":      func(r *ObservationResult) { r.ID = uuid.Nil },
		"key":             func(r *ObservationResult) { r.Key = "bad" },
		"model":           func(r *ObservationResult) { r.Model = "different-served-model" },
		"origin":          func(r *ObservationResult) { r.Origin.Attempt = 0 },
		"request locator": func(r *ObservationResult) { r.RequestID = "https://private.example/signed" },
		"frames":          func(r *ObservationResult) { r.Frames = r.Frames[:2] },
		"legacy period":   func(r *ObservationResult) { period := PeriodFirstHalf; r.Frames[0].Period = &period },
	} {
		t.Run(name, func(t *testing.T) {
			result := testObservationResult(t)
			mutate(&result)
			require.Error(t, result.Validate())
		})
	}
	result.Model, result.RequestID = "", ""
	require.NoError(t, result.Validate(), "absent public correlation must stay honestly absent")
}
