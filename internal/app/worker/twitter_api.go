// Twitter discovery composition retains replay dependencies without enabling new browser traffic in API mode.
package worker

import (
	"fmt"

	discoveryactivity "github.com/vedantadhobley/found-footy/internal/activity/discovery"
	"github.com/vedantadhobley/found-footy/internal/bootstrap"
	"github.com/vedantadhobley/found-footy/internal/config"
	discoverycontract "github.com/vedantadhobley/found-footy/internal/contract/discovery"
	"github.com/vedantadhobley/found-footy/internal/infra/twitter"
	"github.com/vedantadhobley/found-footy/internal/infra/twitterapi"
)

// twitterSources is keyed by pinned vendor, not preference or failover order.
type twitterSources map[discoverycontract.TwitterProvider]discoveryactivity.TwitterPageSource

// newTwitterSources keeps configured vendors available to drain retained work.
// Client construction never makes a request or grants permission to search.
func newTwitterSources(deps *bootstrap.Deps) (twitterSources, error) {
	cfg := deps.Cfg.TwitterAPI
	if !cfg.Enabled && cfg.APIKey == "" && cfg.SocialDataKey == "" {
		return nil, nil
	}
	if !cfg.Provider.Valid() {
		return nil, fmt.Errorf("invalid Twitter search provider")
	}
	ins := twitterapi.RegisterMetrics(deps.Metrics, deps.Log)
	sources := make(twitterSources)
	for _, vendor := range []discoverycontract.TwitterProvider{discoverycontract.TwitterProviderIO, discoverycontract.TwitterProviderSocialData} {
		configured := vendor == discoverycontract.TwitterProviderIO && cfg.APIKey != "" ||
			vendor == discoverycontract.TwitterProviderSocialData && cfg.SocialDataKey != ""
		if !configured {
			continue
		}
		clientCfg := cfg
		clientCfg.Provider = vendor
		client, err := twitterapi.NewClient(clientCfg, ins)
		if err != nil {
			return nil, fmt.Errorf("configure %s: %w", vendor, err)
		}
		sources[vendor] = client
	}
	if cfg.Enabled && sources[cfg.Provider.Effective()] == nil {
		return nil, fmt.Errorf("selected Twitter search provider is not configured")
	}
	return sources, nil
}

// configureTwitterDiscovery keeps source selection in recorded workflow config,
// not in the historical SearchTweets activity's implementation.
func configureTwitterDiscovery(acts *discoveryactivity.Activities, cfg *config.Config, browser *twitter.Client, sources twitterSources) error {
	// Concrete nil pointers must not turn interface fields into non-nil sources.
	if browser != nil {
		acts.Twitter = browser
	}
	acts.TwitterSources = sources
	acts.TwitterAPIEnabled = cfg.TwitterAPI.Enabled
	acts.TwitterAPIMaxPages = cfg.TwitterAPI.MaxPages
	acts.TwitterAPIMaxPageAttempts = cfg.TwitterAPI.MaxPageAttempts
	acts.TwitterAPIRequestTimeout = cfg.TwitterAPI.RequestTimeout
	acts.TwitterAPIInterval = cfg.TwitterAPI.MinRequestInterval
	acts.TwitterLivePolicy = nil
	if cfg.TwitterAPI.LiveWindowsEnabled {
		interval := cfg.TwitterAPI.LiveInterval()
		policy := discoverycontract.DefaultTwitterLivePolicy(interval, cfg.TwitterAPI.RequestTimeout)
		if len(cfg.TwitterAPI.LiveSearchMinutes) > 0 {
			var err error
			policy, err = discoverycontract.ScheduledTwitterLivePolicy(cfg.TwitterAPI.LiveSearchMinutes, interval, cfg.TwitterAPI.RequestTimeout)
			if err != nil {
				return fmt.Errorf("configure Twitter live-search schedule: %w", err)
			}
		}
		if cfg.TwitterAPI.Provider.Effective() != discoverycontract.TwitterProviderIO {
			policy.Provider = cfg.TwitterAPI.Provider
		}
		// Only propose measured rules for fresh discoveries. Saved policy wins on recovery.
		policy.GuardedFinalCutoff = policy.SupportsGuardedFinalCutoff()
		policy.ESPNFinalCutoff = policy.GuardedFinalCutoff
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
