// ESPN environment tests keep the disconnected runtime off by default and reject unbounded reader admission.
package config

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// TestESPNRuntimeDefaultsAndBounds proves the new lane cannot silently turn on.
func TestESPNRuntimeDefaultsAndBounds(t *testing.T) {
	setValidWorkerEnvironment(t)
	cfg, err := LoadFor(BinaryWorker)
	require.NoError(t, err)
	require.False(t, cfg.ESPN.Enabled)
	require.Equal(t, 16, cfg.ESPN.ReaderConcurrency)
	for _, value := range []string{"0", "65"} {
		t.Setenv("ESPN_READER_CONCURRENCY", value)
		_, err := LoadFor(BinaryWorker)
		require.ErrorContains(t, err, "ESPN_READER_CONCURRENCY")
	}
	t.Setenv("ESPN_READER_CONCURRENCY", "2")
	t.Setenv("ESPN_RUNTIME_ENABLED", "true")
	cfg, err = LoadFor(BinaryWorker)
	require.NoError(t, err)
	require.True(t, cfg.ESPN.Enabled)
	require.Equal(t, 2, cfg.ESPN.ReaderConcurrency)
}

// TestAPIHasNoESPNRuntimeDependency keeps provider admission out of the read surface.
func TestAPIHasNoESPNRuntimeDependency(t *testing.T) {
	setValidAPIEnvironment(t)
	t.Setenv("ESPN_READER_CONCURRENCY", "invalid")
	_, err := LoadFor(BinaryAPI)
	require.NoError(t, err)
}
