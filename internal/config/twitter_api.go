// TwitterAPI.io settings separate paid search admission from the retained browser service.
package config

import "time"

// TwitterAPIConfig keeps credentials outside workflow histories. Request pacing,
// page limits and retries are enforced by the durable discovery caller.
type TwitterAPIConfig struct {
	Enabled            bool          `env:"TWITTERAPI_IO_ENABLED" envDefault:"false"`
	LiveWindowsEnabled bool          `env:"TWITTERAPI_IO_LIVE_WINDOWS_ENABLED" envDefault:"false"`
	LiveSearchMinutes  MinuteOffsets `env:"TWITTERAPI_IO_LIVE_SEARCH_MINUTES"`
	APIKey             string        `env:"TWITTERAPI_IO_API_KEY"`
	RequestTimeout     time.Duration `env:"TWITTERAPI_IO_REQUEST_TIMEOUT" envDefault:"35s"`
	MinRequestInterval time.Duration `env:"TWITTERAPI_IO_MIN_REQUEST_INTERVAL" envDefault:"6s"`
	MaxPages           int           `env:"TWITTERAPI_IO_MAX_PAGES" envDefault:"10"`
	MaxPageAttempts    int           `env:"TWITTERAPI_IO_MAX_PAGE_ATTEMPTS" envDefault:"3"`
}
