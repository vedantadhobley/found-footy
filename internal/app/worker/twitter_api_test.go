// Twitter discovery wiring tests protect recorded source selection and legacy dependency retention without network calls.
package worker

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	discoveryactivity "github.com/vedantadhobley/found-footy/internal/activity/discovery"
	monitoractivity "github.com/vedantadhobley/found-footy/internal/activity/monitor"
	"github.com/vedantadhobley/found-footy/internal/bootstrap"
	"github.com/vedantadhobley/found-footy/internal/config"
	"github.com/vedantadhobley/found-footy/internal/infra/twitter"
	"github.com/vedantadhobley/found-footy/internal/infra/twitterapi"
	"github.com/vedantadhobley/found-footy/internal/observability/logging"
	"github.com/vedantadhobley/found-footy/internal/observability/metrics"
)

// TestTwitterAPIClientConstructionRetainsHistoricalDependencies makes source
// construction independent from the new-discovery switch and provider health.
func TestTwitterAPIClientConstructionRetainsHistoricalDependencies(t *testing.T) {
	client, err := newTwitterAPIClient(&bootstrap.Deps{Cfg: &config.Config{}})
	require.NoError(t, err)
	require.Nil(t, client, "unconfigured disabled source must touch no dependencies")
	for _, enabled := range []bool{false, true} {
		deps := &bootstrap.Deps{
			Cfg: &config.Config{TwitterAPI: config.TwitterAPIConfig{
				Enabled: enabled, APIKey: "unit-test-key", RequestTimeout: 35 * time.Second,
				MinRequestInterval: 6 * time.Second, MaxPages: 10, MaxPageAttempts: 3,
			}},
			Metrics: metrics.New(), Log: &logging.TestEmitter{},
		}
		client, err := newTwitterAPIClient(deps)
		require.NoError(t, err)
		require.NotNil(t, client)
		require.Len(t, client.AccountID(), 64)
		require.NotContains(t, client.AccountID(), "unit-test-key")
	}
}

// TestTwitterLiveWiringPinsNonsecretDefaultOffPolicy keeps local opt-in independent from old histories.
func TestTwitterLiveWiringPinsNonsecretDefaultOffPolicy(t *testing.T) {
	cfg := &config.Config{TwitterAPI: config.TwitterAPIConfig{
		Enabled: true, RequestTimeout: 35 * time.Second, MinRequestInterval: 100 * time.Millisecond,
		MaxPages: 10, MaxPageAttempts: 3,
	}}
	acts := &discoveryactivity.Activities{}
	configureTwitterDiscovery(acts, cfg, nil, nil)
	require.Nil(t, acts.TwitterLivePolicy)
	cfg.TwitterAPI.LiveWindowsEnabled = true
	configureTwitterDiscovery(acts, cfg, nil, nil)
	require.NotNil(t, acts.TwitterLivePolicy)
	require.NoError(t, acts.TwitterLivePolicy.Validate())
	require.Equal(t, time.Minute, acts.TwitterLivePolicy.Overlap)
	require.Equal(t, 15*time.Minute, acts.TwitterLivePolicy.CollectionDuration)
	require.Equal(t, 3*time.Minute, acts.TwitterLivePolicy.CatchupDelay)
	require.Equal(t, 165, acts.TwitterLivePolicy.MaxRequests)
	out, err := acts.GetDiscoveryConfig(context.Background(), discoveryactivity.GetDiscoveryConfigInput{})
	require.NoError(t, err)
	require.Equal(t, acts.TwitterLivePolicy, out.TwitterLivePolicy)
	// Reconfiguration cannot accidentally retain a previously enabled pointer.
	cfg.TwitterAPI.LiveWindowsEnabled = false
	configureTwitterDiscovery(acts, cfg, nil, nil)
	require.Nil(t, acts.TwitterLivePolicy)
}

