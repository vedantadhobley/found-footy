// Evidence tests keep capture bounded and distinguish missing history from an accepted verdict.
package vision

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// testEvidence builds an actual evaluator result instead of inventing a clock snapshot.
func testEvidence() *Evidence {
	clock := "22:10"
	frames := []FrameObservation{{Soccer: true, Clock: &clock}, {Soccer: true}, {Soccer: true}}
	expected := Expected{Elapsed: 23}
	return &Evidence{ID: uuid.New(), EventID: uuid.New(), FixtureID: 1, MD5: strings.Repeat("ab", 16),
		Version: 1, EvaluatedAt: time.Now().UTC(), Evaluator: EvaluatorVersion,
		PromptSHA256: strings.Repeat("a", 64), SchemaSHA256: strings.Repeat("b", 64),
		Expected: expected, ToleranceMinutes: 1, FramePositions: []float64{2, 4, 6}, FrameQuality: 3,
		Frames: frames, Evaluation: Evaluate(frames, expected, 1)}
}

// TestOldAcceptedEvidenceIsNotReinterpreted keeps historical v1 acceptance immutable.
func TestOldAcceptedEvidenceIsNotReinterpreted(t *testing.T) {
	e := testEvidence()
	e.Evaluator = "vision-evaluate-v1"
	e.Expected = Expected{Elapsed: 90, Extra: 4}
	e.Frames = rep(frame(true, false, "90:37", "+4", ""), 3)
	minute := 90
	e.Evaluation = Evaluation{Outcome: OutcomeVerified, MatchedMinute: &minute, FrameCount: 3,
		Reason: "frozen-boundary stoppage, period match (minute unpinned)"}
	if current := Evaluate(e.Frames, e.Expected, 1); current.Outcome != OutcomeRejected {
		t.Fatalf("control=%+v", current)
	}
	if err := e.Validate(); err != nil {
		t.Fatalf("historical proof reinterpreted: %v", err)
	}
}

