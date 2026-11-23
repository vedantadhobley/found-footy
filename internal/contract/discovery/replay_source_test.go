// Replay override wire tests keep historical inputs unchanged and restrict the opt-in vocabulary.
package discovery_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/vedantadhobley/found-footy/internal/contract/discovery"
)

// TestReplaySearchSourceWireCompatibility keeps the new option absent from old payloads.
func TestReplaySearchSourceWireCompatibility(t *testing.T) {
	var legacy discovery.EventWorkflowInput
	require.NoError(t, json.Unmarshal([]byte(`{"fixture_id":123}`), &legacy))
	require.Equal(t, discovery.ReplaySearchSourceConfigured, legacy.ReplaySearchSource)
	oldWire, err := json.Marshal(legacy)
	require.NoError(t, err)
	require.NotContains(t, string(oldWire), "replay_search_source")
	legacy.ReplaySearchSource = discovery.ReplaySearchSourceTwitterAPI
	wire, err := json.Marshal(legacy)
	require.NoError(t, err)
	require.Contains(t, string(wire), `"replay_search_source":"twitterapi"`)
	var restored discovery.EventWorkflowInput
	require.NoError(t, json.Unmarshal(wire, &restored))
	require.Equal(t, legacy, restored)
}

// TestReplaySearchSourceVocabulary accepts only configured policy or the explicit API replay override.
func TestReplaySearchSourceVocabulary(t *testing.T) {
	require.True(t, discovery.ReplaySearchSourceConfigured.Valid())
	require.True(t, discovery.ReplaySearchSourceTwitterAPI.Valid())
	for _, invalid := range []string{"browser", "socialdata", "TwitterAPI", " twitterapi", "twitterapi\n"} {
		require.False(t, discovery.ReplaySearchSource(invalid).Valid())
	}
}
