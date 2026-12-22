// Route selection tests distinguish explicit modes from legacy flags without
// loading provider credentials into operator commands.
package config

import (
	"os"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/vedantadhobley/found-footy/internal/contract/discovery"
)

// TestTwitterDiscoverySelection makes API mode independent of the old switch
// while preserving legacy selection only when the new selector is absent.
func TestTwitterDiscoverySelection(t *testing.T) {
	for _, tc := range []struct {
		name, mode, legacy string
		fleet              bool
		want               discovery.TwitterMode
	}{
		{name: "legacy browser", want: discovery.TwitterFirefox},
		{name: "legacy API", legacy: "true", want: discovery.TwitterAPI},
		{name: "disabled", mode: "disabled", want: discovery.TwitterDisabled},
		{name: "disabled draining fleet", mode: "disabled", fleet: true, legacy: "false", want: discovery.TwitterDisabled},
		{name: "API without legacy flag", mode: "api", want: discovery.TwitterAPI},
		{name: "API with assertion", mode: "api", legacy: "true", want: discovery.TwitterAPI},
		{name: "API draining fleet", mode: "api", fleet: true, want: discovery.TwitterAPI},
		{name: "Firefox", mode: "firefox", fleet: true, want: discovery.TwitterFirefox},
	} {
		t.Run(tc.name, func(t *testing.T) {
			setValidWorkerEnvironment(t)
			unsetTwitterSelector(t)
			t.Setenv("TWITTERAPI_IO_ENABLED", tc.legacy)
			t.Setenv("TWITTERAPI_IO_API_KEY", "fixture-key")
			if tc.mode != "" {
				t.Setenv("TWITTER_DISCOVERY_SOURCE", tc.mode)
			}
			if tc.fleet {
				t.Setenv("FIREFOXFLEET_ENABLED", "true")
			}
			cfg, err := LoadFor(BinaryWorker)
			require.NoError(t, err)
			require.Equal(t, tc.want, cfg.TwitterDiscoveryMode())
			require.Equal(t, tc.want == discovery.TwitterAPI, cfg.TwitterAPIEnabled())
			require.Equal(t, tc.want == discovery.TwitterFirefox, cfg.BrowserDiscoveryEnabled())
		})
	}
}

// TestTwitterDiscoveryRejectsContradictions prevents a typo, an empty setting,
// or a legacy assertion from silently selecting browser acquisition.
func TestTwitterDiscoveryRejectsContradictions(t *testing.T) {
	for _, tc := range []struct{ mode, legacy, want string }{
		{mode: "", want: "must not be empty"},
		{mode: "unknown", want: "TWITTER_DISCOVERY_SOURCE"},
		{mode: "API", want: "TWITTER_DISCOVERY_SOURCE"},
		{mode: " api ", want: "TWITTER_DISCOVERY_SOURCE"},
		{mode: "disabled", legacy: "true", want: "contradicts"},
		{mode: "firefox", legacy: "true", want: "contradicts"},
		{mode: "api", legacy: "false", want: "contradicts"},
		{mode: "firefox", want: "requires FIREFOXFLEET_ENABLED"},
	} {
		for _, binary := range []Binary{BinaryWorker, BinaryOps} {
			t.Run(string(binary)+"/"+tc.mode+"/"+tc.legacy, func(t *testing.T) {
				setValidWorkerEnvironment(t)
				t.Setenv("TWITTER_DISCOVERY_SOURCE", tc.mode)
				t.Setenv("TWITTERAPI_IO_ENABLED", tc.legacy)
				t.Setenv("TWITTERAPI_IO_API_KEY", "fixture-key")
				_, err := LoadFor(binary)
				require.ErrorContains(t, err, tc.want)
			})
		}
	}
}

// TestTwitterDiscoveryScopesAPISettings keeps a saved live policy inert while
// configured clients remain available to drain previously recorded API work.
func TestTwitterDiscoveryScopesAPISettings(t *testing.T) {
	for _, mode := range []string{"disabled", "firefox"} {
		t.Run(mode, func(t *testing.T) {
			setValidWorkerEnvironment(t)
			t.Setenv("TWITTER_DISCOVERY_SOURCE", mode)
			t.Setenv("TWITTERAPI_IO_ENABLED", "false")
			t.Setenv("FIREFOXFLEET_ENABLED", "true")
			t.Setenv("TWITTER_SEARCH_PROVIDER", "socialdata")
			t.Setenv("SOCIALDATA_API_KEY", "fixture-social-key")
			t.Setenv("TWITTERAPI_IO_LIVE_WINDOWS_ENABLED", "true")
			cfg, err := LoadFor(BinaryWorker)
			require.NoError(t, err)
			require.False(t, cfg.TwitterAPIEnabled())
			require.Equal(t, "fixture-social-key", cfg.TwitterAPI.SocialDataKey)
		})
	}
	setValidWorkerEnvironment(t)
	t.Setenv("TWITTER_DISCOVERY_SOURCE", "api")
	t.Setenv("TWITTERAPI_IO_ENABLED", "")
	t.Setenv("TWITTER_SEARCH_PROVIDER", "socialdata")
	t.Setenv("SOCIALDATA_API_KEY", "fixture-social-key")
	t.Setenv("TWITTERAPI_IO_LIVE_WINDOWS_ENABLED", "true")
	cfg, err := LoadFor(BinaryWorker)
	require.NoError(t, err)
	require.True(t, cfg.TwitterAPIEnabled())
}

// TestTwitterDiscoveryOpsLoadsOnlySelection makes provider parsing unrelated to
// deciding whether an operator replay may pre-provision a browser.
func TestTwitterDiscoveryOpsLoadsOnlySelection(t *testing.T) {
	setValidWorkerEnvironment(t)
	unsetTwitterSelector(t)
	t.Setenv("TWITTERAPI_IO_ENABLED", "true")
	t.Setenv("TWITTERAPI_IO_REQUEST_TIMEOUT", "not-a-duration")
	t.Setenv("TWITTERAPI_IO_API_KEY", "must-not-load")
	t.Setenv("TWITTER_SEARCH_PROVIDER", "not-a-provider")
	t.Setenv("DISCOVERY_MAX_ATTEMPTS", "not-a-number")
	cfg, err := LoadFor(BinaryOps)
	require.NoError(t, err)
	require.True(t, cfg.TwitterAPIEnabled())
	require.False(t, cfg.BrowserDiscoveryEnabled())
	require.Equal(t, TwitterAPIConfig{}, cfg.TwitterAPI)
	require.Equal(t, DiscoveryConfig{}, cfg.Discovery)
	variables, err := variablesFor(BinaryOps)
	require.NoError(t, err)
	require.Contains(t, variables, "TWITTER_DISCOVERY_SOURCE")
	require.Contains(t, variables, "TWITTERAPI_IO_ENABLED")
	require.NotContains(t, variables, "TWITTERAPI_IO_API_KEY")
	require.NotContains(t, variables, "TWITTER_SEARCH_PROVIDER")
}

// unsetTwitterSelector preserves a true omission even when the test runner's
// environment contains an explicit selector.
func unsetTwitterSelector(t *testing.T) {
	t.Helper()
	t.Setenv("TWITTER_DISCOVERY_SOURCE", "")
	require.NoError(t, os.Unsetenv("TWITTER_DISCOVERY_SOURCE"))
}
