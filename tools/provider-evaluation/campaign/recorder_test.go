// recorder_test.go verifies offline CLI bounds, evidence and child cancellation
// without contacting a provider or creating application/production containers.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

// recorderTestPair uses distinct source names to pin exact CLI attribution.
func recorderTestPair(kickoff time.Time) Pair {
	return Pair{Fixture: FoundFixture{ID: 123, Kickoff: kickoff,
		Home: Team{ID: 1, Name: "Found Home"}, Away: Team{ID: 2, Name: "Found Away"}},
		EventID: "456", LeagueSlug: "eng.1", ESPNHome: "ESPN Home", ESPNAway: "ESPN Away"}
}

// TestRecorderWindowCannotExtendLateCapture covers fixed end, hard campaign
// deadline, due-time checks and the existing recorder's minimum duration.
func TestRecorderWindowCannotExtendLateCapture(t *testing.T) {
	now := time.Date(2026, 10, 30, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name, kickoffOffset, stopOffset string
		wantDuration                    time.Duration
		clipped, valid                  bool
	}{
		{"start ten minutes before kickoff", "10m", "12h", 5 * time.Hour, false, true},
		{"late start shortens capture", "-1h", "12h", 230 * time.Minute, false, true},
		{"campaign clamps capture", "0s", "1h", time.Hour, true, true},
		{"not due yet", "11m", "12h", 301 * time.Minute, false, false},
		{"expired match", "-5h", "12h", -10 * time.Minute, false, false},
		{"expired campaign", "0s", "-1s", -time.Second, true, false},
		{"under minimum remainder", "0s", "500ms", 500 * time.Millisecond, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			kickoff, err := time.ParseDuration(tc.kickoffOffset)
			if err != nil {
				t.Fatal(err)
			}
			stop, err := time.ParseDuration(tc.stopOffset)
			if err != nil {
				t.Fatal(err)
			}
			end, duration, clipped, valid := recorderWindow(recorderTestPair(now.Add(kickoff)), now.Add(stop), now)
			if duration != tc.wantDuration || clipped != tc.clipped || valid != tc.valid || !end.Equal(now.Add(duration)) {
				t.Fatalf("window=%s/%s/%t/%t", end, duration, clipped, valid)
			}
		})
	}
}

// helperRecorderCommand isolates process behavior behind the production seam.
func helperRecorderCommand(t *testing.T, mode string) func(string, ...string) *exec.Cmd {
	t.Helper()
	return func(_ string, args ...string) *exec.Cmd {
		cmd := exec.Command(os.Args[0], append([]string{"-test.run=TestRecorderHelperProcess", "--"}, args...)...)
		cmd.Env = append(os.Environ(), "CAMPAIGN_RECORDER_HELPER="+mode, "GOMEMLIMIT=9GiB", "GOMAXPROCS=32")
		return cmd
	}
}

// TestRecorderReportsAreNotExitCodeOnly pins startup, refusal, output-cap,
// identity and early-exit cases against real offline child processes.
func TestRecorderReportsAreNotExitCodeOnly(t *testing.T) {
	for _, tc := range []struct {
		mode, reason string
		started      bool
	}{
		{"preflight-access", "access_restricted", false},
		{"cap", "output_limit", true},
		{"access", "access_restricted", true},
		{"no-start", "no_started_marker", false},
		{"missing-report", "invalid_report", true},
		{"identity", "report_identity_mismatch", true},
		{"early", "early_exit", true},
		{"crash", "recorder_exit", true},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			var starts atomic.Int32
			result := runRecorder(context.Background(), recorderTestPair(time.Now()), RecorderOptions{
				EvidenceDir: t.TempDir(), StopAt: time.Now().Add(6 * time.Hour),
				OnStarted: func(string, time.Time) { starts.Add(1) },
			}, helperRecorderCommand(t, tc.mode))
			if result.Status != "failed" || result.Reason != tc.reason || result.Started != tc.started {
				t.Fatalf("result = %+v", result)
			}
			if starts.Load() != map[bool]int32{true: 1, false: 0}[tc.started] {
				t.Fatalf("startup callback count %d", starts.Load())
			}
			if result.EndedAt.IsZero() || result.OutputDir == "" {
				t.Fatalf("missing terminal metadata: %+v", result)
			}
		})
	}
}

