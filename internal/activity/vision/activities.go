// activities.go — model-backed clip validation.
//
//	ValidateClip — fetch the cluster's staged clip from Garage → extract
//	  frames at 25/50/75% → ONE multi-image structured-output vision call
//	  (soccer/screen gate + clock OCR) → domain Evaluate against the API
//	  minute → verdict (verified / unverified / rejected).
//
// Runs once per hash-successful exact-MD5 claimant. Perceptual dedup is
// category-scoped and therefore runs after this verdict establishes the
// verified/unverified pool. The model node is the throughput bottleneck. The
// verdict is a nil-error OUTCOME (verified/unverified/rejected); only infra +
// model-call failures are errors the workflow's RetryPolicy bounds. Model
// base config + prompt were validated on real prod clips in the 2026-07-28
// bake-off; FF-057's additive period field has regression coverage and passed
// three gemma-4-12b replays on 2026-08-19 (see vision.md).
package vision

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/vedantadhobley/found-footy/internal/activity/heartbeat"
	"github.com/vedantadhobley/found-footy/internal/config"
	dvision "github.com/vedantadhobley/found-footy/internal/domain/vision"
	"github.com/vedantadhobley/found-footy/internal/infra/ffmpeg"
	"github.com/vedantadhobley/found-footy/internal/infra/llm"
)

// framePositions samples the clip at these fractions of its duration. The
// schema requires exactly 3; more frames = more chances the clock is visible
// (it hides during replays/close-ups) without extra model calls.
var framePositions = []float64{0.25, 0.50, 0.75}

// --- dep interfaces (interface-shaped so tests inject fakes) ---

type ffmpegClient interface {
	ProbeMetadata(ctx context.Context, path string) (*ffmpeg.VideoMetadata, error)
	ExtractFrame(ctx context.Context, path string, positionSecs float64, quality int) ([]byte, error)
}

type s3Client interface {
	Download(ctx context.Context, key string) (io.ReadCloser, int64, error)
}

// visionLLM is the shared LLM client, narrowed to the one method we use.
type visionLLM interface {
	Chat(ctx context.Context, req llm.ChatRequest) (*llm.ChatResponse, error)
}

// Activities bundles the vision activity + its deps + tuning.
type Activities struct {
	FFmpeg ffmpegClient
	S3     s3Client
	LLM    visionLLM

	ScratchDir string
	Cfg        config.VisionConfig
	// Observations is available even when new discoveries have reuse disabled,
	// because a previously pinned workflow must finish its durable contract.
	Observations ObservationStore
	// ObservationRuntime fences fresh inference against mutable gateway/model
	// configuration; existing ready observations remain readable after a change.
	ObservationRuntime ObservationRuntime
}

// ValidateClip validates one staged clip. Transient infra/model failures return
// retryable errors; permanent model/config/response failures return a
// non-retryable ApplicationError. The verdict is always a nil-error Outcome.
func (a *Activities) ValidateClip(ctx context.Context, in ValidateClipInput) (ValidateClipOutput, error) {
	var out ValidateClipOutput
	// Model HTTP work can wait at Control or run longer than the heartbeat
	// interval; durable queue waiting before execution needs no heartbeat.
	defer heartbeat.Keepalive(ctx, heartbeat.Interval)()

	dir, err := os.MkdirTemp(a.ScratchDir, "vision-*")
	if err != nil {
		return out, visionFailure(FailureScratch, err)
	}
	defer func() { _ = os.RemoveAll(dir) }()

	vidPath := filepath.Join(dir, "clip.mp4")
	if err := a.fetchStaged(ctx, in.StagingKey, vidPath); err != nil {
		return out, visionFailure(FailureFetch, err)
	}

	meta, err := a.FFmpeg.ProbeMetadata(ctx, vidPath)
	if err != nil {
		return out, visionFailure(FailureProbe, err)
	}

	images := make([]llm.ChatImage, 0, len(framePositions))
	for _, frac := range framePositions {
		jpeg, err := a.FFmpeg.ExtractFrame(ctx, vidPath, frac*meta.DurationSecs, a.Cfg.FrameQuality)
		if err != nil {
			return out, visionFailure(FailureExtract, err)
		}
		images = append(images, llm.ChatImage{Data: jpeg, MimeType: "image/jpeg"})
	}

	request := a.modelRequest(images)
	resp, err := a.LLM.Chat(ctx, request)
	if err != nil {
		stage := FailureRequest
		if errors.Is(err, llm.ErrLocalAdmission) {
			stage = FailureAdmission
		}
		return out, visionFailure(stage, err)
	}
	if resp.ResponseInfo != (llm.ResponseInfo{}) {
		out.ModelResponse = &resp.ResponseInfo
	}

	vr, err := dvision.DecodeResponse([]byte(resp.Content))
	if err != nil {
		// Constrained decoding should make this impossible. Repeating the same
		// accepted response does not repair it, so fail this activity once.
		parseErr := fmt.Errorf("%w: %v", llm.ErrInvalidJSON, err)
		return out, visionFailure(FailureParse, &llm.ResponseError{Info: resp.ResponseInfo, Err: parseErr})
	}

	ev := dvision.Evaluate(vr.Frames, dvision.Expected{Elapsed: in.APIElapsed, Extra: in.APIExtra}, a.Cfg.ToleranceMinutes)
	out.Evaluator = dvision.EvaluatorVersion
	out.Outcome = string(ev.Outcome)
	out.MatchedMinute = ev.MatchedMinute
	out.Reason = ev.Reason
	out.SoccerVotes, out.ScreenVotes = ev.SoccerVotes, ev.ScreenVotes
	out.DetectedMinute, out.DetectedPeriod = ev.DetectedMinute, ev.DetectedPeriod
	out.ExpectedMinute, out.ExpectedPeriod = ev.ExpectedMinute, ev.ExpectedPeriod
	out.Frames = vr.Frames
	out.ClockReadings = ev.ClockReadings
	out.Evidence = a.acceptanceEvidence(ctx, in, meta.DurationSecs, resp.Model, request, vr.Frames, ev)
	if out.Evidence != nil {
		if err := out.Evidence.Validate(); err != nil {
			return ValidateClipOutput{}, visionFailure(FailureParse, &llm.ResponseError{
				Info: resp.ResponseInfo, Err: fmt.Errorf("%w: %v", llm.ErrInvalidJSON, err),
			})
		}
	}
	return out, nil
}

// modelRequest builds the single multi-image structured-output vision call.
// Explicit zero is part of the qualified application contract; nil would
// silently restore the model-owned sampling default.
func (a *Activities) modelRequest(images []llm.ChatImage) llm.ChatRequest {
	temperature := float32(0)
	return llm.ChatRequest{
		Messages: []llm.ChatMessage{{
			Role:    llm.RoleUser,
			Content: a.prompt(),
			Images:  images,
		}},
		ReasoningEffort: llm.ReasoningEffortNone,
		Temperature:     &temperature,
		ResponseFormat: &llm.ResponseFormat{
			JSONSchema: &llm.JSONSchema{
				Name:   "frame_validation",
				Schema: dvision.ResponseSchema,
				Strict: true,
			},
		},
	}
}

// fetchStaged streams the staged clip from Garage into dstPath.
func (a *Activities) fetchStaged(ctx context.Context, key, dstPath string) error {
	rc, _, err := a.S3.Download(ctx, key)
	if err != nil {
		return err
	}
	defer func() { _ = rc.Close() }()
	f, err := os.Create(dstPath)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, rc); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}
