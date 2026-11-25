// Reusable inference runs on capped vision workers; pending joins return to durable workflow timers.
package vision

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"time"

	"github.com/google/uuid"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/temporal"

	"github.com/vedantadhobley/found-footy/internal/activity/heartbeat"
	dvision "github.com/vedantadhobley/found-footy/internal/domain/vision"
	"github.com/vedantadhobley/found-footy/internal/infra/llm"
	"github.com/vedantadhobley/found-footy/internal/infra/pg"
)

// ObserveClip acquires one finite shared attempt or leaves the candidate durably waiting.
// Local preparation/DB failures can retry, but every model attempt is reserved in PostgreSQL first.
func (a *Activities) ObserveClip(ctx context.Context, in ObserveClipInput) (ObserveClipOutput, error) {
	defer heartbeat.Keepalive(ctx, heartbeat.Interval)()
	if err := a.validateObservationInput(in, false); err != nil {
		return ObserveClipOutput{}, invalidObservation(err)
	}
	binding, request, err := a.prepareObservation(ctx, in)
	if err != nil {
		return ObserveClipOutput{}, err
	}
	owner := uuid.New()
	snapshot, err := a.Observations.AcquireVisionObservation(ctx, pg.AcquireVisionObservationInput{
		Evidence: in.Evidence, WorkflowID: in.WorkflowID, Binding: binding, OwnerToken: owner,
	})
	if err != nil {
		return ObserveClipOutput{}, observationStoreFailure("acquire", err)
	}
	binding = snapshot.Binding
	if !snapshot.Acquired {
		return a.resolveObservation(ctx, binding, snapshot, nil, true)
	}
	if a.ObservationRuntime.Namespace != binding.Policy.Namespace || a.ObservationRuntime.Model != binding.Policy.Model ||
		a.ObservationRuntime.ModelRevision == "" || a.ObservationRuntime.ModelRevision != binding.Policy.ModelRevision {
		return a.failObservation(ctx, binding, owner, FailureRequest, llm.ErrInvalidRequest)
	}
	// No local wait loop: Control owns model scheduling and this reserved owner
	// makes exactly one request under the pinned execution deadline.
	// The generation's first owner defines its lease/runtime policy. A later
	// caller with a longer local timeout cannot infer past that shared lease.
	requestTimeout := min(snapshot.RequestTimeout, time.Until(snapshot.LeaseUntil)-15*time.Second)
	if requestTimeout <= 0 {
		return a.failObservation(ctx, binding, owner, FailureRequest, context.DeadlineExceeded)
	}
	requestCtx, cancel := context.WithTimeout(ctx, requestTimeout)
	resp, requestErr := a.LLM.Chat(requestCtx, request)
	cancel()
	if requestErr != nil {
		stage := FailureRequest
		if errors.Is(requestErr, llm.ErrLocalAdmission) {
			stage = FailureAdmission
		}
		return a.failObservation(ctx, binding, owner, stage, requestErr)
	}
	if resp == nil {
		return a.failObservation(ctx, binding, owner, FailureParse, llm.ErrInvalidJSON)
	}
	decoded, err := dvision.DecodeObservationResponse([]byte(resp.Content))
	if err != nil {
		return a.failObservation(ctx, binding, owner, FailureParse, &llm.ResponseError{
			Info: resp.ResponseInfo, Err: fmt.Errorf("%w: incomplete observation response", llm.ErrInvalidJSON),
		})
	}
	result := dvision.ObservationResult{
		Version: dvision.ObservationVersion, ID: binding.ObservationID, Key: binding.Key,
		Manifest: binding.Manifest, Frames: decoded.Frames, ObservedAt: time.Now().UTC(),
		Model: resp.Model, Origin: observationOrigin(ctx), RequestID: resp.ResponseInfo.RequestID,
	}
	if err := result.Validate(); err != nil {
		return a.failObservation(ctx, binding, owner, FailureParse, &llm.ResponseError{
			Info: resp.ResponseInfo, Err: fmt.Errorf("%w: invalid observation provenance", llm.ErrInvalidJSON),
		})
	}
	snapshot, err = a.Observations.CompleteVisionObservation(ctx, binding.ObservationID, owner, result)
	if err != nil {
		// A lost database response retries through acquire; the ready generation
		// wins over any attempt to send the model request again.
		return ObserveClipOutput{}, fmt.Errorf("complete vision observation: %w", err)
	}
	return a.resolveObservation(ctx, binding, snapshot, &resp.ResponseInfo, false)
}