// TestEvidenceValidation guards required evidence while allowing an honestly unknown model ID.
func TestEvidenceValidation(t *testing.T) {
	if err := testEvidence().Validate(); err != nil {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func(*Evidence){
		"identity": func(e *Evidence) { e.ID = uuid.Nil },
		"scope":    func(e *Evidence) { e.EventID = uuid.Nil },
		"bytes":    func(e *Evidence) { e.MD5 = "bad" },
		"version":  func(e *Evidence) { e.Version = 9 },
		"clock":    func(e *Evidence) { e.Evaluation.MatchedMinute = nil },
		"reject":   func(e *Evidence) { e.Evaluation.Outcome = OutcomeRejected },
		"samples":  func(e *Evidence) { e.FramePositions[1] = -1 },
		"frames":   func(e *Evidence) { e.Frames = nil },
		"digest":   func(e *Evidence) { e.PromptSHA256 = "unknown" },
		"temperature": func(e *Evidence) {
			value := float32(3)
			e.Temperature = &value
		},
		"reasoning": func(e *Evidence) { e.ReasoningEffort = "invented" },
		"oversize":  func(e *Evidence) { e.Model = strings.Repeat("x", MaxEvidenceBytes) },
	} {
		t.Run(name, func(t *testing.T) {
			e := testEvidence()
			mutate(e)
			if err := e.Validate(); err == nil {
				t.Fatal("invalid evidence accepted")
			}
		})
	}
	var missing *Evidence
	if err := missing.Validate(); err == nil {
		t.Fatal("missing evidence accepted")
	}
}

// TestV2RelativeAcceptanceRemainsHistorical prevents new policy from rewriting
// an older accepted proof when an exact-byte follower loads it.
func TestV2RelativeAcceptanceRemainsHistorical(t *testing.T) {
	e := testEvidence()
	e.Evaluator = "vision-evaluate-v2"
	e.Expected = Expected{Elapsed: 89}
	e.Frames = rep(frame(true, false, "44:51", "", ""), 3)
	e.Evaluation = Evaluation{Outcome: OutcomeUnverified, FrameCount: 3,
		Reason: "clock interpretation ambiguous — kept, not clock-verified"}
	if current := Evaluate(e.Frames, e.Expected, 1); current.Outcome != OutcomeRejected {
		t.Fatalf("control=%+v", current)
	}
	if err := e.Validate(); err != nil {
		t.Fatalf("historical proof reinterpreted: %v", err)
	}
}

// TestV3StoppageAcceptanceRemainsHistorical keeps old unverified proof unchanged.
func TestV3StoppageAcceptanceRemainsHistorical(t *testing.T) {
	e := testEvidence()
	e.Evaluator = "vision-evaluate-v3"
	e.Expected = Expected{Elapsed: 90, Extra: 6}
	e.Frames = rep(frame(true, false, "95:15", "+5", ""), 3)
	e.Evaluation = Evaluation{Outcome: OutcomeUnverified, FrameCount: 3,
		Reason: "clock interpretation ambiguous — kept, not clock-verified"}
	if current := Evaluate(e.Frames, e.Expected, 1); current.Outcome != OutcomeVerified {
		t.Fatalf("control=%+v", current)
	}
	if err := e.Validate(); err != nil || e.Evaluation.Outcome != OutcomeUnverified || e.Evaluator != "vision-evaluate-v3" {
		t.Fatalf("historical proof changed: %+v, %v", e, err)
	}
}

// testObservationEvidence binds this event's accepted evaluation to one successful generic call.
func testObservationEvidence(t *testing.T) *Evidence {
	t.Helper()
	observation := testObservationResult(t)
	contract := observation.Manifest.Contract
	evidence := testEvidence()
	evidence.Version = 2
	evidence.Model = observation.Model
	evidence.PromptSHA256, evidence.SchemaSHA256 = contract.PromptSHA256, contract.SchemaSHA256
	evidence.Temperature, evidence.ReasoningEffort = contract.Temperature, contract.ReasoningEffort
	evidence.Frames, evidence.Origin = observation.Frames, observation.Origin
	evidence.Evaluation = Evaluate(evidence.Frames, evidence.Expected, evidence.ToleranceMinutes)
	evidence.Observation = &ObservationProvenance{Observation: observation}
	return evidence
}

// TestEvidenceV2RetainsRealCallAndIndependentEvaluation preserves original inference provenance on reuse.
func TestEvidenceV2RetainsRealCallAndIndependentEvaluation(t *testing.T) {
	fresh := testObservationEvidence(t)
	require.NoError(t, fresh.Validate())
	reused := *fresh
	reused.ID, reused.EventID = uuid.New(), uuid.New()
	reused.Origin = EvaluationOrigin{WorkflowID: "event-another", RunID: "another-run", ActivityID: "read-1", Attempt: 1}
	reused.Observation = &ObservationProvenance{Observation: fresh.Observation.Observation, Reused: true}
	require.NoError(t, reused.Validate())
	require.Equal(t, fresh.Observation.Observation.RequestID, reused.Observation.Observation.RequestID)
	require.NotEqual(t, reused.Origin, reused.Observation.Observation.Origin)
	// Validation checks retained provenance, not today's clock interpretation.
	reused.Expected = Expected{Elapsed: 90, Extra: 4}
	reused.Evaluator = "historical-evaluator"
	require.Equal(t, OutcomeRejected, Evaluate(reused.Frames, reused.Expected, reused.ToleranceMinutes).Outcome)
	require.NoError(t, reused.Validate())
}

// TestEvidenceV2RejectsMisattributedReuse protects each accepted asset's own observations and request contract.
func TestEvidenceV2RejectsMisattributedReuse(t *testing.T) {
	for name, mutate := range map[string]func(*Evidence){
		"missing observation":          func(e *Evidence) { e.Observation = nil },
		"another prompt":               func(e *Evidence) { e.PromptSHA256 = strings.Repeat("c", 64) },
		"another schema":               func(e *Evidence) { e.SchemaSHA256 = strings.Repeat("d", 64) },
		"another model":                func(e *Evidence) { e.Model = "different-model" },
		"another frame":                func(e *Evidence) { e.Frames = rep(frame(true, false, "30:00", "", ""), 3) },
		"another quality":              func(e *Evidence) { e.FrameQuality++ },
		"another temperature":          func(e *Evidence) { temperature := float32(1); e.Temperature = &temperature },
		"another origin without reuse": func(e *Evidence) { e.Origin.ActivityID = "other-activity" },
	} {
		t.Run(name, func(t *testing.T) {
			evidence := testObservationEvidence(t)
			mutate(evidence)
			require.Error(t, evidence.Validate())
		})
	}
}

// TestEvidenceVersionBoundsRemainSeparate keeps legacy acceptance limits unchanged.
func TestEvidenceVersionBoundsRemainSeparate(t *testing.T) {
	legacy := testEvidence()
	legacy.Evaluation.Reason = strings.Repeat("x", MaxEvidenceBytes)
	require.Error(t, legacy.Validate())
	current := testObservationEvidence(t)
	current.Evaluation.Reason = strings.Repeat("x", MaxEvidenceBytes)
	require.NoError(t, current.Validate())
	current.Evaluation.Reason = strings.Repeat("x", MaxEvidenceV2Bytes)
	require.Error(t, current.Validate())
}
