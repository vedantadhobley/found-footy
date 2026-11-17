// ESPN environment tests validate only the explicitly selected native source and its bounded admission.
package config

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// TestESPNRuntimeDefaultsAndBounds proves only explicit source selection loads the native lane.
func TestESPNRuntimeDefaultsAndBounds(t *testing.T) {
	setValidWorkerEnvironment(t)
	cfg, err := LoadFor(BinaryWorker)
	require.NoError(t, err)
	require.False(t, cfg.Football.IsESPN())
	require.Zero(t, cfg.ESPN.ReaderConcurrency, "unused native configuration is not parsed")
	t.Setenv("FOOTBALL_PROVIDER", "espn")
	t.Setenv("ESPN_MEMBERSHIP_SEEDS", "eng.1:2026,usa.1:2026")
	cfg, err = LoadFor(BinaryWorker)
	require.NoError(t, err)
	require.Equal(t, 16, cfg.ESPN.ReaderConcurrency)
	for _, value := range []string{"0", "65"} {
		t.Setenv("ESPN_READER_CONCURRENCY", value)
		_, err := LoadFor(BinaryWorker)
		require.ErrorContains(t, err, "ESPN_READER_CONCURRENCY")
	}
	t.Setenv("ESPN_READER_CONCURRENCY", "2")
	cfg, err = LoadFor(BinaryWorker)
	require.NoError(t, err)
	require.True(t, cfg.Football.IsESPN())
	require.Equal(t, 2, cfg.ESPN.ReaderConcurrency)
}

// TestESPNExplicitTrackingPolicy rejects ambiguous seasons and unbounded caches.
func TestESPNExplicitTrackingPolicy(t *testing.T) {
	setValidWorkerEnvironment(t)
	t.Setenv("FOOTBALL_PROVIDER", "espn")
	t.Setenv("ESPN_MEMBERSHIP_SEEDS", "eng.1:2026")
	for name, values := range map[string][]string{
		"ESPN_MEMBERSHIP_SEEDS":       {"eng.1", "eng.1:0", "eng.1:2026,eng.1:2026", "https://espn.com:2026"},
		"ESPN_COMPETITION_PRIORITIES": {"eng.1:0", "eng.1:1,eng.1:2", "eng.1:2147483648"},
		"ESPN_MEMBERSHIP_TTL":         {"0s", "169h"},
		"ESPN_LOOKAHEAD_DAYS":         {"1", "31"},
		"ESPN_UNSTARTED_GRACE":        {"0s", "25h"},
	} {
		for _, value := range values {
			t.Run(name+"="+value, func(t *testing.T) {
				t.Setenv(name, value)
				_, err := LoadFor(BinaryWorker)
				require.ErrorContains(t, err, name)
			})
		}
	}
	t.Setenv("ESPN_MEMBERSHIP_SEEDS", "")
	_, err := LoadFor(BinaryWorker)
	require.ErrorContains(t, err, "ESPN_MEMBERSHIP_SEEDS")
	t.Setenv("ESPN_MEMBERSHIP_SEEDS", "eng.1:2026,usa.1:2026")
	t.Setenv("ESPN_COMPETITION_PRIORITIES", "eng.1:1,usa.1:8")
	cfg, err := LoadFor(BinaryWorker)
	require.NoError(t, err)
	seeds, err := cfg.ESPN.Seeds()
	require.NoError(t, err)
	require.Len(t, seeds, 2)
	priorities, err := cfg.ESPN.Priorities()
	require.NoError(t, err)
	require.Equal(t, map[string]int{"eng.1": 1, "usa.1": 8}, priorities)
}

// TestAPIHasNoESPNRuntimeDependency keeps provider admission out of the read surface.
func TestAPIHasNoESPNRuntimeDependency(t *testing.T) {
	setValidAPIEnvironment(t)
	t.Setenv("ESPN_READER_CONCURRENCY", "invalid")
	_, err := LoadFor(BinaryAPI)
	require.NoError(t, err)
}
