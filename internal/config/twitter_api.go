// API search settings retain existing rollout switches but isolate each vendor's account.
package config

import (
	"time"

	"github.com/vedantadhobley/found-footy/internal/contract/discovery"
)

// TwitterAPIConfig keeps credentials outside workflow histories. Request pacing,
// page limits and retries are enforced by the durable discovery caller.
type TwitterAPIConfig struct {
	Provider           discovery.TwitterProvider `env:"TWITTER_SEARCH_PROVIDER"`
	SocialDataKey      string                    `env:"SOCIALDATA_API_KEY"`
	SocialDataInterval time.Duration             `env:"SOCIALDATA_MIN_REQUEST_INTERVAL" envDefault:"6s"`
	Enabled            bool                      `env:"TWITTERAPI_IO_ENABLED" envDefault:"false"`
	LiveWindowsEnabled bool                      `env:"TWITTERAPI_IO_LIVE_WINDOWS_ENABLED" envDefault:"false"`
	LiveSearchMinutes  MinuteOffsets             `env:"TWITTERAPI_IO_LIVE_SEARCH_MINUTES"`
	APIKey             string                    `env:"TWITTERAPI_IO_API_KEY"`
	RequestTimeout     time.Duration             `env:"TWITTERAPI_IO_REQUEST_TIMEOUT" envDefault:"35s"`
	MinRequestInterval time.Duration             `env:"TWITTERAPI_IO_MIN_REQUEST_INTERVAL" envDefault:"6s"`
	MaxPages           int                       `env:"TWITTERAPI_IO_MAX_PAGES" envDefault:"10"`
	MaxPageAttempts    int                       `env:"TWITTERAPI_IO_MAX_PAGE_ATTEMPTS" envDefault:"3"`
}

// LiveInterval prevents a vendor switch from inheriting a different account's paid tier.
func (cfg TwitterAPIConfig) LiveInterval() time.Duration {
	if cfg.Provider == discovery.TwitterProviderSocialData {
		return cfg.SocialDataInterval
	}
	return cfg.MinRequestInterval
}
