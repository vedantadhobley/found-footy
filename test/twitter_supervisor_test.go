// Offline process tests for the manual login container, without X or Firefox.
package test_test

import (
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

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