// TestTwitterDiscoveryWiringRecordsAPIMode keeps new source selection outside
// the historical browser activity while retaining both concrete adapters.
func TestTwitterDiscoveryWiringRecordsAPIMode(t *testing.T) {
	browser, api := &twitter.Client{}, &twitterapi.Client{}
	for _, enabled := range []bool{false, true} {
		cfg := &config.Config{
			TwitterAPI: config.TwitterAPIConfig{
				Enabled: enabled, APIKey: "unit-test-key", MaxPages: 7, MaxPageAttempts: 2,
				RequestTimeout: 35 * time.Second, MinRequestInterval: 6 * time.Second,
			},
			FirefoxFleet: config.FirefoxFleetConfig{Enabled: true},
		}
		acts := &discoveryactivity.Activities{}
		configureTwitterDiscovery(acts, cfg, browser, api)
		require.Same(t, browser, acts.Twitter)
		require.Same(t, api, acts.TwitterAPI)
		require.Equal(t, enabled, acts.TwitterAPIEnabled)
		require.Equal(t, !enabled, acts.FleetEnabled)
		require.Equal(t, 7, acts.TwitterAPIMaxPages)
		require.Equal(t, 2, acts.TwitterAPIMaxPageAttempts)
		require.Equal(t, 35*time.Second, acts.TwitterAPIRequestTimeout)
		require.Equal(t, 6*time.Second, acts.TwitterAPIInterval)
		out, err := acts.GetDiscoveryConfig(context.Background(), discoveryactivity.GetDiscoveryConfigInput{})
		require.NoError(t, err)
		require.Equal(t, enabled, out.TwitterAPIEnabled)
		require.Equal(t, !enabled, out.FleetEnabled)
		require.Equal(t, 7, out.TwitterAPIMaxPages)
		require.Equal(t, 2, out.TwitterAPIMaxPageAttempts)
		require.Equal(t, 35*time.Second, out.TwitterAPIRequestTimeout)
		require.Equal(t, 6*time.Second, out.TwitterAPIInterval)
		encoded, err := json.Marshal(out)
		require.NoError(t, err)
		require.NotContains(t, string(encoded), "unit-test-key", "workflow config must not record credentials")
		require.True(t, cfg.FirefoxFleet.Enabled, "effective discovery mode must not remove the cleanup adapter")
	}
}

// TestTwitterDiscoveryWiringDoesNotAssignTypedNil preserves activity nil guards.
func TestTwitterDiscoveryWiringDoesNotAssignTypedNil(t *testing.T) {
	acts := &discoveryactivity.Activities{}
	configureTwitterDiscovery(acts, &config.Config{}, nil, nil)
	require.Nil(t, acts.Twitter)
	require.Nil(t, acts.TwitterAPI)
	require.False(t, acts.FleetEnabled)
}

// TestTwitterAPISelectionDisablesLegacyMonitorWarmup exercises real monitor
// registration without requiring PostgreSQL, Temporal or a browser container.
func TestTwitterAPISelectionDisablesLegacyMonitorWarmup(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		reg := &footballRegistration{}
		cfg := &config.Config{
			TwitterAPI:   config.TwitterAPIConfig{Enabled: enabled},
			FirefoxFleet: config.FirefoxFleetConfig{Enabled: true},
		}
		registerLegacyFootball(reg, cfg, nil, nil, nil)
		require.Len(t, reg.activities, 2)
		monitor := reg.activities[1].(*monitoractivity.Activities)
		require.Equal(t, !enabled, monitor.FleetEnabled)
	}
}

// TestTwitterAPIModeDoesNotCreateBrowserMaintenanceSchedule protects fresh API
// workers while the maintenance activity itself guards already-existing schedules.
func TestTwitterAPIModeDoesNotCreateBrowserMaintenanceSchedule(t *testing.T) {
	err := ensureTwitterMaintenanceSchedule(context.Background(), nil, &bootstrap.Deps{
		Cfg: &config.Config{TwitterAPI: config.TwitterAPIConfig{Enabled: true}},
	})
	require.NoError(t, err, "API mode must skip before using a Temporal client")
}
