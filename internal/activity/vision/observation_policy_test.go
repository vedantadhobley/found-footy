// Policy tests pin opt-in reuse and exact unchanged model inputs without contacting a gateway.
package vision

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/vedantadhobley/found-footy/internal/config"
	dvision "github.com/vedantadhobley/found-footy/internal/domain/vision"
)

// TestObservationPolicyRequiresExplicitEnablementAndRevision keeps disabled workers free of new model-contract assumptions.
func TestObservationPolicyRequiresExplicitEnablementAndRevision(t *testing.T) {
	policy, err := NewObservationPolicy(config.VisionReuseConfig{}, config.VisionConfig{}, config.LLMConfig{}, "")
	require.NoError(t, err)
	require.Nil(t, policy)
	_, err = NewObservationPolicy(config.VisionReuseConfig{Enabled: true}, config.VisionConfig{FrameQuality: 3},
		config.LLMConfig{Endpoint: "http://control-joi.luv", APIVersionPath: "/v1", RequestTimeout: time.Minute}, "gemma-4-12b")
	require.Error(t, err)
}

// TestObservationPolicyPinsManualEpochForFixed12B proves the approved path needs no gateway revision discovery.
func TestObservationPolicyPinsManualEpochForFixed12B(t *testing.T) {
	reuse := config.VisionReuseConfig{Enabled: true, ModelRevision: "gemma-4-12b-fixed-v1"}
	visionCfg := config.VisionConfig{FrameQuality: 3, ToleranceMinutes: 1}
	llmCfg := config.LLMConfig{Endpoint: "http://control-joi.luv", APIVersionPath: "/v1", RequestTimeout: time.Minute}
	policy, err := NewObservationPolicy(reuse, visionCfg, llmCfg, "gemma-4-12b")
	require.NoError(t, err)
	require.Equal(t, "gemma-4-12b", policy.Model)
	require.Equal(t, reuse.ModelRevision, policy.ModelRevision)
	contract, err := policy.Contract()
	require.NoError(t, err)

	reuse.ModelRevision = "gemma-4-12b-fixed-v2"
	changed, err := NewObservationPolicy(reuse, visionCfg, llmCfg, "gemma-4-12b")
	require.NoError(t, err)
	changedContract, err := changed.Contract()
	require.NoError(t, err)
	require.NotEqual(t, contract, changedContract, "manual invalidation must change exact-input identity")
	require.Equal(t, "gemma-4-12b-fixed-v1", policy.ModelRevision, "old policy remains immutable")
}

// TestObservationPolicyPinsOnlyEffectiveRequestAndFiniteDefaults prevents hidden cadence or model changes in the reuse slice.
func TestObservationPolicyPinsOnlyEffectiveRequestAndFiniteDefaults(t *testing.T) {
	for _, override := range []string{"", "explicit pinned prompt\nwith layout"} {
		policy, err := NewObservationPolicy(config.VisionReuseConfig{Enabled: true, ModelRevision: "qualified-runtime-v1"},
			config.VisionConfig{Prompt: override, ToleranceMinutes: 1, FrameQuality: 3},
			config.LLMConfig{Endpoint: "http://control-joi.luv/", APIVersionPath: "/v1/", RequestTimeout: time.Minute}, "gemma-4-12b")
		require.NoError(t, err)
		require.NoError(t, policy.Validate())
		wantPrompt := override
		if wantPrompt == "" {
			wantPrompt = dvision.DefaultPrompt
		}
		require.Equal(t, wantPrompt, policy.Prompt)
		require.Equal(t, string(dvision.ResponseSchema), policy.Schema, "retain exact schema bytes and field order")
		require.Equal(t, "http://control-joi.luv/v1", policy.Namespace)
		require.Equal(t, "gemma-4-12b", policy.Model)
		require.Equal(t, "qualified-runtime-v1", policy.ModelRevision)
		require.Equal(t, "frame_validation", policy.SchemaName)
		require.True(t, policy.SchemaStrict)
		require.NotNil(t, policy.Temperature)
		require.Zero(t, *policy.Temperature)
		require.Equal(t, "none", policy.ReasoningEffort)
		require.Nil(t, policy.MaxTokens)
		require.Nil(t, policy.Stop)
		require.Equal(t, []float64{0.25, 0.5, 0.75}, policy.FrameFractions)
		require.Equal(t, 3, policy.FrameQuality)
		require.Equal(t, dvision.EvaluatorVersion, policy.Evaluator)
		require.Equal(t, 1, policy.ToleranceMinutes)
		require.Equal(t, 4*time.Hour, policy.ReuseTTL)
		require.Equal(t, 75*time.Second, policy.LeaseDuration)
		require.Equal(t, 2*time.Second, policy.RetryInitial)
		require.Equal(t, 2*time.Second, policy.PollInterval)
		require.Equal(t, 30*time.Second, policy.FailureCooldown)
		require.Equal(t, 3, policy.MaxModelAttempts)
	}
}

// TestObservationPolicyRejectsPrivateNamespace prevents endpoint credentials from entering durable workflow history.
func TestObservationPolicyRejectsPrivateNamespace(t *testing.T) {
	for _, endpoint := range []string{"http://user:secret@control-joi.luv", "http://control-joi.luv?token=secret"} {
		_, err := NewObservationPolicy(config.VisionReuseConfig{Enabled: true, ModelRevision: "qualified-runtime-v1"},
			config.VisionConfig{FrameQuality: 3, ToleranceMinutes: 1},
			config.LLMConfig{Endpoint: endpoint, APIVersionPath: "/v1", RequestTimeout: time.Minute}, "gemma-4-12b")
		require.Error(t, err)
	}
}
