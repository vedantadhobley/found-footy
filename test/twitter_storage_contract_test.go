// twitter_storage_contract_test.go prevents implicit headless profile volumes.
package test_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"text/template"
	"time"

	"github.com/vedantadhobley/found-footy/internal/config"
	"github.com/vedantadhobley/found-footy/internal/twitter"
	"github.com/vedantadhobley/found-footy/internal/twitterauth"
	"gopkg.in/yaml.v3"
)

// TestTwitterCookieWritersShareNumericOwner pins private credential ownership
// across independent browser images instead of granting group/world read access.
func TestTwitterCookieWritersShareNumericOwner(t *testing.T) {
	root := repositoryRoot(t)
	headless := readToolingFile(t, root, "docker/twitter/Dockerfile")
	login := readToolingFile(t, root, "docker/twitter-auth/Dockerfile")
	for _, expected := range []string{
		`test "$(id -u pwuser)" -eq 1001`,
		`test "$(id -g pwuser)" -eq 1001`,
		"USER pwuser",
	} {
		if !strings.Contains(headless, expected) {
			t.Fatalf("headless image must enforce shared cookie owner: missing %q", expected)
		}
	}
	for _, expected := range []string{
		"addgroup --gid 1001 auth",
		`adduser --disabled-password --gecos "" --uid 1001 --gid 1001 auth`,
		"USER auth",
	} {
		if !strings.Contains(login, expected) {
			t.Fatalf("login image must enforce shared cookie owner: missing %q", expected)
		}
	}
}

// privateCookieSource provides a synthetic raw-login snapshot without starting
// Firefox, opening a real profile or reading production credentials.
type privateCookieSource struct {
	cookies []twitter.Cookie
	expires time.Time
}

// Read implements the capture boundary using only test-owned fixture values.
func (s privateCookieSource) Read(context.Context) ([]twitter.Cookie, time.Time, error) {
	return s.cookies, s.expires, nil
}

// TestTwitterCookieWritersKeepPrivateSnapshots proves raw capture and headless
// replacement both retain 0600 rather than solving ownership with wider access.
func TestTwitterCookieWritersKeepPrivateSnapshots(t *testing.T) {
	path := filepath.Join(t.TempDir(), "twitter_cookies.json")
	if err := os.WriteFile(path, []byte("replace this test fixture"), 0o644); err != nil {
		t.Fatal(err)
	}
	expires := time.Now().UTC().Add(24 * time.Hour)
	cookies := []twitter.Cookie{{Name: "auth_token", Value: "fixture-session", Domain: ".x.com", Path: "/", Expires: float64(expires.Unix())}}
	capture := twitterauth.NewCapturer(privateCookieSource{cookies: cookies, expires: expires}, path, time.Second, twitterauth.BuildInfo{})
	for _, writer := range []struct {
		name  string
		write func() error
	}{
		{name: "raw capture", write: func() error { return capture.CaptureOnce(context.Background()) }},
		{name: "headless replacement", write: func() error { return twitter.WriteBackup(path, cookies, time.Now().UTC()) }},
	} {
		t.Run(writer.name, func(t *testing.T) {
			if err := writer.write(); err != nil {
				t.Fatal(err)
			}
			info, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			if got := info.Mode().Perm(); got != 0o600 {
				t.Fatalf("cookie mode = %04o, want 0600", got)
			}
			if _, _, err := twitter.ReadBackup(path); err != nil {
				t.Fatalf("shared snapshot unreadable: %v", err)
			}
		})
	}
}

// TestStorageSmokeVolumeMetadata exercises the script's actual Docker template
// with strict missing-key handling; absent volumes are valid, absent config is not.
func TestStorageSmokeVolumeMetadata(t *testing.T) {
	script := readToolingFile(t, repositoryRoot(t), "scripts/smoke_twitter_storage.sh")
	match := regexp.MustCompile(`docker image inspect [^\n]+ --format '([^']+)'`).FindStringSubmatch(script)
	if len(match) != 2 {
		t.Fatal("storage smoke image-inspection template not found")
	}
	format, err := template.New("image-inspect").Option("missingkey=error").Parse(match[1])
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name    string
		image   string
		want    string
		wantErr bool
	}{
		{name: "omitted volumes", image: `{"Config":{}}`, want: "0"},
		{name: "null volumes", image: `{"Config":{"Volumes":null}}`, want: "0"},
		{name: "empty volumes", image: `{"Config":{"Volumes":{}}}`, want: "0"},
		{name: "one implicit volume", image: `{"Config":{"Volumes":{"/data":{}}}}`, want: "1"},
		{name: "multiple implicit volumes", image: `{"Config":{"Volumes":{"/data":{},"/config":{}}}}`, want: "2"},
		{name: "missing config fails closed", image: `{}`, wantErr: true},
		{name: "null config fails closed", image: `{"Config":null}`, wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var image map[string]any
			if err := json.Unmarshal([]byte(tc.image), &image); err != nil {
				t.Fatal(err)
			}
			var output bytes.Buffer
			err := format.Execute(&output, image)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("malformed image accepted: %s", output.String())
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if output.String() != tc.want {
				t.Fatalf("volume count = %q, want %q", output.String(), tc.want)
			}
		})
	}
}

