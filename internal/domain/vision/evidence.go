// Accepted evaluation evidence outlives Temporal history without retaining images or prompts.
package vision

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"time"

	"github.com/google/uuid"
)

// EvaluatorVersion identifies the clock/content interpretation applied to raw
// observations. Bump it when Evaluate or its clock interpretation changes.
const EvaluatorVersion = "vision-evaluate-v5"

// MaxEvidenceBytes bounds one stored evaluation independently of model output.
const MaxEvidenceBytes = 16 * 1024

// MaxEvidenceV2Bytes permits self-contained original observation provenance without enlarging legacy evidence.
const MaxEvidenceV2Bytes = 64 * 1024

// EvaluationOrigin identifies the successful activity attempt, not every model
// call that may have been lost before Temporal acknowledged an activity result.
type EvaluationOrigin struct {
	WorkflowID string `json:"workflow_id"`
	RunID      string `json:"run_id"`
	ActivityID string `json:"activity_id"`
	Attempt    int32  `json:"attempt"`
}

// Evidence is the immutable result of one acknowledged accepted evaluation.
// Model may be empty when the server omitted its identity; never invent one.
// Its ID is an evaluation identity, not the asset identity or a selection key.
type Evidence struct {
	ID               uuid.UUID          `json:"id"`
	EventID          uuid.UUID          `json:"event_id"`
	FixtureID        int64              `json:"fixture_id"`
	MD5              string             `json:"md5"`
	Version          int                `json:"version"`
	EvaluatedAt      time.Time          `json:"evaluated_at"`
	Evaluator        string             `json:"evaluator"`
	Model            string             `json:"model"`
	PromptSHA256     string             `json:"prompt_sha256"`
	SchemaSHA256     string             `json:"schema_sha256"`
	Temperature      *float32           `json:"temperature,omitempty"`
	ReasoningEffort  string             `json:"reasoning_effort,omitempty"`
	Origin           EvaluationOrigin   `json:"origin"`
	Expected         Expected           `json:"expected"`
	ToleranceMinutes int                `json:"tolerance_minutes"`
	FramePositions   []float64          `json:"frame_positions_seconds"`
	FrameQuality     int                `json:"frame_quality"`
	Frames           []FrameObservation `json:"frames"`
	Evaluation       Evaluation         `json:"evaluation"`
	// Observation is present only for v2; Origin still describes this event's
	// evaluation activity while the observation retains the original real call.
	Observation *ObservationProvenance `json:"observation,omitempty"`
}

// Validate rejects incomplete or oversized acceptance evidence. It does not
// re-evaluate observations with today's policy or manufacture historical data.
func (e *Evidence) Validate() error {
	if e == nil || e.ID == uuid.Nil || (e.Version != 1 && e.Version != 2) || e.EvaluatedAt.IsZero() || e.Evaluator == "" {
		return fmt.Errorf("missing validation identity, version or evaluation time")
	}
	md5, err := hex.DecodeString(e.MD5)
	if e.EventID == uuid.Nil || e.FixtureID <= 0 || err != nil || len(md5) != 16 {
		return fmt.Errorf("invalid validation event or exact content identity")
	}
	if len(e.Frames) == 0 || len(e.Frames) > 3 || len(e.FramePositions) != 3 ||
		e.Evaluation.FrameCount != len(e.Frames) || e.ToleranceMinutes < 0 || e.Expected.Extra < 0 {
		return fmt.Errorf("invalid validation sampling or clock context")
	}
	for i, position := range e.FramePositions {
		if math.IsNaN(position) || math.IsInf(position, 0) || position < 0 || i > 0 && position <= e.FramePositions[i-1] {
			return fmt.Errorf("invalid validation sample positions")
		}
	}
	if e.Evaluation.Outcome != OutcomeVerified && e.Evaluation.Outcome != OutcomeUnverified ||
		(e.Evaluation.Outcome == OutcomeVerified) != (e.Evaluation.MatchedMinute != nil) {
		return fmt.Errorf("validation evidence must describe its own accepted verdict")
	}
	for _, digest := range []string{e.PromptSHA256, e.SchemaSHA256} {
		decoded, err := hex.DecodeString(digest)
		if err != nil || len(decoded) != 32 {
			return fmt.Errorf("invalid validation contract digest")
		}
	}
	if e.Temperature != nil {
		value := float64(*e.Temperature)
		if math.IsNaN(value) || math.IsInf(value, 0) || value < 0 || value > 2 {
			return fmt.Errorf("invalid validation temperature")
		}
	}
	switch e.ReasoningEffort {
	case "", "none", "low", "medium", "high":
	default:
		return fmt.Errorf("invalid validation reasoning effort")
	}
	limit := MaxEvidenceBytes
	if e.Version == 2 {
		if err := e.validateObservation(); err != nil {
			return err
		}
		limit = MaxEvidenceV2Bytes
	}
	data, err := json.Marshal(e)
	if err != nil || len(data) > limit {
		return fmt.Errorf("validation evidence is not bounded JSON")
	}
	return nil
}

// validateObservation binds v2 event evidence to original observations without re-evaluating old verdicts.
func (e *Evidence) validateObservation() error {
	if e.Observation == nil {
		return fmt.Errorf("v2 validation lacks observation provenance")
	}
	if err := e.Observation.Validate(); err != nil {
		return err
	}
	observation := e.Observation.Observation
	contract := observation.Manifest.Contract
	if !validObservationOrigin(e.Origin) || !reflect.DeepEqual(e.Frames, observation.Frames) ||
		e.Model != observation.Model || e.PromptSHA256 != contract.PromptSHA256 || e.SchemaSHA256 != contract.SchemaSHA256 ||
		!reflect.DeepEqual(e.Temperature, contract.Temperature) || e.ReasoningEffort != contract.ReasoningEffort || e.FrameQuality != contract.FrameQuality {
		return fmt.Errorf("v2 validation differs from its original observation")
	}
	if !e.Observation.Reused && e.Origin != observation.Origin {
		return fmt.Errorf("fresh observation provenance differs from its actual inference attempt")
	}
	return nil
}
