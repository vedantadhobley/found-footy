// Native worker tests protect opt-in registration and capped socket isolation.
package worker

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/vedantadhobley/found-footy/internal/bootstrap"
	"github.com/vedantadhobley/found-footy/internal/config"
)

// TestFootballFeedDisabledTouchesNoDependencies keeps the production default disconnected.
func TestFootballFeedDisabledTouchesNoDependencies(t *testing.T) {
	w, err := newFootballFeedWorker(&bootstrap.Deps{Cfg: &config.Config{}}, nil, nil, nil, nil, nil, nil)
	require.NoError(t, err)
	require.Nil(t, w)
}

// TestFootballReaderAdmissionAndInvalidCap rejects the SDK's unsafe zero-value capacity.
func TestFootballReaderAdmissionAndInvalidCap(t *testing.T) {
	for _, cap := range []int{1, 16, 64} {
		options := footballReaderWorkerOptions(cap)
		require.True(t, options.DisableWorkflowWorker)
		require.Equal(t, cap, options.MaxConcurrentActivityExecutionSize)
		require.Zero(t, options.TaskQueueActivitiesPerSecond)
	}
	for _, cap := range []int{0, 65} {
		_, err := newFootballFeedWorker(&bootstrap.Deps{Cfg: &config.Config{
			Football: config.FootballConfig{Provider: config.FootballProviderESPN}, ESPN: config.ESPNConfig{ReaderConcurrency: cap},
		}}, nil, nil, nil, nil, nil, nil)
		require.Error(t, err)
	}
}

// TestFootballMutationPermissionFailsBeforeDependencies prevents direct composition from skipping config validation.
func TestFootballMutationPermissionFailsBeforeDependencies(t *testing.T) {
	for _, mode := range []string{"", "shadow", "unknown"} {
		_, err := newFootballFeedWorker(&bootstrap.Deps{Cfg: &config.Config{
			Football:          config.FootballConfig{Provider: config.FootballProviderESPN},
			ESPN:              config.ESPNConfig{MutationsEnabled: true},
			ProviderIntegrity: config.ProviderIntegrityConfig{Mode: mode},
		}}, nil, nil, nil, nil, nil, nil)
		require.ErrorContains(t, err, "ESPN_MUTATIONS_ENABLED requires PROVIDER_INTEGRITY_MODE=enforce")
	}
}
