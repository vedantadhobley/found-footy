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
	discoverycontract "github.com/vedantadhobley/found-footy/internal/contract/discovery"
	"github.com/vedantadhobley/found-footy/internal/infra/twitter"
	"github.com/vedantadhobley/found-footy/internal/infra/twitterapi"
	"github.com/vedantadhobley/found-footy/internal/observability/logging"
	"github.com/vedantadhobley/found-footy/internal/observability/metrics"
)

// TestTwitterAPIClientConstructionRetainsHistoricalDependencies makes source
// construction independent from the new-discovery switch and provider health.
func TestTwitterAPIClientConstructionRetainsHistoricalDependencies(t *testing.T) {
	sources, err := newTwitterSources(&bootstrap.Deps{Cfg: &config.Config{}})
	require.NoError(t, err)
	require.Nil(t, sources, "unconfigured disabled source must touch no dependencies")
	for _, enabled := range []bool{false, true} {
		deps := &bootstrap.Deps{
			Cfg: &config.Config{TwitterAPI: config.TwitterAPIConfig{
				Enabled: enabled, APIKey: "unit-test-key", RequestTimeout: 35 * time.Second,
				MinRequestInterval: 6 * time.Second, MaxPages: 10, MaxPageAttempts: 3,
			}},
			Metrics: metrics.New(), Log: &logging.TestEmitter{},
		}
		sources, err := newTwitterSources(deps)
		require.NoError(t, err)
		client := sources[discoverycontract.TwitterProviderIO]
		require.NotNil(t, client)
		require.Len(t, client.AccountID(), 64)
		require.NotContains(t, client.AccountID(), "unit-test-key")
	}
}

// TestTwitterSourcesPinVendorAndPacing keeps the historical account usable but out of new searches.
func TestTwitterSourcesPinVendorAndPacing(t *testing.T) {
	cfg := &config.Config{TwitterAPI: config.TwitterAPIConfig{
		Enabled: true, LiveWindowsEnabled: true, Provider: discoverycontract.TwitterProviderSocialData,
		APIKey: "fixture-key", SocialDataKey: "fixture-key", RequestTimeout: 35 * time.Second,
		SocialDataInterval: 6 * time.Second, MinRequestInterval: 100 * time.Millisecond,
		LiveSearchMinutes: config.MinuteOffsets{0, 1, 2, 4, 6, 9, 12, 16, 20}, MaxPages: 10, MaxPageAttempts: 3,
	}, FirefoxFleet: config.FirefoxFleetConfig{Enabled: true}}
	deps := &bootstrap.Deps{Cfg: cfg, Metrics: metrics.New(), Log: &logging.TestEmitter{}}
	sources, err := newTwitterSources(deps)
	require.NoError(t, err)
	require.Len(t, sources, 2)
	legacy := sources[discoverycontract.TwitterProviderIO]
	social := sources[discoverycontract.TwitterProviderSocialData]
	require.NotEqual(t, legacy.AccountID(), social.AccountID())
	acts := &discoveryactivity.Activities{}
	require.NoError(t, configureTwitterDiscovery(acts, cfg, nil, sources))
	out, err := acts.GetDiscoveryConfig(context.Background(), discoveryactivity.GetDiscoveryConfigInput{})
	require.NoError(t, err)
	require.True(t, out.TwitterAPIEnabled)
	require.False(t, out.FleetEnabled)
	require.Equal(t, 100*time.Millisecond, out.TwitterAPIInterval)
	require.Equal(t, discoverycontract.TwitterProviderSocialData, out.TwitterLivePolicy.Provider)
	require.Equal(t, 6*time.Second, out.TwitterLivePolicy.RequestInterval)
	require.False(t, out.TwitterLivePolicy.GuardedFinalCutoff)
	require.False(t, out.TwitterLivePolicy.ESPNFinalCutoff)
	raw, err := json.Marshal(out)
	require.NoError(t, err)
	require.NotContains(t, string(raw), "fixture-key")
	require.NotContains(t, string(raw), social.AccountID())
	require.NotContains(t, string(raw), legacy.AccountID())
}

// TestTwitterLiveWiringPinsNonsecretDefaultOffPolicy keeps local opt-in independent from old histories.
func TestTwitterLiveWiringPinsNonsecretDefaultOffPolicy(t *testing.T) {
	cfg := &config.Config{TwitterAPI: config.TwitterAPIConfig{
		Enabled: true, RequestTimeout: 35 * time.Second, MinRequestInterval: 100 * time.Millisecond,
		MaxPages: 10, MaxPageAttempts: 3,
	}}
	acts := &discoveryactivity.Activities{}
	require.NoError(t, configureTwitterDiscovery(acts, cfg, nil, nil))
	require.Nil(t, acts.TwitterLivePolicy)
	cfg.TwitterAPI.LiveWindowsEnabled = true
	require.NoError(t, configureTwitterDiscovery(acts, cfg, nil, nil))
	require.NotNil(t, acts.TwitterLivePolicy)
	require.NoError(t, acts.TwitterLivePolicy.Validate())
	require.Equal(t, time.Minute, acts.TwitterLivePolicy.Overlap)
	require.Equal(t, 15*time.Minute, acts.TwitterLivePolicy.CollectionDuration)
	require.Equal(t, 3*time.Minute, acts.TwitterLivePolicy.CatchupDelay)
	require.Equal(t, 165, acts.TwitterLivePolicy.MaxRequests)
	require.Nil(t, acts.TwitterLivePolicy.ScheduleMinutes)
	require.False(t, acts.TwitterLivePolicy.GuardedFinalCutoff)
	require.Zero(t, acts.TwitterLivePolicy.RetryCooldown)
	out, err := acts.GetDiscoveryConfig(context.Background(), discoveryactivity.GetDiscoveryConfigInput{})
	require.NoError(t, err)
	require.Equal(t, acts.TwitterLivePolicy, out.TwitterLivePolicy)
	// Reconfiguration cannot accidentally retain a previously enabled pointer.
	cfg.TwitterAPI.LiveWindowsEnabled = false
	require.NoError(t, configureTwitterDiscovery(acts, cfg, nil, nil))
	require.Nil(t, acts.TwitterLivePolicy)
}

