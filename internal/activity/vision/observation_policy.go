// Effective request policies let resumed work retain its exact model and sampling inputs.
package vision

import (
	"strings"
	"time"

	"github.com/vedantadhobley/found-footy/internal/config"
	dvision "github.com/vedantadhobley/found-footy/internal/domain/vision"
)

// ObservationRuntime identifies the configured gateway, model and manually managed cache epoch.
// It does not detect same-name upstream runtime changes under the fixed-12B policy.
// Disabling new reuse does not erase this identity for already pinned work.
type ObservationRuntime struct {
	Namespace     string
	Model         string
	ModelRevision string
}

// CurrentObservationRuntime uses the actual constructed client model, never an assumed default ID.
func CurrentObservationRuntime(reuse config.VisionReuseConfig, cfg config.LLMConfig, model string) ObservationRuntime {
	return ObservationRuntime{
		Namespace: strings.TrimRight(cfg.Endpoint, "/") + "/" + strings.Trim(cfg.APIVersionPath, "/"),
		Model:     model, ModelRevision: reuse.ModelRevision,
	}
}

// NewObservationPolicy pins only explicitly enabled contracts with an explicit cache epoch.
// The revision is not inferred from Control's unrelated public API schema version.
func NewObservationPolicy(reuse config.VisionReuseConfig, cfg config.VisionConfig, llmCfg config.LLMConfig, model string) (*dvision.ObservationPolicy, error) {
	if !reuse.Enabled {
		return nil, nil
	}
	prompt := cfg.Prompt
	if prompt == "" {
		prompt = dvision.DefaultPrompt
	}
	temperature := float32(0)
	runtime := CurrentObservationRuntime(reuse, llmCfg, model)
	policy := &dvision.ObservationPolicy{
		Version: dvision.ObservationVersion, Enabled: true,
		Namespace: runtime.Namespace,
		Model:     runtime.Model, ModelRevision: runtime.ModelRevision,
		Prompt: prompt, Schema: string(dvision.ResponseSchema), SchemaName: "frame_validation", SchemaStrict: true,
		Temperature: &temperature, ReasoningEffort: "none",
		SamplerVersion: dvision.ObservationSamplerVersion, DecoderVersion: dvision.ObservationDecoderVersion,
		FrameFractions: []float64{0.25, 0.5, 0.75}, FrameQuality: cfg.FrameQuality,
		Evaluator: dvision.EvaluatorVersion, ToleranceMinutes: cfg.ToleranceMinutes,
		RequestTimeout: llmCfg.RequestTimeout, ReuseTTL: 4 * time.Hour,
		LeaseDuration: llmCfg.RequestTimeout + 15*time.Second,
		RetryInitial:  2 * time.Second, PollInterval: 2 * time.Second,
		FailureCooldown: 30 * time.Second, MaxModelAttempts: 3,
	}
	if err := policy.Validate(); err != nil {
		return nil, err
	}
	return policy, nil
}
