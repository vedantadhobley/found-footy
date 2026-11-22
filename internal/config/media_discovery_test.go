// Media config tests require explicit source context without changing existing defaults.
package config

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// TestMediaDiscoveryRequiresContext keeps optional acquisition default-off.
func TestMediaDiscoveryRequiresContext(t *testing.T) {
	setValidWorkerEnvironment(t)
	cfg, err := LoadFor(BinaryWorker)
	require.NoError(t, err)
	require.False(t, cfg.MediaDiscovery.ESPNEnabled)
	t.Setenv("FOOTBALL_PROVIDER", "espn")
	t.Setenv("ESPN_MEMBERSHIP_SEEDS", "esp.1:2026")
	t.Setenv("MEDIA_ESPN_ENABLED", "true")
	_, err = LoadFor(BinaryWorker)
	require.ErrorContains(t, err, "MEDIA_COUNTRY")
	t.Setenv("MEDIA_COUNTRY", "US")
	cfg, err = LoadFor(BinaryWorker)
	require.NoError(t, err)
	require.True(t, cfg.MediaDiscovery.ESPNEnabled)
	t.Setenv("MEDIA_DEVICE", "proxy")
	_, err = LoadFor(BinaryWorker)
	require.ErrorContains(t, err, "MEDIA_DEVICE")
}
