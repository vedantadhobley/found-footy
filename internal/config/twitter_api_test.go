// TwitterAPI.io configuration tests keep opt-in selection and bounded replay settings worker-owned.
package config

import (
	"strings"
	"testing"
	"time"
)

// TestSocialDataRequiresExplicitLiveSelection keeps a key or a typo from authorizing a vendor switch.
func TestSocialDataRequiresExplicitLiveSelection(t *testing.T) {
	setValidWorkerEnvironment(t)
	t.Setenv("TWITTERAPI_IO_ENABLED", "true")
	t.Setenv("TWITTERAPI_IO_LIVE_WINDOWS_ENABLED", "true")
	t.Setenv("TWITTERAPI_IO_MIN_REQUEST_INTERVAL", "100ms")
	t.Setenv("TWITTERAPI_IO_API_KEY", "")
	t.Setenv("TWITTER_SEARCH_PROVIDER", "socialdata")
	t.Setenv("SOCIALDATA_API_KEY", "fixture-social-key")
	t.Setenv("SOCIALDATA_MIN_REQUEST_INTERVAL", "")
	cfg, err := LoadFor(BinaryWorker)
	if err != nil || cfg.TwitterAPI.LiveInterval() != 6*time.Second {
		t.Fatalf("expected dedicated default interval without an old-vendor key: %v", err)
	}
	for _, tc := range []struct{ key, value string }{
		{"TWITTER_SEARCH_PROVIDER", "typo"},
		{"TWITTERAPI_IO_LIVE_WINDOWS_ENABLED", "false"},
		{"TWITTERAPI_IO_ENABLED", "false"},
		{"SOCIALDATA_API_KEY", ""},
		{"SOCIALDATA_API_KEY", "bad secret"},
		{"SOCIALDATA_MIN_REQUEST_INTERVAL", "0s"},
	} {
		t.Run(tc.key, func(t *testing.T) {
			t.Setenv(tc.key, tc.value)
			_, err := LoadFor(BinaryWorker)
			if err == nil || strings.Contains(err.Error(), "bad secret") {
				t.Fatal("invalid selection must fail without echoing the key")
			}
		})
	}
}

// TestTwitterAPIDefaultsStayDisabled protects the no-credential startup path.
func TestTwitterAPIDefaultsStayDisabled(t *testing.T) {
	setValidWorkerEnvironment(t)
	for _, key := range []string{
		"TWITTERAPI_IO_ENABLED", "TWITTERAPI_IO_API_KEY", "TWITTERAPI_IO_REQUEST_TIMEOUT",
		"TWITTERAPI_IO_MIN_REQUEST_INTERVAL", "TWITTERAPI_IO_MAX_PAGES", "TWITTERAPI_IO_MAX_PAGE_ATTEMPTS",
		"TWITTERAPI_IO_LIVE_WINDOWS_ENABLED",
		"TWITTERAPI_IO_LIVE_SEARCH_MINUTES",
	} {
		t.Setenv(key, "")
	}
	cfg, err := LoadFor(BinaryWorker)
	if err != nil {
		t.Fatalf("LoadFor(worker): %v", err)
	}
	got := cfg.TwitterAPI
	if got.Enabled || got.LiveWindowsEnabled || len(got.LiveSearchMinutes) != 0 || got.APIKey != "" || got.RequestTimeout != 35*time.Second ||
		got.MinRequestInterval != 6*time.Second || got.MaxPages != 10 || got.MaxPageAttempts != 3 {
		t.Fatalf("TwitterAPI defaults differ from disabled, bounded settings")
	}
}

// TestTwitterLiveWindowsRequiresAPISelection prevents a new paid lane in browser mode.
func TestTwitterLiveWindowsRequiresAPISelection(t *testing.T) {
	setValidWorkerEnvironment(t)
	t.Setenv("TWITTERAPI_IO_ENABLED", "false")
	t.Setenv("TWITTERAPI_IO_LIVE_WINDOWS_ENABLED", "true")
	_, err := LoadFor(BinaryWorker)
	if err == nil || !strings.Contains(err.Error(), "TWITTERAPI_IO_LIVE_WINDOWS_ENABLED") {
		t.Fatalf("error = %v, want incompatible live-window selection", err)
	}
}

// TestTwitterAPIWorkerSelectionRequiresAKey rejects opt-in before external work.
func TestTwitterAPIWorkerSelectionRequiresAKey(t *testing.T) {
	setValidWorkerEnvironment(t)
	t.Setenv("TWITTERAPI_IO_ENABLED", "true")
	t.Setenv("TWITTERAPI_IO_API_KEY", "")
	_, err := LoadFor(BinaryWorker)
	if err == nil || !strings.Contains(err.Error(), "TWITTERAPI_IO_API_KEY") {
		t.Fatalf("error = %v, want missing API key", err)
	}
}

