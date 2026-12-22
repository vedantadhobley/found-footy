// DiscoveryConfig owns the EventWorkflow tuning knobs — the values
// that were consts in internal/workflow/discovery.go through 2026-07-22.
// Moved here so operators can bump `DISCOVERY_MAX_ATTEMPTS=20` in prod
// without a rebuild, and so the audit surface exposes what's tunable.
//
// Consumed by EventWorkflow via the GetDiscoveryConfig activity
// (Temporal-determinism rule: workflows can't touch env directly).
// See internal/activity/discovery/activities.go for the accessor.
package config

import (
	"time"

	"github.com/vedantadhobley/found-footy/internal/contract/discovery"
)

// TwitterDiscoveryConfig separates new acquisition from browser cleanup and
// retained provider clients. The pointer distinguishes an omitted legacy switch
// from a supplied assertion; operator commands need no provider credentials.
type TwitterDiscoveryConfig struct {
	Mode             discovery.TwitterMode `env:"TWITTER_DISCOVERY_SOURCE"`
	LegacyAPIEnabled *bool                 `env:"TWITTERAPI_IO_ENABLED"`
}

// TwitterDiscoveryMode resolves legacy selection without making unset mean
// disabled. Unknown explicit modes remain unknown so callers can fail closed.
func (c *Config) TwitterDiscoveryMode() discovery.TwitterMode {
	if c.TwitterDiscovery.Mode != "" {
		return c.TwitterDiscovery.Mode
	}
	if c.TwitterAPI.Enabled || (c.TwitterDiscovery.LegacyAPIEnabled != nil && *c.TwitterDiscovery.LegacyAPIEnabled) {
		return discovery.TwitterAPI
	}
	return discovery.TwitterFirefox
}

// TwitterAPIEnabled selects new API acquisition, not retained-client lifetime.
func (c *Config) TwitterAPIEnabled() bool {
	return c.TwitterDiscoveryMode() == discovery.TwitterAPI
}

// BrowserDiscoveryEnabled controls new browser work independently of the Docker
// capability, which may remain enabled to release and reap old containers.
func (c *Config) BrowserDiscoveryEnabled() bool {
	return c.TwitterDiscoveryMode() == discovery.TwitterFirefox
}

// DiscoveryConfig — env-driven settings for EventWorkflow's
// per-event candidate collection cycle. Every field has an envDefault
// matched to what was hardcoded on 2026-07-22, EXCEPT MaxAttempts which
// bumps from 10 → 15 (decision 2026-07-23 user sign-off: multi-attempt
// coverage is load-bearing, some goal videos surface only 5-10 min
// after the initial burst — see decisions.md 2026-07-23 wall-clock
// design entry for evidence).
type DiscoveryConfig struct {
	// MaxAttempts is the number of usable rendered or explicit-empty
	// observations required per event. Default 15.
	MaxAttempts int `env:"DISCOVERY_MAX_ATTEMPTS" envDefault:"15"`

	// MaxUnavailableAttempts bounds browser/upstream probes that did not
	// produce a usable rendered or explicit-empty observation. Default 15,
	// giving a new workflow history at most 30 SearchTweets activity executions
	// without reducing its 15 usable-search budget. The per-event transport
	// fallback can add one static-service HTTP request inside an execution.
	MaxUnavailableAttempts int `env:"DISCOVERY_MAX_UNAVAILABLE_ATTEMPTS" envDefault:"15"`

	// AttemptSpacing — sleep between attempts. Default 60s per
	// twitter-search-query.md D5. Do not jitter — Twitter's search
	// response time (10-25s) already provides natural spacing variance.
	AttemptSpacing time.Duration `env:"DISCOVERY_ATTEMPT_SPACING" envDefault:"60s"`

	// MaxAgeMinutes retains its env/history name for compatibility. FF-091
	// uses it once as the lookback before event.first_seen_at (default 3);
	// old workflow histories still pass it as a moving relative age limit.
	MaxAgeMinutes int `env:"DISCOVERY_MAX_AGE_MINUTES" envDefault:"3"`

	// QueryTimeout — StartToCloseTimeout on a single SearchTweets
	// activity. T/c's typical /search finishes in 10-25s; this is a
	// hang-detection ceiling, not a normal-path budget. Default 2m.
	QueryTimeout time.Duration `env:"DISCOVERY_QUERY_TIMEOUT" envDefault:"2m"`
}
