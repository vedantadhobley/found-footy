// Football selection regressions prove unused provider settings cannot create startup dependencies.
package config

import (
	"os"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestFootballProviderDefaultsToLegacy preserves the production default and direct-config compatibility.
func TestFootballProviderDefaultsToLegacy(t *testing.T) {
	setValidWorkerEnvironment(t)
	cfg, err := LoadFor(BinaryWorker)
	require.NoError(t, err)
	require.Equal(t, FootballProviderAPIFootball, cfg.Football.Provider)
	require.False(t, cfg.Football.IsESPN())
	require.NotEmpty(t, cfg.APIFootball.BaseURL)
	require.Equal(t, ESPNConfig{}, cfg.ESPN)
	cfg.Football = FootballConfig{}
	require.Equal(t, FootballProviderAPIFootball, cfg.Football.EffectiveProvider())
	require.NoError(t, cfg.ValidateFor(BinaryWorker))
}

// TestFootballESPNHasNoPaidSourceDependency does not parse malformed retained paid settings or require its key.
func TestFootballESPNHasNoPaidSourceDependency(t *testing.T) {
	setValidWorkerEnvironment(t)
	t.Setenv("FOOTBALL_PROVIDER", "espn")
	t.Setenv("ESPN_MEMBERSHIP_SEEDS", "eng.1:2026")
	// setValidWorkerEnvironment registered restoration of the old process key.
	require.NoError(t, os.Unsetenv("API_FOOTBALL_KEY"))
	for name, value := range map[string]string{
		"API_FOOTBALL_BASE_URL":                 "not a URL",
		"API_FOOTBALL_TIMEOUT":                  "not a duration",
		"API_FOOTBALL_TRACKED_LEAGUES":          "not integers",
		"API_FOOTBALL_TOP_FLIGHT_CACHE_HOURS":   "not an integer",
		"API_FOOTBALL_FETCH_WINDOW_FUTURE_DAYS": "not an integer",
	} {
		t.Setenv(name, value)
	}
	cfg, err := LoadFor(BinaryWorker)
	require.NoError(t, err)
	require.True(t, cfg.Football.IsESPN())
	require.Equal(t, APIFootballConfig{}, cfg.APIFootball)
	require.Equal(t, 16, cfg.ESPN.ReaderConcurrency)
	require.NoError(t, cfg.ValidateFor(BinaryWorker))
}

// TestFootballLegacyIgnoresUnselectedNativeSettings preserves symmetric source isolation.
func TestFootballLegacyIgnoresUnselectedNativeSettings(t *testing.T) {
	setValidWorkerEnvironment(t)
	for name, value := range map[string]string{
		"ESPN_READER_CONCURRENCY": "not an integer",
		"ESPN_MEMBERSHIP_TTL":     "not a duration",
		"ESPN_MEMBERSHIP_SEEDS":   "not a seed",
		"ESPN_UNSTARTED_GRACE":    "not a duration",
		"ESPN_MUTATIONS_ENABLED":  "not a bool",
	} {
		t.Setenv(name, value)
	}
	cfg, err := LoadFor(BinaryWorker)
	require.NoError(t, err)
	require.False(t, cfg.Football.IsESPN())
	require.Equal(t, ESPNConfig{}, cfg.ESPN)
	t.Setenv("API_FOOTBALL_KEY", "")
	_, err = LoadFor(BinaryWorker)
	require.ErrorContains(t, err, "API_FOOTBALL_KEY")
}

// TestFootballProviderRejectsUnknownSource fails before parsing either source-specific section.
func TestFootballProviderRejectsUnknownSource(t *testing.T) {
	setValidWorkerEnvironment(t)
	t.Setenv("FOOTBALL_PROVIDER", "unknown")
	t.Setenv("API_FOOTBALL_TIMEOUT", "not a duration")
	t.Setenv("ESPN_READER_CONCURRENCY", "not an integer")
	_, err := LoadFor(BinaryWorker)
	require.ErrorContains(t, err, "FOOTBALL_PROVIDER must be api-football or espn")
	require.NotContains(t, err.Error(), "API_FOOTBALL_TIMEOUT")
	require.NotContains(t, err.Error(), "ESPN_READER_CONCURRENCY")
}

// TestFootballSelectionIsWorkerOnly keeps API, migrations and operators independent of source configuration.
func TestFootballSelectionIsWorkerOnly(t *testing.T) {
	setValidWorkerEnvironment(t)
	t.Setenv("FOOTBALL_PROVIDER", "unknown")
	t.Setenv("API_FOOTBALL_TIMEOUT", "not a duration")
	t.Setenv("ESPN_READER_CONCURRENCY", "not an integer")
	for _, binary := range []Binary{BinaryAPI, BinaryMigrate, BinaryOps, BinaryOpsDB} {
		t.Run(string(binary), func(t *testing.T) {
			cfg, err := LoadFor(binary)
			require.NoError(t, err)
			require.Equal(t, FootballConfig{}, cfg.Football)
			require.Equal(t, APIFootballConfig{}, cfg.APIFootball)
			require.Equal(t, ESPNConfig{}, cfg.ESPN)
		})
	}
}

// TestFootballWorkerEnvironmentContractRemainsAUnion keeps example/schema checks aware of both selectable sources.
func TestFootballWorkerEnvironmentContractRemainsAUnion(t *testing.T) {
	variables, err := variablesFor(BinaryWorker)
	require.NoError(t, err)
	require.Contains(t, variables, "FOOTBALL_PROVIDER")
	require.Contains(t, variables, "API_FOOTBALL_KEY")
	require.Contains(t, variables, "ESPN_MEMBERSHIP_SEEDS")
	require.Contains(t, variables, "ESPN_MUTATIONS_ENABLED")
	require.NotContains(t, variables, "ESPN_RUNTIME_ENABLED")
}
