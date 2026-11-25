// Every reuse runs a new event evaluation and retains the original model call as provenance.
package vision

import (
	"context"
	"time"

	"github.com/google/uuid"
	dvision "github.com/vedantadhobley/found-footy/internal/domain/vision"
	"github.com/vedantadhobley/found-footy/internal/infra/llm"
)

// evaluateObservation cannot reuse a verdict because expected clocks belong to individual events.
func evaluateObservation(ctx context.Context, binding dvision.ObservationBinding, result dvision.ObservationResult,
	response *llm.ResponseInfo, reused bool,
) (ObserveClipOutput, error) {
	evaluation := dvision.Evaluate(result.Frames, binding.Expected, binding.Policy.ToleranceMinutes)
	provenance := &dvision.ObservationProvenance{Observation: result, Reused: reused}
	out := ValidateClipOutput{
		Evaluator: binding.Policy.Evaluator, Outcome: string(evaluation.Outcome),
		MatchedMinute: evaluation.MatchedMinute, Reason: evaluation.Reason,
		SoccerVotes: evaluation.SoccerVotes, ScreenVotes: evaluation.ScreenVotes,
		DetectedMinute: evaluation.DetectedMinute, DetectedPeriod: evaluation.DetectedPeriod,
		ExpectedMinute: evaluation.ExpectedMinute, ExpectedPeriod: evaluation.ExpectedPeriod,
		Frames: result.Frames, ClockReadings: evaluation.ClockReadings, Observation: provenance,
	}
	if response != nil && *response != (llm.ResponseInfo{}) {
		out.ModelResponse = response
	}
	if evaluation.Outcome != dvision.OutcomeRejected {
		contract := result.Manifest.Contract
		out.Evidence = &dvision.Evidence{
			ID: uuid.New(), Version: 2, EvaluatedAt: time.Now().UTC(), Evaluator: binding.Policy.Evaluator,
			EventID: binding.EventID, FixtureID: binding.FixtureID, MD5: binding.Clip.MD5,
			Model: result.Model, PromptSHA256: contract.PromptSHA256, SchemaSHA256: contract.SchemaSHA256,
			Temperature: contract.Temperature, ReasoningEffort: contract.ReasoningEffort,
			Origin: observationOrigin(ctx), Expected: binding.Expected, ToleranceMinutes: binding.Policy.ToleranceMinutes,
			FramePositions: binding.FramePositions, FrameQuality: binding.Policy.FrameQuality,
			Frames: result.Frames, Evaluation: evaluation, Observation: provenance,
		}
		if err := out.Evidence.Validate(); err != nil {
			return ObserveClipOutput{}, invalidObservation(err)
		}
	}
	return ObserveClipOutput{Validation: &out}, nil
}