// ReadClipObservation uses the general activity queue and never downloads, extracts or calls a model.
func (a *Activities) ReadClipObservation(ctx context.Context, in ReadClipObservationInput) (ObserveClipOutput, error) {
	if err := a.validateObservationInput(in, true); err != nil {
		return ObserveClipOutput{}, invalidObservation(err)
	}
	snapshot, err := a.Observations.ReadVisionObservation(ctx, in.Binding.Key, in.Binding.ObservationID)
	if err != nil {
		return ObserveClipOutput{}, observationStoreFailure("read", err)
	}
	return a.resolveObservation(ctx, *in.Binding, snapshot, nil, true)
}

// validateObservationInput refuses caller-context drift instead of reinterpreting another event's receipt.
func (a *Activities) validateObservationInput(in ObserveClipInput, bound bool) error {
	if a.Observations == nil || in.Policy.Validate() != nil || !in.Policy.Enabled || in.Clip.Validate() != nil ||
		in.WorkflowID == "" || in.Validate.EventID != in.Evidence.EventID || in.Validate.FixtureID != in.Evidence.FixtureID ||
		in.Validate.EventID == uuid.Nil || in.Validate.FixtureID <= 0 || in.Evidence.TweetURL == "" ||
		in.Validate.MD5 != in.Clip.MD5 || in.Validate.StagingKey != in.Clip.StagingKey ||
		in.Policy.Evaluator != dvision.EvaluatorVersion || in.Policy.SamplerVersion != dvision.ObservationSamplerVersion ||
		in.Policy.DecoderVersion != dvision.ObservationDecoderVersion {
		return fmt.Errorf("incomplete or unsupported observation input")
	}
	if bound && in.Binding == nil {
		return fmt.Errorf("observation read requires a bound generation")
	}
	if b := in.Binding; b != nil {
		if b.ValidatePrepared() != nil || bound && b.ObservationID == uuid.Nil ||
			b.EventID != in.Validate.EventID || b.FixtureID != in.Validate.FixtureID || b.TweetURL != in.Evidence.TweetURL ||
			!b.Policy.Equal(in.Policy) || !reflect.DeepEqual(b.Clip, in.Clip) ||
			b.Expected != (dvision.Expected{Elapsed: in.Validate.APIElapsed, Extra: in.Validate.APIExtra}) {
			return fmt.Errorf("observation candidate binding changed")
		}
	}
	return nil
}

// resolveObservation evaluates ready observations only against this caller's pinned event context.
func (a *Activities) resolveObservation(ctx context.Context, binding dvision.ObservationBinding,
	snapshot pg.VisionObservationSnapshot, response *llm.ResponseInfo, reused bool,
) (ObserveClipOutput, error) {
	if err := binding.ValidatePrepared(); err != nil {
		return ObserveClipOutput{}, invalidObservation(err)
	}
	switch snapshot.State {
	case pg.VisionObservationReady:
		result := snapshot.Result
		if binding.Validate() != nil || result == nil || result.Validate() != nil ||
			result.ID != binding.ObservationID || result.Key != binding.Key || !reflect.DeepEqual(result.Manifest, binding.Manifest) {
			return ObserveClipOutput{}, invalidObservation(fmt.Errorf("ready observation differs from its candidate binding"))
		}
		return evaluateObservation(ctx, binding, *result, response, reused)
	case pg.VisionObservationFailed:
		detail := FailureDetail{Stage: FailureStage(snapshot.FailureStage), Class: FailureClass(snapshot.FailureClass)}
		if !detail.Valid() {
			return ObserveClipOutput{}, invalidObservation(fmt.Errorf("invalid shared observation failure"))
		}
		return ObserveClipOutput{}, temporal.NewNonRetryableApplicationError("shared vision attempts exhausted", FailureErrorType, nil, detail)
	case pg.VisionObservationPending:
		if snapshot.ProtectedGeneration {
			// Do not reset a protected generation or leave a new event extracting
			// forever behind a stranded historical reference. Bound readers can
			// still finish; this unbound caller receives an honest infra failure.
			return ObserveClipOutput{}, temporal.NewNonRetryableApplicationError(
				"expired observation generation remains protected", FailureErrorType, nil,
				FailureDetail{Stage: FailureObservation, Class: FailureGenerationProtected})
		}
		now := time.Now().UTC()
		retry := binding.ObservationID == uuid.Nil ||
			snapshot.LeaseUntil.IsZero() || !now.Before(snapshot.LeaseUntil)
		deadline := snapshot.NotBefore
		if !retry {
			deadline = minTime(snapshot.LeaseUntil, now.Add(binding.Policy.PollInterval))
		}
		if !deadline.After(now) {
			deadline = now.Add(binding.Policy.PollInterval)
		}
		return ObserveClipOutput{Binding: &binding, NotBefore: deadline, Retry: retry}, nil
	default:
		return ObserveClipOutput{}, invalidObservation(fmt.Errorf("unknown observation state"))
	}
}

