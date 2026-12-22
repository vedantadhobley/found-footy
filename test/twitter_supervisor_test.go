// Offline process tests for the manual login container, without X or Firefox.
package test_test

import (
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestLoginDisplaySelection pins the operator listener to container loopback
// and keeps the release image's existing invocation independent.
func TestLoginDisplaySelection(t *testing.T) {
	entrypoint := filepath.Join(repositoryRoot(t), "docker/twitter-auth/entrypoint.sh")
	for _, tc := range []struct {
		args []string
		want string
	}{
		{nil, "6080"},
		{[]string{"--private-display"}, "127.0.0.1:6080"},
		{[]string{"--private"}, ""},
		{[]string{"--private-display", "extra"}, ""},
	} {
		args := append([]string{"-c", `source "$1"; shift; display_listener "$@"`, "display-test", entrypoint}, tc.args...)
		out, err := exec.CommandContext(t.Context(), "bash", args...).Output()
		if (err != nil) != (tc.want == "") || strings.TrimSpace(string(out)) != tc.want {
			t.Fatalf("display %q: got %q, %v", tc.args, out, err)
		}
	}
}

// TestPrivateLoginCaptureGate waits for a clean browser exit before allowing
// capture. Loss of the interactive terminal must not publish an old profile.
func TestPrivateLoginCaptureGate(t *testing.T) {
	entrypoint := filepath.Join(repositoryRoot(t), "docker/twitter-auth/entrypoint.sh")
	for _, tc := range []struct {
		name, browser, bridge string
		ok                    bool
	}{
		{"normal close", "sleep .05; exit 0", "exec sleep 5", true},
		{"browser crash", "sleep .05; exit 7", "exec sleep 5", false},
		{"lost bridge", "exec sleep 5", "sleep .05; exit 0", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, "bash", "-c", `
source "$1"
("${BASH}" -c "$2") &
browser=$!
("${BASH}" -c "$3") &
bridge=$!
finish_private_login "$browser" "$bridge"
echo capture
`, "private-test", entrypoint, tc.browser, tc.bridge)
			cmd.WaitDelay = time.Second
			out, err := cmd.CombinedOutput()
			if ctx.Err() != nil || (err == nil) != tc.ok || strings.Contains(string(out), "capture") != tc.ok {
				t.Fatalf("capture gate: %v, %s", err, out)
			}
		})
	}
}

// TestLoginSupervisor checks both failure directions. A successful operator
// close must leave capture alive until its own exit, even if that exit fails.
func TestLoginSupervisor(t *testing.T) {
	entrypoint := filepath.Join(repositoryRoot(t), "docker/twitter-auth/entrypoint.sh")
	for _, tc := range []struct {
		name, browser, capture string
		want                   int
	}{
		{"normal close waits for capture", "sleep .05; exit 0", "sleep .2; exit 23", 23},
		{"browser crash stops capture", "sleep .05; exit 17", "exec sleep 5", 17},
		{"capture failure stops browser", "exec sleep 5", "sleep .05; exit 24", 24},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, "bash", "-c", `
source "$1"
("${BASH}" -c "$2") &
browser=$!
("${BASH}" -c "$3") &
capture=$!
supervise_login "$browser" "$capture"
`, "login-test", entrypoint, tc.browser, tc.capture)
			cmd.WaitDelay = time.Second
			out, err := cmd.CombinedOutput()
			var exit *exec.ExitError
			if ctx.Err() != nil || !errors.As(err, &exit) || exit.ExitCode() != tc.want {
				t.Fatalf("supervisor returned %v, want status %d: %s", err, tc.want, out)
			}
		})
	}
}