// TestRecorderClampsChildEnvironmentAndPreservesArguments checks exact source
// names, IDs, UTC date and the no-summary/no-fallback fastcast route.
func TestRecorderClampsChildEnvironmentAndPreservesArguments(t *testing.T) {
	root := t.TempDir()
	first := runRecorder(context.Background(), recorderTestPair(time.Now()), RecorderOptions{
		EvidenceDir: root, StopAt: time.Now().Add(6 * time.Hour),
	}, helperRecorderCommand(t, "early"))
	second := runRecorder(context.Background(), recorderTestPair(time.Now()), RecorderOptions{
		EvidenceDir: root, StopAt: time.Now().Add(6 * time.Hour),
	}, helperRecorderCommand(t, "early"))
	if first.OutputDir == second.OutputDir {
		t.Fatal("two attempts reused a recording directory")
	}
	var args map[string]string
	raw, err := os.ReadFile(filepath.Join(first.OutputDir, "arguments.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(raw, &args); err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]string{"fixture": "123", "event": "456", "league": "eng.1", "home": "ESPN Home", "away": "ESPN Away", "found-home": "Found Home", "found-away": "Found Away", "espn-source": "fastcast", "found-api": "http://found-footy-prod-api:8081", "found-nats": "nats://nats:4222", "found-env": "prod", "gomemlimit": "192MiB", "gomaxprocs": "1"} {
		if args[key] != want {
			t.Fatalf("argument %s=%q, want %q", key, args[key], want)
		}
	}
	if args["date"] != time.Now().UTC().Format("20060102") {
		t.Fatalf("incorrect UTC discovery date %q", args["date"])
	}
}

// TestRecorderCancellationFlushesOrKills proves the caller gets a terminal
// result and no child remains after either graceful or ignored SIGTERM.
func TestRecorderCancellationFlushesOrKills(t *testing.T) {
	for _, mode := range []string{"graceful", "hang"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			started := time.Now()
			result := runRecorder(ctx, recorderTestPair(time.Now()), RecorderOptions{
				EvidenceDir: t.TempDir(), StopAt: time.Now().Add(6 * time.Hour), GracePeriod: 50 * time.Millisecond,
				OnStarted: func(string, time.Time) { cancel() },
			}, helperRecorderCommand(t, mode))
			if result.Status != "interrupted" || result.Reason != "canceled" || !result.Started || time.Since(started) > 3*time.Second {
				t.Fatalf("cancellation did not terminate child: %+v", result)
			}
			if mode == "graceful" && (!result.Finished || result.Observations != 3) {
				t.Fatalf("graceful child did not flush report: %+v", result)
			}
		})
	}
}

// TestRecorderFixedEndAndCampaignClip distinguishes a complete intended match
// window from an intentionally shortened campaign-end segment.
func TestRecorderFixedEndAndCampaignClip(t *testing.T) {
	for _, clipped := range []bool{false, true} {
		t.Run(fmt.Sprint(clipped), func(t *testing.T) {
			now := time.Now()
			pair := recorderTestPair(now.Add(-4*time.Hour - 49*time.Minute - 58*time.Second))
			stop := now.Add(time.Hour)
			if clipped {
				stop = now.Add(1200 * time.Millisecond)
			}
			result := runRecorder(context.Background(), pair, RecorderOptions{EvidenceDir: t.TempDir(), StopAt: stop}, helperRecorderCommand(t, "duration"))
			wantStatus, wantReason := "complete", "duration_reached"
			if clipped {
				wantStatus, wantReason = "interrupted", "campaign_deadline"
			}
			if result.Status != wantStatus || result.Reason != wantReason || !result.Started || !result.Finished || result.Observations != 3 {
				t.Fatalf("end classification = %+v", result)
			}
		})
	}
}

// TestRecorderOutputCapStillDetectsMarkers verifies log truncation neither
// blocks pipe draining nor hides a later explicit startup/terminal message.
func TestRecorderOutputCapStillDetectsMarkers(t *testing.T) {
	result := runRecorder(context.Background(), recorderTestPair(time.Now()), RecorderOptions{
		EvidenceDir: t.TempDir(), StopAt: time.Now().Add(6 * time.Hour),
	}, helperRecorderCommand(t, "large-log"))
	if !result.LogTruncated || !result.Started || !result.Finished || result.Reason != "early_exit" {
		t.Fatalf("large output suppressed evidence: %+v", result)
	}
	info, err := os.Stat(filepath.Join(filepath.Dir(result.OutputDir), "recorder.log"))
	if err != nil || info.Size() > recorderLogLimit {
		t.Fatalf("unbounded log: %v %v", info, err)
	}
}