// failObservation preserves the reserved attempt and gateway retry guidance without sleeping in an activity.
func (a *Activities) failObservation(ctx context.Context, binding dvision.ObservationBinding, owner uuid.UUID,
	stage FailureStage, cause error,
) (ObserveClipOutput, error) {
	class := classifyFailure(stage, cause)
	permanent := class == FailureInvalidJSON || class == FailureModelNotFound || class == FailureInvalidRequest || class == FailureAuth
	var response *llm.ResponseError
	var retryAfter time.Duration
	if errors.As(cause, &response) && response.Info.Valid() {
		retryAfter = min(time.Hour, max(time.Duration(0), response.Info.RetryAfter))
	}
	// Cancellation cannot stop the small fenced release. A crash still falls
	// back to the lease, never an uncounted fresh model attempt.
	writeCtx := ctx
	if ctx.Err() != nil {
		var cancel context.CancelFunc
		writeCtx, cancel = context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
		defer cancel()
	}
	snapshot, err := a.Observations.FailVisionObservation(writeCtx, binding.ObservationID, owner,
		string(stage), string(class), !permanent, retryAfter)
	if err != nil {
		return ObserveClipOutput{}, fmt.Errorf("record vision observation failure: %w", err)
	}
	if ctx.Err() != nil {
		return ObserveClipOutput{}, ctx.Err()
	}
	if snapshot.State == pg.VisionObservationFailed {
		// Only this owner actually made the failed call. Preserve its real
		// response correlation without attributing that request to joiners.
		detail := FailureDetail{Stage: stage, Class: class}
		if response != nil && response.Info != (llm.ResponseInfo{}) && response.Info.Valid() {
			info := response.Info
			detail.ModelResponse = &info
		}
		return ObserveClipOutput{}, temporal.NewNonRetryableApplicationError("shared vision attempts exhausted", FailureErrorType, nil, detail)
	}
	return a.resolveObservation(ctx, binding, snapshot, nil, true)
}

// observationRequest reproduces the pinned request, including nil versus explicit controls.
func observationRequest(policy dvision.ObservationPolicy, images []llm.ChatImage) llm.ChatRequest {
	return llm.ChatRequest{
		Model:       policy.Model,
		Messages:    []llm.ChatMessage{{Role: llm.RoleUser, Content: policy.Prompt, Images: images}},
		Temperature: policy.Temperature, ReasoningEffort: llm.ReasoningEffort(policy.ReasoningEffort),
		MaxTokens: policy.MaxTokens, Stop: policy.Stop,
		ResponseFormat: &llm.ResponseFormat{JSONSchema: &llm.JSONSchema{
			Name: policy.SchemaName, Schema: json.RawMessage(policy.Schema), Strict: policy.SchemaStrict,
		}},
	}
}

// invalidObservation makes broken contracts explicit instead of refunding shared retries.
func invalidObservation(cause error) error {
	return temporal.NewNonRetryableApplicationError("invalid observation contract", FailureErrorType, cause,
		FailureDetail{Stage: FailureActivity, Class: FailureInvalidRequest})
}

// observationStoreFailure makes missing bound state terminal rather than silently regenerating its retry budget.
func observationStoreFailure(operation string, cause error) error {
	if errors.Is(cause, pg.ErrVisionObservationMissing) {
		return temporal.NewNonRetryableApplicationError("bound observation generation missing", FailureErrorType, cause,
			FailureDetail{Stage: FailureObservation, Class: FailureInputCorrupted})
	}
	return fmt.Errorf("%s vision observation: %w", operation, cause)
}

// observationOrigin records actual activity identity; production never manufactures inference provenance.
func observationOrigin(ctx context.Context) dvision.EvaluationOrigin {
	if !activity.IsActivity(ctx) {
		return dvision.EvaluationOrigin{}
	}
	info := activity.GetInfo(ctx)
	return dvision.EvaluationOrigin{WorkflowID: info.WorkflowExecution.ID, RunID: info.WorkflowExecution.RunID,
		ActivityID: info.ActivityID, Attempt: info.Attempt}
}

// minTime returns the earliest meaningful retry boundary.
func minTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}
