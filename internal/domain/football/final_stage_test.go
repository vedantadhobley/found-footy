// Final-stage tests keep explicit result meaning independent from optional clock precision and old delivery hashes.
package football

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestFinalStageRequiresExplicitFinishedMeaning validates enum ownership
// without inferring a final stage from a known last clock period.
func TestFinalStageRequiresExplicitFinishedMeaning(t *testing.T) {
	for _, stage := range []FinalStage{FinalStageUnknown, FinalStageRegulation, FinalStageExtraTime, FinalStagePenalties} {
		m := testObservation().Match
		m.Phase, m.FinalStage = PhaseFinished, stage
		m.Clock = Clock{}
		if err := m.Validate(); err != nil {
			t.Fatalf("finished stage %s: %v", stage, err)
		}
	}
	for _, phase := range []Phase{PhaseUnknown, PhaseScheduled, PhasePlaying, PhaseInterval, PhaseShootout, PhaseCancelled} {
		m := testObservation().Match
		m.Phase, m.FinalStage = phase, FinalStagePenalties
		if m.Validate() == nil {
			t.Fatalf("final stage accepted outside finished phase: %s", phase)
		}
	}
	m := testObservation().Match
	m.Phase, m.FinalStage = PhaseFinished, "unknown-final"
	if m.Validate() == nil {
		t.Fatal("unknown final-stage enum accepted")
	}
}

// TestUnknownFinalStagePreservesOldJSONShape leaves the new field absent when
// old serialized deliveries contained no explicit final-stage evidence.
func TestUnknownFinalStagePreservesOldJSONShape(t *testing.T) {
	m := testObservation().Match
	raw, err := json.Marshal(m)
	if err != nil || strings.Contains(string(raw), `"final_stage"`) {
		t.Fatalf("unknown stage changed old serialization: %s, %v", raw, err)
	}
	m.Phase, m.FinalStage = PhaseFinished, FinalStageExtraTime
	raw, err = json.Marshal(m)
	if err != nil || !strings.Contains(string(raw), `"final_stage":"extra_time"`) {
		t.Fatalf("explicit final-stage evidence missing: %s, %v", raw, err)
	}
}