// TestTwitterLiveWiringBuildsIndependentScheduledPolicy protects startup ownership and recorded nonsecret policy.
func TestTwitterLiveWiringBuildsIndependentScheduledPolicy(t *testing.T) {
	minutes := config.MinuteOffsets{0, 1, 2, 4, 6, 9, 12, 16, 20}
	cfg := &config.Config{TwitterAPI: config.TwitterAPIConfig{
		Enabled: true, LiveWindowsEnabled: true, LiveSearchMinutes: minutes,
		RequestTimeout: 35 * time.Second, MinRequestInterval: 100 * time.Millisecond,
		MaxPages: 7, MaxPageAttempts: 2,
	}}
	acts := &discoveryactivity.Activities{}
	require.NoError(t, configureTwitterDiscovery(acts, cfg, nil, nil))
	require.NotNil(t, acts.TwitterLivePolicy)
	require.NoError(t, acts.TwitterLivePolicy.Validate())
	require.Equal(t, []int(minutes), acts.TwitterLivePolicy.ScheduleMinutes)
	require.True(t, acts.TwitterLivePolicy.GuardedFinalCutoff)
	require.True(t, acts.TwitterLivePolicy.ESPNFinalCutoff)
	require.Equal(t, time.Minute, acts.TwitterLivePolicy.RetryCooldown)
	require.Equal(t, 7, acts.TwitterLivePolicy.MaxPages)
	require.Equal(t, 2, acts.TwitterLivePolicy.MaxPageAttempts)
	out, err := acts.GetDiscoveryConfig(context.Background(), discoveryactivity.GetDiscoveryConfigInput{})
	require.NoError(t, err)
	require.Equal(t, acts.TwitterLivePolicy, out.TwitterLivePolicy)
	cfg.TwitterAPI.LiveSearchMinutes[1] = 3
	require.Equal(t, 1, acts.TwitterLivePolicy.ScheduleMinutes[1], "config cannot mutate the composed policy")
	acts.TwitterLivePolicy.ScheduleMinutes[2] = 5
	require.Equal(t, 2, cfg.TwitterAPI.LiveSearchMinutes[2], "policy cannot mutate its startup source")
	cfg.TwitterAPI.LiveSearchMinutes = config.MinuteOffsets{0, 1, 2, 4, 6, 9, 12, 15, 20}
	require.NoError(t, configureTwitterDiscovery(acts, cfg, nil, nil))
	require.False(t, acts.TwitterLivePolicy.GuardedFinalCutoff, "an unmeasured cadence keeps full catch-up")
	require.False(t, acts.TwitterLivePolicy.ESPNFinalCutoff)
	cfg.TwitterAPI.LiveWindowsEnabled = false
	require.NoError(t, configureTwitterDiscovery(acts, cfg, nil, nil))
	require.Nil(t, acts.TwitterLivePolicy, "disabling new policy must clear earlier composition")
}

// TestTwitterLiveScheduleRemainsInertWithoutOptIn prevents a configured CSV from enabling paid discovery.
func TestTwitterLiveScheduleRemainsInertWithoutOptIn(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		cfg := &config.Config{TwitterAPI: config.TwitterAPIConfig{
			Enabled: enabled, LiveSearchMinutes: config.MinuteOffsets{0, 15},
		}}
		acts := &discoveryactivity.Activities{}
		require.NoError(t, configureTwitterDiscovery(acts, cfg, nil, nil))
		require.Nil(t, acts.TwitterLivePolicy)
		require.Equal(t, enabled, acts.TwitterAPIEnabled)
	}
}

// TestTwitterLiveWiringRejectsInvalidSchedule refuses fallback even when callers bypass startup validation.
func TestTwitterLiveWiringRejectsInvalidSchedule(t *testing.T) {
	cfg := &config.Config{TwitterAPI: config.TwitterAPIConfig{
		Enabled: true, LiveWindowsEnabled: true, LiveSearchMinutes: config.MinuteOffsets{0, 14},
		RequestTimeout: 35 * time.Second, MinRequestInterval: 100 * time.Millisecond,
		MaxPages: 10, MaxPageAttempts: 3,
	}}
	prior := discoverycontract.DefaultTwitterLivePolicy(time.Second, time.Second)
	acts := &discoveryactivity.Activities{TwitterLivePolicy: &prior}
	require.ErrorContains(t, configureTwitterDiscovery(acts, cfg, nil, nil), "configure Twitter live-search schedule")
	require.Nil(t, acts.TwitterLivePolicy, "failed composition must not retain an old policy")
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
		require.NoError(t, configureTwitterDiscovery(acts, cfg, browser, twitterSources{discoverycontract.TwitterProviderIO: api}))
		require.Same(t, browser, acts.Twitter)
		require.Same(t, api, acts.TwitterSources[discoverycontract.TwitterProviderIO])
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
	require.NoError(t, configureTwitterDiscovery(acts, &config.Config{}, nil, nil))
	require.Nil(t, acts.Twitter)
	require.Nil(t, acts.TwitterSources)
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
