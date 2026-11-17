// Native mutation config keeps observe-only rollout safe and recovery commands database-only.
package config

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// TestNativeMutationPermissionRequiresEnforcedHealth prevents a new cap from bypassing shadow safety.
func TestNativeMutationPermissionRequiresEnforcedHealth(t *testing.T) {
	for _, tc := range []struct {
		name, value, mode string
		allowed, invalid  bool
	}{
		{"default_shadow", "", "shadow", false, false},
		{"explicit_off", "false", "enforce", false, false},
		{"explicit_on", "true", "enforce", true, false},
		{"observe_only_rejected", "true", "shadow", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			setValidWorkerEnvironment(t)
			t.Setenv("FOOTBALL_PROVIDER", "espn")
			t.Setenv("ESPN_MEMBERSHIP_SEEDS", "eng.1:2026")
			t.Setenv("PROVIDER_INTEGRITY_MODE", tc.mode)
			t.Setenv("ESPN_MUTATIONS_ENABLED", tc.value)
			cfg, err := LoadFor(BinaryWorker)
			if tc.invalid {
				require.ErrorContains(t, err, "ESPN_MUTATIONS_ENABLED requires PROVIDER_INTEGRITY_MODE=enforce")
				return
			}
			require.NoError(t, err)
			allowed, err := cfg.ESPN.MutationPermission(cfg.ProviderIntegrity.Mode)
			require.NoError(t, err)
			require.Equal(t, tc.allowed, allowed)
		})
	}
}

// TestFootballRecoveryConfigIgnoresUnusedDependencies bounds the command to PostgreSQL before any connection.
func TestFootballRecoveryConfigIgnoresUnusedDependencies(t *testing.T) {
	setValidWorkerEnvironment(t)
	for key, value := range map[string]string{
		"TEMPORAL_CONNECT_TIMEOUT": "not a duration",
		"FIREFOXFLEET_ENABLED":     "not a bool",
		"FOOTBALL_PROVIDER":        "unknown",
		"ESPN_MUTATIONS_ENABLED":   "not a bool",
		"PROVIDER_INTEGRITY_MODE":  "unknown",
	} {
		t.Setenv(key, value)
	}
	cfg, err := LoadFor(BinaryOpsDB)
	require.NoError(t, err)
	require.Equal(t, TemporalConfig{}, cfg.Temporal)
	require.Equal(t, FirefoxFleetConfig{}, cfg.FirefoxFleet)
	require.Equal(t, ESPNConfig{}, cfg.ESPN)
	variables, err := variablesFor(BinaryOpsDB)
	require.NoError(t, err)
	for _, name := range variables {
		require.Contains(t, []string{"PG_DSN", "PG_MAX_CONNS", "PG_MIN_CONNS", "PG_CONNECT_TIMEOUT"}, name)
	}
	t.Setenv("PG_DSN", "")
	_, err = LoadFor(BinaryOpsDB)
	require.ErrorContains(t, err, "PG_DSN")
}
