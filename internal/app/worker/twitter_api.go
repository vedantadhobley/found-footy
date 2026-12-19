// Twitter discovery composition retains replay dependencies without enabling new browser traffic in API mode.
package worker

import (
	"fmt"
	"strings"

	discoveryactivity "github.com/vedantadhobley/found-footy/internal/activity/discovery"
	"github.com/vedantadhobley/found-footy/internal/bootstrap"
	"github.com/vedantadhobley/found-footy/internal/config"
	discoverycontract "github.com/vedantadhobley/found-footy/internal/contract/discovery"
	"github.com/vedantadhobley/found-footy/internal/infra/twitter"
	"github.com/vedantadhobley/found-footy/internal/infra/twitterapi"
)

// newTwitterAPIClient retains the source after disabling new API discovery so
// already-recorded API tasks can finish. Construction never calls the provider.
func newTwitterAPIClient(deps *bootstrap.Deps) (*twitterapi.Client, error) {
	if !deps.Cfg.TwitterAPI.Enabled && strings.TrimSpace(deps.Cfg.TwitterAPI.APIKey) == "" {
		return nil, nil
	}
	return twitterapi.NewClient(deps.Cfg.TwitterAPI, twitterapi.RegisterMetrics(deps.Metrics, deps.Log))
}

// configureTwitterDiscovery keeps source selection in recorded workflow config,
// not in the historical SearchTweets activity's implementation.
func configureTwitterDiscovery(acts *discoveryactivity.Activities, cfg *config.Config, browser *twitter.Client, api *twitterapi.Client) error {
	// Concrete nil pointers must not turn interface fields into non-nil sources.
	if browser != nil {
		acts.Twitter = browser
	}
	if api != nil {
		acts.TwitterAPI = api
	}
	acts.TwitterAPIEnabled = cfg.TwitterAPI.Enabled
	acts.TwitterAPIMaxPages = cfg.TwitterAPI.MaxPages
	acts.TwitterAPIMaxPageAttempts = cfg.TwitterAPI.MaxPageAttempts
	acts.TwitterAPIRequestTimeout = cfg.TwitterAPI.RequestTimeout
	acts.TwitterAPIInterval = cfg.TwitterAPI.MinRequestInterval
	acts.TwitterLivePolicy = nil
	if cfg.TwitterAPI.LiveWindowsEnabled {
		policy := discoverycontract.DefaultTwitterLivePolicy(cfg.TwitterAPI.MinRequestInterval, cfg.TwitterAPI.RequestTimeout)
		if len(cfg.TwitterAPI.LiveSearchMinutes) > 0 {
			var err error
			policy, err = discoverycontract.ScheduledTwitterLivePolicy(cfg.TwitterAPI.LiveSearchMinutes, cfg.TwitterAPI.MinRequestInterval, cfg.TwitterAPI.RequestTimeout)
			if err != nil {
				return fmt.Errorf("configure Twitter live-search schedule: %w", err)
			}
			// Propose the measured rule only for fresh discoveries. Recorded
			// activity results and the operation's durable policy win on recovery.
			policy.GuardedFinalCutoff = policy.SupportsGuardedFinalCutoff()
			policy.ESPNFinalCutoff = policy.GuardedFinalCutoff
		}
		policy.MaxPages = cfg.TwitterAPI.MaxPages
		policy.MaxPageAttempts = cfg.TwitterAPI.MaxPageAttempts
		acts.TwitterLivePolicy = &policy
	}
	acts.FleetEnabled = browserDiscoveryFleetEnabled(cfg)
	return nil
}

// browserDiscoveryFleetEnabled suppresses new provisioning in API mode while
// leaving the configured fleet adapter available for recorded legacy cleanup.
func browserDiscoveryFleetEnabled(cfg *config.Config) bool {
	return cfg.FirefoxFleet.Enabled && !cfg.TwitterAPI.Enabled
}