// TestRecorderStartMarkerRequiresExactIdentity rejects another child's or an
// unrelated preflight message before sending the campaign startup callback.
func TestRecorderStartMarkerRequiresExactIdentity(t *testing.T) {
	starts := 0
	w := &recorderOutput{file: io.Discard, startPrefix: "started: fixture=123 espn=456 ", onStarted: func(time.Time) { starts++ }}
	_, _ = w.Write([]byte("started: fixture=999 espn=456 espn_source=fastcast\n"))
	if w.started || starts != 0 {
		t.Fatal("unrelated marker became startup proof")
	}
	_, _ = w.Write([]byte("started: fixture=123 espn=456 espn_source=fastcast\n"))
	_, _ = w.Write([]byte("started: fixture=123 espn=456 espn_source=fastcast\n"))
	if !w.started || starts != 1 {
		t.Fatal("startup callback was omitted or repeated")
	}
}

// TestRecorderHelperProcess is an isolated test executable, not a mock of the
// production command runner. Its generated files stay under the test directory.
func TestRecorderHelperProcess(t *testing.T) {
	mode := os.Getenv("CAMPAIGN_RECORDER_HELPER")
	if mode == "" {
		return
	}
	args := os.Args
	for len(args) > 0 && args[0] != "--" {
		args = args[1:]
	}
	if len(args) == 0 {
		os.Exit(90)
	}
	flags := flag.NewFlagSet("recorder-helper", flag.ContinueOnError)
	values := map[string]*string{}
	for _, name := range []string{"fixture", "event", "league", "home", "away", "found-home", "found-away", "espn-source", "found-api", "found-nats", "found-env", "date", "duration", "interval", "out"} {
		values[name] = flags.String(name, "", "")
	}
	if flags.Parse(args[1:]) != nil {
		os.Exit(91)
	}
	if mode == "preflight-access" {
		// No report, output directory or startup marker exists on this path.
		// Classification depends only on the typed process-exit contract.
		fmt.Fprintln(os.Stderr, "preflight access refusal")
		os.Exit(recorderAccessRestrictedExitCode)
	}
	dir := *values["out"]
	if os.Mkdir(dir, 0700) != nil {
		os.Exit(92)
	}
	observed := map[string]string{"gomemlimit": os.Getenv("GOMEMLIMIT"), "gomaxprocs": os.Getenv("GOMAXPROCS")}
	for name, value := range values {
		observed[name] = *value
	}
	encoded, _ := json.Marshal(observed)
	if os.WriteFile(filepath.Join(dir, "arguments.json"), encoded, 0600) != nil {
		os.Exit(93)
	}
	if mode == "large-log" {
		fmt.Print(strings.Repeat("x", recorderLogLimit*2), "\n")
	}
	stop := make(chan os.Signal, 1)
	if mode == "hang" {
		signal.Ignore(syscall.SIGTERM)
	} else {
		signal.Notify(stop, syscall.SIGTERM)
	}
	if mode != "no-start" {
		fmt.Printf("started: fixture=%s espn=%s espn_source=fastcast output=%s\n", *values["fixture"], *values["event"], dir)
	}
	if mode == "hang" || mode == "graceful" {
		<-stop
	}
	if mode == "duration" {
		duration, err := time.ParseDuration(*values["duration"])
		if err != nil {
			os.Exit(94)
		}
		select {
		case <-time.After(duration):
		case <-stop:
		}
	}
	if mode == "missing-report" {
		os.Exit(0)
	}
	status := "stopped: duration reached or interrupted"
	switch mode {
	case "access":
		status = "stopped: public endpoint access restricted"
	case "cap":
		status = "stopped: 64 MiB recording limit"
	}
	foundID := *values["fixture"]
	if mode == "identity" {
		foundID = "999"
	}
	report := map[string]any{"Status": status, "Count": 3, "Pair": map[string]any{"found_footy": map[string]string{"id": foundID}, "espn": map[string]string{"id": *values["event"]}}}
	encoded, _ = json.Marshal(report)
	if os.WriteFile(filepath.Join(dir, "report.json"), encoded, 0600) != nil {
		os.Exit(95)
	}
	fmt.Printf("finished: status=%s observations=3 rows=0\n", status)
	if mode == "access" || mode == "crash" {
		os.Exit(1)
	}
	os.Exit(0)
}
