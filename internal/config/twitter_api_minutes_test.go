// Elapsed-minute schedule tests protect strict CSV parsing, worker-only ownership, and disabled-policy compatibility.
package config

import (
	"os"
	"reflect"
	"strings"
	"testing"
)

// TestMinuteOffsetsUnmarshalText normalizes only surrounding spaces and preserves explicit minute values.
func TestMinuteOffsetsUnmarshalText(t *testing.T) {
	for _, tc := range []struct {
		name, text string
		want       MinuteOffsets
	}{
		{name: "empty"},
		{name: "spaces", text: " \t\n "},
		{name: "minimal", text: "0,15", want: MinuteOffsets{0, 15}},
		{name: "spaced", text: " 0, 1, 2, 4, 6, 9, 12, 16, 20 ", want: MinuteOffsets{0, 1, 2, 4, 6, 9, 12, 16, 20}},
		{name: "leading-zero", text: "00,01,15", want: MinuteOffsets{0, 1, 15}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := MinuteOffsets{7}
			if err := got.UnmarshalText([]byte(tc.text)); err != nil {
				t.Fatalf("UnmarshalText: %v", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("minutes = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestMinuteOffsetsRejectMalformedCSV keeps invalid syntax from partially replacing an earlier parsed value.
func TestMinuteOffsetsRejectMalformedCSV(t *testing.T) {
	for _, text := range []string{
		",", ",0,15", "0,15,", "0,,15", "0, ,15", "0,+1,15", "-0,15", "0,-1,15",
		"0,1.0,15", "0,1e1,15", "0,1 2,15", "0,one,15", "0,١,15", "0,0x10,20",
		"0," + strings.Repeat("9", 100),
	} {
		t.Run(text, func(t *testing.T) {
			got := MinuteOffsets{0, 15}
			if err := got.UnmarshalText([]byte(text)); err == nil {
				t.Fatal("malformed minute CSV was accepted")
			}
			if !reflect.DeepEqual(got, MinuteOffsets{0, 15}) {
				t.Fatalf("failed parsing partially changed prior minutes: %v", got)
			}
		})
	}
}

// TestTwitterLiveScheduleEmptyKeepsFixedCadence distinguishes omitted policy from an explicit replacement.
func TestTwitterLiveScheduleEmptyKeepsFixedCadence(t *testing.T) {
	for _, mode := range []string{"unset", "empty", "spaces"} {
		t.Run(mode, func(t *testing.T) {
			setValidWorkerEnvironment(t)
			t.Setenv("TWITTERAPI_IO_ENABLED", "true")
			t.Setenv("TWITTERAPI_IO_LIVE_WINDOWS_ENABLED", "true")
			t.Setenv("TWITTERAPI_IO_API_KEY", "unit-test-key")
			t.Setenv("TWITTERAPI_IO_LIVE_SEARCH_MINUTES", "")
			switch mode {
			case "unset":
				if err := os.Unsetenv("TWITTERAPI_IO_LIVE_SEARCH_MINUTES"); err != nil {
					t.Fatal(err)
				}
			case "spaces":
				t.Setenv("TWITTERAPI_IO_LIVE_SEARCH_MINUTES", " \t ")
			}
			cfg, err := LoadFor(BinaryWorker)
			if err != nil {
				t.Fatalf("LoadFor(worker): %v", err)
			}
			if cfg.TwitterAPI.LiveSearchMinutes != nil || !cfg.TwitterAPI.LiveWindowsEnabled {
				t.Fatal("empty schedule changed fixed-cadence selection")
			}
		})
	}
}

// TestTwitterLiveScheduleWorkerValidation shares schedule semantics with the durable policy contract.
func TestTwitterLiveScheduleWorkerValidation(t *testing.T) {
	for _, tc := range []struct {
		name, text string
		valid      bool
	}{
		{name: "minimum", text: "0,15", valid: true},
		{name: "maximum-horizon", text: "0,30", valid: true},
		{name: "maximum-entries", text: "0,1,2,3,4,5,6,7,8,9,10,11,12,13,14,15,16,17,18,30", valid: true},
		{name: "candidate", text: "0, 1, 2, 4, 6, 9, 12, 16, 20", valid: true},
		{name: "single-entry", text: "0"},
		{name: "missing-zero", text: "1,15"},
		{name: "too-short", text: "0,14"},
		{name: "too-long", text: "0,31"},
		{name: "duplicate", text: "0,1,1,15"},
		{name: "descending", text: "0,2,1,15"},
		{name: "too-many", text: "0,1,2,3,4,5,6,7,8,9,10,11,12,13,14,15,16,17,18,19,20"},
		{name: "trailing-comma", text: "0,15,"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			setValidWorkerEnvironment(t)
			t.Setenv("TWITTERAPI_IO_ENABLED", "true")
			t.Setenv("TWITTERAPI_IO_LIVE_WINDOWS_ENABLED", "true")
			t.Setenv("TWITTERAPI_IO_API_KEY", "unit-test-key")
			t.Setenv("TWITTERAPI_IO_LIVE_SEARCH_MINUTES", tc.text)
			_, err := LoadFor(BinaryWorker)
			if tc.valid && err != nil {
				t.Fatalf("valid worker schedule rejected: %v", err)
			}
			if !tc.valid && (err == nil || !strings.Contains(err.Error(), "TWITTERAPI_IO_LIVE_SEARCH_MINUTES")) {
				t.Fatalf("error = %v, want invalid worker schedule", err)
			}
		})
	}
}

// TestTwitterLiveScheduleDisabledIsInert allows valid future policy without enabling or initializing a source.
func TestTwitterLiveScheduleDisabledIsInert(t *testing.T) {
	setValidWorkerEnvironment(t)
	t.Setenv("TWITTERAPI_IO_ENABLED", "false")
	t.Setenv("TWITTERAPI_IO_LIVE_WINDOWS_ENABLED", "false")
	t.Setenv("TWITTERAPI_IO_API_KEY", "")
	t.Setenv("TWITTERAPI_IO_LIVE_SEARCH_MINUTES", "0,15")
	t.Setenv("TWITTERAPI_IO_REQUEST_TIMEOUT", "0s")
	t.Setenv("TWITTERAPI_IO_MIN_REQUEST_INTERVAL", "0s")
	cfg, err := LoadFor(BinaryWorker)
	if err != nil {
		t.Fatalf("disabled source rejected unused execution settings: %v", err)
	}
	if cfg.TwitterAPI.Enabled || cfg.TwitterAPI.LiveWindowsEnabled || !reflect.DeepEqual(cfg.TwitterAPI.LiveSearchMinutes, MinuteOffsets{0, 15}) {
		t.Fatal("configured minute offsets enabled or changed the disabled source")
	}
}

// TestTwitterLiveScheduleEnvironmentIsWorkerOnly prevents unrelated binaries parsing even malformed minute CSV.
func TestTwitterLiveScheduleEnvironmentIsWorkerOnly(t *testing.T) {
	setValidWorkerEnvironment(t)
	t.Setenv("TWITTERAPI_IO_LIVE_SEARCH_MINUTES", "not-a-minute-list")
	for _, binary := range []Binary{BinaryAPI, BinaryOps, BinaryOpsDB, BinaryMigrate} {
		if _, err := LoadFor(binary); err != nil {
			t.Fatalf("%s parsed worker-only schedule: %v", binary, err)
		}
	}
	for binary := range binarySections {
		variables, err := variablesFor(binary)
		if err != nil {
			t.Fatal(err)
		}
		owns := false
		for _, variable := range variables {
			if variable == "TWITTERAPI_IO_LIVE_SEARCH_MINUTES" {
				owns = true
			}
		}
		if owns != (binary == BinaryWorker) {
			t.Errorf("%s schedule ownership = %v", binary, owns)
		}
	}
	if _, err := LoadFor(BinaryWorker); err == nil {
		t.Fatal("worker accepted malformed owned minute CSV")
	}
}