// TestHeadlessImageDoesNotDeclareVolumes pins disposable storage at the image
// boundary; explicit Compose mounts do not require Dockerfile VOLUME entries.
func TestHeadlessImageDoesNotDeclareVolumes(t *testing.T) {
	dockerfile := readToolingFile(t, repositoryRoot(t), "docker/twitter/Dockerfile")
	for _, line := range strings.Split(dockerfile, "\n") {
		fields := strings.Fields(line)
		if len(fields) > 0 && strings.EqualFold(fields[0], "VOLUME") {
			t.Fatalf("headless image creates implicit persistent storage: %s", line)
		}
	}
}

// TestImageContextExcludesAuditScratch keeps locally downloaded media and
// diagnostic artifacts out of the application build stages.
func TestImageContextExcludesAuditScratch(t *testing.T) {
	ignored := readToolingFile(t, repositoryRoot(t), ".dockerignore")
	if !strings.Contains("\n"+ignored, "\nscratch-audit-*/\n") {
		t.Fatal("image context must exclude scratch-audit directories")
	}
}

// TestPrivateLoginSurface prevents a second network or host-port route
// around the operator-only dev display.
func TestPrivateLoginSurface(t *testing.T) {
	root := repositoryRoot(t)
	var compose struct {
		Services map[string]struct {
			Build      struct{ Target string } `yaml:"build"`
			Networks   []string
			Ports      []string
			Entrypoint any
		} `yaml:"services"`
	}
	if err := yaml.Unmarshal([]byte(readToolingFile(t, root, "docker-compose.dev.yml")), &compose); err != nil {
		t.Fatal(err)
	}
	login := compose.Services["twitter-vnc"]
	if login.Build.Target != "operator" || login.Entrypoint != nil || len(login.Ports) != 0 ||
		len(login.Networks) != 1 || login.Networks[0] != "found-footy-dev" {
		t.Fatal("dev login must use the private image without proxy or host ports")
	}
	image := readToolingFile(t, root, "docker/twitter-auth/Dockerfile")
	if !strings.Contains(image, `"/usr/local/bin/twitter-auth-entrypoint", "--private-display"]`) {
		t.Fatal("private listener must be part of the dev entrypoint")
	}
}

// TestTwitterComposeStorageOwnership reads both environment contracts without
// loading secrets or invoking Compose against either live environment.
func TestTwitterComposeStorageOwnership(t *testing.T) {
	for _, name := range []string{"docker-compose.dev.yml", "docker-compose.prod.yml"} {
		t.Run(name, func(t *testing.T) {
			var compose struct {
				Volumes map[string]struct {
					Name     string `yaml:"name"`
					External bool   `yaml:"external"`
				} `yaml:"volumes"`
				Services map[string]struct {
					Volumes []string `yaml:"volumes"`
				} `yaml:"services"`
			}
			if err := yaml.Unmarshal([]byte(readToolingFile(t, repositoryRoot(t), name)), &compose); err != nil {
				t.Fatal(err)
			}
			session, profile := "~/.config/found-footy:/config", "twitter-vnc-profile:/data"
			if name == "docker-compose.dev.yml" {
				session, profile = "twitter-session:/config", "twitter-login-profile:/data"
				if compose.Volumes["twitter-session"].Name != "found-footy-dev-twitter-session" ||
					compose.Volumes["twitter-login-profile"].Name != "" {
					t.Fatal("dev must use its own session and project-local raw profile")
				}
			}
			search := compose.Services["twitter"].Volumes
			if name == "docker-compose.dev.yml" {
				guard := compose.Volumes["twitter-account-guard"]
				if guard.Name != config.TwitterAccountGuardVolume || !guard.External ||
					len(search) != 2 || search[1] != "twitter-account-guard:/account" {
					t.Fatal("dev static browser must mount the external account stop separately")
				}
				search = search[:1]
			}
			if len(search) != 1 || search[0] != session {
				t.Fatalf("headless storage = %v, want only %s", search, session)
			}
			login := compose.Services["twitter-vnc"].Volumes
			want := map[string]bool{profile: true, session: true}
			if len(login) != len(want) {
				t.Fatalf("login storage = %v, want explicit profile and cookie mounts", login)
			}
			for _, mount := range login {
				if !want[mount] {
					t.Fatalf("unexpected login storage: %s", mount)
				}
				delete(want, mount)
			}
		})
	}
}
