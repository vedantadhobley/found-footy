// Observation config tests protect absent historical payloads and pass through only an explicit policy.
package discovery

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	dvision "github.com/vedantadhobley/found-footy/internal/domain/vision"
)

// TestObservationConfigDefaultOmitsPolicy prevents disabled configuration from adding a new activity payload.
func TestObservationConfigDefaultOmitsPolicy(t *testing.T) {
	out, err := (&Activities{}).GetDiscoveryConfig(context.Background(), GetDiscoveryConfigInput{})
	require.NoError(t, err)
	require.Nil(t, out.ObservationPolicy)
	raw, err := json.Marshal(out)
	require.NoError(t, err)
	require.NotContains(t, string(raw), "ObservationPolicy")
	raw, err = json.Marshal(LoadEventRecoveryStateInput{})
	require.NoError(t, err)
	require.NotContains(t, string(raw), "observation")
	raw, err = json.Marshal(UpsertCandidateOutcomeInput{})
	require.NoError(t, err)
	require.NotContains(t, string(raw), "only_if_pending")
}

// TestObservationConfigRetainsExplicitPolicy records bootstrap's policy rather than deriving controls in a workflow.
func TestObservationConfigRetainsExplicitPolicy(t *testing.T) {
	policy := &dvision.ObservationPolicy{Version: 1, Enabled: false}
	out, err := (&Activities{ObservationPolicy: policy}).GetDiscoveryConfig(context.Background(), GetDiscoveryConfigInput{})
	require.NoError(t, err)
	require.Equal(t, policy, out.ObservationPolicy)
}
