// Explicit route composition tests keep X selection separate from ESPN and
// preserve adapters needed by previously recorded histories.
package worker

import (
	"context"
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

// TestExplicitTwitterRoutesRetainDrainAdapters verifies each selector with
// independent ESPN enablement and already-configured browser/API dependencies.
func TestExplicitTwitterRoutesRetainDrainAdapters(t *testing.T) {
	for _, mode := range []discoverycontract.TwitterMode{discoverycontract.TwitterDisabled, discoverycontract.TwitterAPI, discoverycontract.TwitterFirefox} {
		for _, espn := range []bool{false, true} {
			t.Run(string(mode)+map[bool]string{false: "/no-espn", true: "/espn"}[espn], func(t *testing.T) {
				cfg := &config.Config{
					TwitterDiscovery: config.TwitterDiscoveryConfig{Mode: mode},
					TwitterAPI: config.TwitterAPIConfig{
						Provider:           discoverycontract.TwitterProviderSocialData,
						LiveWindowsEnabled: true, RequestTimeout: 35 * time.Second,
						SocialDataInterval: 6 * time.Second, MaxPages: 10, MaxPageAttempts: 3,
					},
					FirefoxFleet: config.FirefoxFleetConfig{Enabled: true},
				}
				browser, api := &twitter.Client{}, &twitterapi.Client{}
				acts := &discoveryactivity.Activities{ESPNEnabled: espn}
				require.NoError(t, configureTwitterDiscovery(acts, cfg, browser, twitterSources{discoverycontract.TwitterProviderSocialData: api}))
				require.Same(t, browser, acts.Twitter)
				require.Same(t, api, acts.TwitterSources[discoverycontract.TwitterProviderSocialData])
				require.Equal(t, mode, acts.TwitterRoute.Mode)
				require.Equal(t, discoverycontract.TwitterRouteVersion, acts.TwitterRoute.Version)
				require.Equal(t, mode == discoverycontract.TwitterAPI, acts.TwitterAPIEnabled)
				require.Equal(t, mode == discoverycontract.TwitterFirefox, acts.FleetEnabled)
				require.Equal(t, espn, acts.ESPNEnabled)
				require.True(t, cfg.FirefoxFleet.Enabled, "cleanup capability must survive new-source selection")
				if mode == discoverycontract.TwitterAPI {
					require.Equal(t, discoverycontract.TwitterProviderSocialData, acts.TwitterRoute.Provider)
					require.NotNil(t, acts.TwitterLivePolicy)
				} else {
					require.Empty(t, acts.TwitterRoute.Provider)
					require.Nil(t, acts.TwitterLivePolicy, "non-API selection must not propose new live work")
				}
			})
		}
	}
}

// TestTwitterRouteCompositionRejectsInvalidExplicitMode prevents direct
// composition from turning invalid configuration into legacy browser fallback.
func TestTwitterRouteCompositionRejectsInvalidExplicitMode(t *testing.T) {
	for _, mode := range []discoverycontract.TwitterMode{"typo", discoverycontract.TwitterFirefox} {
		acts := &discoveryactivity.Activities{}
		err := configureTwitterDiscovery(acts, &config.Config{
			TwitterDiscovery: config.TwitterDiscoveryConfig{Mode: mode},
		}, nil, nil)
		require.Error(t, err)
		require.Nil(t, acts.TwitterRoute)
	}
	acts := &discoveryactivity.Activities{}
	require.NoError(t, configureTwitterDiscovery(acts, &config.Config{
		TwitterDiscovery: config.TwitterDiscoveryConfig{Mode: discoverycontract.TwitterAPI},
	}, nil, nil))
	require.Equal(t, discoverycontract.TwitterProviderIO, acts.TwitterRoute.Provider)
	require.NoError(t, configureTwitterDiscovery(acts, &config.Config{}, nil, nil))
	require.Nil(t, acts.TwitterRoute, "legacy mode must not retain an explicit proposal")
}

// TestExplicitNonBrowserRoutesSkipMaintenance keeps schedule creation inert
// before a Temporal client is needed, including disabled mode with drain capability.
func TestExplicitNonBrowserRoutesSkipMaintenance(t *testing.T) {
	for _, mode := range []discoverycontract.TwitterMode{discoverycontract.TwitterDisabled, discoverycontract.TwitterAPI} {
		cfg := &config.Config{
			TwitterDiscovery: config.TwitterDiscoveryConfig{Mode: mode},
			FirefoxFleet:     config.FirefoxFleetConfig{Enabled: true},
		}
		require.NoError(t, ensureTwitterMaintenanceSchedule(context.Background(), nil, &bootstrap.Deps{Cfg: cfg}))
	}
}

// TestExplicitModesGateLegacyWarmup prevents the old poller from creating
// event-only containers for an operation-scoped search.
func TestExplicitModesGateLegacyWarmup(t *testing.T) {
	for _, mode := range []discoverycontract.TwitterMode{"", discoverycontract.TwitterDisabled, discoverycontract.TwitterAPI, discoverycontract.TwitterFirefox} {
		reg := &footballRegistration{}
		cfg := &config.Config{
			TwitterDiscovery: config.TwitterDiscoveryConfig{Mode: mode},
			FirefoxFleet:     config.FirefoxFleetConfig{Enabled: true},
		}
		registerLegacyFootball(reg, cfg, nil, nil, nil)
		require.Len(t, reg.activities, 2)
		monitor := reg.activities[1].(*monitoractivity.Activities)
		require.Equal(t, mode == "", monitor.FleetEnabled)
	}
}

// TestAPISelectionBuildsSourcesWithoutLegacySwitch makes the new selector alone
// sufficient for composition while disabled mode retains configured drain clients.
func TestAPISelectionBuildsSourcesWithoutLegacySwitch(t *testing.T) {
	for _, mode := range []discoverycontract.TwitterMode{discoverycontract.TwitterAPI, discoverycontract.TwitterDisabled} {
		cfg := &config.Config{
			TwitterDiscovery: config.TwitterDiscoveryConfig{Mode: mode},
			TwitterAPI: config.TwitterAPIConfig{
				APIKey: "fixture-key", RequestTimeout: 35 * time.Second,
				MinRequestInterval: 6 * time.Second, MaxPages: 10, MaxPageAttempts: 3,
			},
		}
		sources, err := newTwitterSources(&bootstrap.Deps{Cfg: cfg, Metrics: metrics.New(), Log: &logging.TestEmitter{}})
		require.NoError(t, err)
		require.NotNil(t, sources[discoverycontract.TwitterProviderIO])
	}
}
