// Vendor-binding regressions keep opaque paid cursors and receipts on the policy that created them.
package discovery_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/vedantadhobley/found-footy/internal/contract/discovery"
)

// TestTwitterLiveProviderValidation rejects unknown vendors without changing the legacy omitted default.
func TestTwitterLiveProviderValidation(t *testing.T) {
	for _, provider := range []discovery.TwitterProvider{"", discovery.TwitterProviderIO, discovery.TwitterProviderSocialData} {
		policy := discovery.DefaultTwitterLivePolicy(100*time.Millisecond, 35*time.Second)
		policy.Provider = provider
		require.True(t, provider.Valid())
		require.NoError(t, policy.Validate())
	}
	require.Equal(t, discovery.TwitterProviderIO, discovery.TwitterProvider("").Effective())
	unmeasured := scheduledContractState(t).Policy
	unmeasured.Provider = discovery.TwitterProviderSocialData
	unmeasured.GuardedFinalCutoff = true
	require.Error(t, unmeasured.Validate(), "a different vendor cannot inherit the measured final cutoff")
	for _, provider := range []discovery.TwitterProvider{"unknown", "SOCIALDATA", " socialdata"} {
		policy := discovery.DefaultTwitterLivePolicy(100*time.Millisecond, 35*time.Second)
		policy.Provider = provider
		require.False(t, provider.Valid())
		require.Error(t, policy.Validate())
		state := liveContractState(t)
		_, err := discovery.NewTwitterLiveSearch(state.AccountID, state.BaseQuery, state.EarliestTweetAt, state.StartedAt, policy)
		require.Error(t, err)
	}
}

// TestTwitterLiveProviderJSON preserves old payloads and explicitly binds only selected new vendor policies.
func TestTwitterLiveProviderJSON(t *testing.T) {
	for _, factory := range []func(*testing.T) discovery.TwitterLiveSearchState{liveContractState, scheduledContractState} {
		legacy := factory(t)
		require.Empty(t, legacy.Policy.Provider, "factories must not rewrite retained TwitterAPI.io wire inputs")
		raw, err := json.Marshal(legacy)
		require.NoError(t, err)
		require.NotContains(t, string(raw), `"provider"`)
		var restored discovery.TwitterLiveSearchState
		require.NoError(t, json.Unmarshal(raw, &restored))
		require.NoError(t, restored.Validate())
		require.Empty(t, restored.Policy.Provider)
		require.Equal(t, discovery.TwitterProviderIO, restored.Policy.Provider.Effective())
		reencoded, err := json.Marshal(restored)
		require.NoError(t, err)
		require.Equal(t, raw, reencoded)

		selected := legacy.Clone()
		selected.Policy.Provider = discovery.TwitterProviderSocialData
		require.NoError(t, selected.Validate())
		raw, err = json.Marshal(selected)
		require.NoError(t, err)
		require.Contains(t, string(raw), `"provider":"socialdata"`)
		require.NoError(t, json.Unmarshal(raw, &restored))
		require.NoError(t, restored.Validate())
		require.Equal(t, discovery.TwitterProviderSocialData, restored.Policy.Provider)
		require.True(t, selected.Policy.Equal(restored.Policy))
	}
}

// TestTwitterLiveProviderIsImmutable prevents compatible-looking account IDs or page shapes from moving paid work.
func TestTwitterLiveProviderIsImmutable(t *testing.T) {
	for _, provider := range []discovery.TwitterProvider{"", discovery.TwitterProviderSocialData} {
		state := liveContractState(t)
		state.Policy.Provider = provider
		_, err := state.Prepare(state.StartedAt)
		require.NoError(t, err)
		reserveLivePage(t, &state, state.StartedAt)
		receiveLivePage(t, &state, state.StartedAt, true, "opaque-vendor-cursor")
		require.True(t, state.Policy.Equal(state.Policy.Clone()))
		for _, replacement := range []discovery.TwitterProvider{"", discovery.TwitterProviderIO, discovery.TwitterProviderSocialData} {
			if replacement == provider {
				continue
			}
			changed := state.Clone()
			changed.Policy.Provider = replacement
			require.NoError(t, changed.Validate(), "each isolated state is valid; transitions must enforce binding")
			require.False(t, state.Policy.Equal(changed.Policy))
			require.False(t, discovery.SameTwitterLiveImmutable(state, changed))
			require.False(t, discovery.MonotonicTwitterLiveState(state, changed))
		}
		cloned := state.Clone()
		require.NoError(t, cloned.Acknowledge(state.StartedAt))
		require.Equal(t, provider, cloned.Policy.Provider)
		require.Equal(t, "opaque-vendor-cursor", cloned.ActiveWindow().Cursor)
	}
}
