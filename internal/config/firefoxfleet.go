// FirefoxFleetConfig — env-driven settings for the per-event Firefox
// fleet (#160). The worker provisions one twitter/Firefox container per
// searchable event via the Docker API (socket mounted into the worker); each
// is named deterministically from the event ID, reached by container-name
// DNS on the shared network, and released on event completion / decay.
package config

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
)

// FirefoxFleetConfig configures internal/infra/firefoxfleet.
type FirefoxFleetConfig struct {
	// Enabled gates the whole per-event-instance path. When false the
	// worker falls back to the single shared twitter service at
	// TwitterConfig.BaseURL (pre-#160 behavior) — so the fleet can ship
	// dark and flip on once verified.
	Enabled bool `env:"FIREFOXFLEET_ENABLED" envDefault:"false"`

	// Image is the twitter/Firefox image provisioned per event. Must be
	// pre-built (docker compose build twitter). Env-specific tag.
	Image string `env:"FIREFOXFLEET_IMAGE" envDefault:"found-footy-dev-twitter:latest"`

	// Network is the Docker network instances attach to so the worker reaches
	// them by network-alias DNS. It is also the fleet's opaque ownership scope:
	// names, labels, capacity, and reaping never cross this boundary. The Go
	// code does not interpret it as dev/prod. MUST be a network the worker is
	// also on and a Docker-name-safe token. Both compose files
	// set an explicit `name:` on their network (docker-compose.dev.yml →
	// `found-footy-dev`), matching Python prod's convention, so the name is
	// clean rather than Compose's `<project>_<key>` default. Each Compose file
	// sets the matching FIREFOXFLEET_NETWORK explicitly.
	Network string `env:"FIREFOXFLEET_NETWORK" envDefault:"found-footy-dev"`

	// CookieVolume selects a daemon-local named volume instead of the legacy
	// host bind. Compose supplies the same volume to both static browsers.
	CookieVolume string `env:"FIREFOXFLEET_COOKIE_VOLUME" envDefault:""`

	// CookieHostPath is the legacy HOST path to the shared cookie file. fleet.go
	// bind-mounts its PARENT DIR read-write at /config in each instance (so
	// the file lands at /config/twitter_cookies.json) — the dir, not the file,
	// because the backup's atomic temp+rename would EBUSY on a single-file
	// mountpoint. It is a host path (not a worker-container path) because the
	// Docker daemon resolves binds against the host filesystem. All instances
	// share it; atomic writes + fingerprint dedupe + filesystem-mtime
	// coordination (internal/twitter/cookies_backup.go, decisions.md
	// 2026-07-21) make concurrent writers safe, so per-event instances
	// keep the fleet's cookies fresh during active periods.
	CookieHostPath string `env:"FIREFOXFLEET_COOKIE_HOST_PATH" envDefault:"/home/vedanta/.config/found-footy/twitter_cookies.json"`

	// InstanceMemLimit caps each instance's memory (bytes). Firefox stays
	// under ~2 GiB with the cache-bounding prefs; per-instance lifetime =
	// event lifetime (~15 min) so it never bloats like the old always-on
	// container did.
	InstanceMemLimit int64 `env:"FIREFOXFLEET_INSTANCE_MEM_BYTES" envDefault:"2147483648"` // 2 GiB

	// MaxInstances bounds concurrent instances. The binding constraint is
	// not host memory (16 × 2 GiB is fine on this node) but Twitter's
	// tolerance for concurrent sessions on the single shared account —
	// Python tested ~8; >8 is beyond that range, so watch for auth
	// flapping if this is raised. Provision blocks-and-waits at cap.
	MaxInstances int `env:"FIREFOXFLEET_MAX_INSTANCES" envDefault:"16"`
}

var volumeName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]+$`)

// CookieSource resolves the single Docker mount source. The browser reads a
// fixed filename, so accepting a different basename would silently use a
// different snapshot. Never fall back to a bind when a volume is malformed.
func (c FirefoxFleetConfig) CookieSource() (string, error) {
	if c.CookieVolume != "" {
		if !volumeName.MatchString(c.CookieVolume) {
			return "", fmt.Errorf("FIREFOXFLEET_COOKIE_VOLUME must be a Docker volume name")
		}
		return c.CookieVolume, nil
	}
	dir := filepath.Dir(c.CookieHostPath)
	if !filepath.IsAbs(dir) || dir == "/" || strings.Contains(dir, ":") ||
		filepath.Join(dir, "twitter_cookies.json") != c.CookieHostPath {
		return "", fmt.Errorf("FIREFOXFLEET_COOKIE_HOST_PATH must be an absolute path to twitter_cookies.json in a dedicated directory")
	}
	return dir, nil
}