// TestTwitterAPIWorkerOverrides permits an explicitly configured request allowance.
func TestTwitterAPIWorkerOverrides(t *testing.T) {
	setValidWorkerEnvironment(t)
	t.Setenv("TWITTERAPI_IO_ENABLED", "true")
	t.Setenv("TWITTERAPI_IO_API_KEY", "unit-test-key")
	t.Setenv("TWITTERAPI_IO_REQUEST_TIMEOUT", "45s")
	t.Setenv("TWITTERAPI_IO_MIN_REQUEST_INTERVAL", "100ms")
	t.Setenv("TWITTERAPI_IO_MAX_PAGES", "2")
	t.Setenv("TWITTERAPI_IO_MAX_PAGE_ATTEMPTS", "2")
	cfg, err := LoadFor(BinaryWorker)
	if err != nil {
		t.Fatalf("LoadFor(worker): %v", err)
	}
	if !cfg.TwitterAPI.Enabled || cfg.TwitterAPI.RequestTimeout != 45*time.Second ||
		cfg.TwitterAPI.MinRequestInterval != 100*time.Millisecond || cfg.TwitterAPI.MaxPages != 2 ||
		cfg.TwitterAPI.MaxPageAttempts != 2 {
		t.Fatal("worker did not retain explicit API settings")
	}
}

// TestTwitterAPIRejectsUnboundedSettings checks enabled and historical-client configurations.
func TestTwitterAPIRejectsUnboundedSettings(t *testing.T) {
	for _, enabled := range []string{"false", "true"} {
		for _, tc := range []struct{ key, value string }{
			{"TWITTERAPI_IO_API_KEY", " unit-test-key"},
			{"TWITTERAPI_IO_API_KEY", "unit-test-key\n"},
			{"TWITTERAPI_IO_REQUEST_TIMEOUT", "0s"},
			{"TWITTERAPI_IO_REQUEST_TIMEOUT", "61s"},
			{"TWITTERAPI_IO_MIN_REQUEST_INTERVAL", "0s"},
			{"TWITTERAPI_IO_MAX_PAGES", "0"},
			{"TWITTERAPI_IO_MAX_PAGES", "11"},
			{"TWITTERAPI_IO_MAX_PAGE_ATTEMPTS", "0"},
			{"TWITTERAPI_IO_MAX_PAGE_ATTEMPTS", "4"},
		} {
			t.Run(enabled+"/"+tc.key+"/"+tc.value, func(t *testing.T) {
				setValidWorkerEnvironment(t)
				t.Setenv("TWITTERAPI_IO_ENABLED", enabled)
				t.Setenv("TWITTERAPI_IO_API_KEY", "unit-test-key")
				t.Setenv(tc.key, tc.value)
				_, err := LoadFor(BinaryWorker)
				if err == nil || !strings.Contains(err.Error(), tc.key) {
					t.Fatalf("error = %v, want invalid %s", err, tc.key)
				}
				if strings.Contains(err.Error(), "unit-test-key") {
					t.Fatal("validation error disclosed the API credential")
				}
			})
		}
	}
}

// TestTwitterAPIDisabledUnconfiguredIgnoresUnusedSettings keeps optional defaults inert.
func TestTwitterAPIDisabledUnconfiguredIgnoresUnusedSettings(t *testing.T) {
	setValidWorkerEnvironment(t)
	t.Setenv("TWITTERAPI_IO_ENABLED", "false")
	t.Setenv("TWITTERAPI_IO_API_KEY", "")
	t.Setenv("TWITTERAPI_IO_REQUEST_TIMEOUT", "0s")
	t.Setenv("TWITTERAPI_IO_MAX_PAGES", "0")
	if _, err := LoadFor(BinaryWorker); err != nil {
		t.Fatalf("disabled unconfigured adapter rejected unused settings: %v", err)
	}
}

// TestTwitterAPIEnvironmentIsWorkerOnly prevents unrelated processes parsing provider credentials.
func TestTwitterAPIEnvironmentIsWorkerOnly(t *testing.T) {
	setValidAPIEnvironment(t)
	t.Setenv("TWITTERAPI_IO_MAX_PAGES", "not-an-integer")
	if _, err := LoadFor(BinaryAPI); err != nil {
		t.Fatalf("API parsed worker-only provider settings: %v", err)
	}
	for binary := range binarySections {
		variables, err := variablesFor(binary)
		if err != nil {
			t.Fatalf("variablesFor(%s): %v", binary, err)
		}
		owns := false
		for _, variable := range variables {
			if variable == "TWITTERAPI_IO_API_KEY" {
				owns = true
			}
		}
		if owns != (binary == BinaryWorker) {
			t.Errorf("%s API-key ownership = %v", binary, owns)
		}
	}
	setValidWorkerEnvironment(t)
	if _, err := LoadFor(BinaryWorker); err == nil {
		t.Fatal("worker accepted malformed owned provider settings")
	}
}
