// recorder.go bounds one existing comparison process and preserves explicit
// startup, terminal, interruption and output-limit evidence for the campaign.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

const recorderLogLimit = 64 << 10
const recorderReportLimit = 16 << 20

// The child preserves a typed access refusal even when preflight fails before
// the recorder has created a report or emitted its startup marker.
const recorderAccessRestrictedExitCode = 3

// RecorderOptions supplies deployment inputs without coupling child capture to
// Docker, canonical storage or a campaign-wide source-matching implementation.
type RecorderOptions struct {
	Binary, EvidenceDir, FoundAPI, FoundNATS, FoundEnv string
	StopAt                                             time.Time
	GracePeriod                                        time.Duration
	OnStarted                                          func(outputDir string, at time.Time)
}

// RecorderResult contains only bounded classifications, never raw child errors
// or remote response bodies. OutputDir retains the authoritative child evidence.
type RecorderResult struct {
	Status, Reason, OutputDir string
	Started, Finished         bool
	Observations              int
	StartedAt, EndedAt        time.Time
	ExitCode                  int
	LogTruncated              bool
}

// recorderReport reads only fields needed to distinguish a completed capture
// from exit-zero truncation, refusal, empty capture or an unrelated report.
type recorderReport struct {
	Status string
	Count  int
	Pair   *struct {
		Found struct{ ID string } `json:"found_footy"`
		ESPN  struct{ ID string } `json:"espn"`
	}
}

// recorderWindow preserves the fixed match window even when discovery or
// recovery starts late. It never arms a child before its actual capture window.
func recorderWindow(pair Pair, stopAt, now time.Time) (time.Time, time.Duration, bool, bool) {
	start := pair.Fixture.Kickoff.Add(-10 * time.Minute)
	end := start.Add(5 * time.Hour)
	clipped := !stopAt.After(end)
	if clipped {
		end = stopAt
	}
	remaining := end.Sub(now)
	valid := !pair.Fixture.Kickoff.IsZero() && !stopAt.IsZero() && !now.Before(start) &&
		remaining >= time.Second && remaining <= 6*time.Hour
	return end, remaining, clipped, valid
}

// RunRecorder starts a due, verified pair using the unchanged recorder CLI.
// SIGTERM lets the recorder flush its report; the kill deadline prevents an
// unresponsive child from keeping the campaign or its network work alive.
func RunRecorder(ctx context.Context, pair Pair, opts RecorderOptions) RecorderResult {
	return runRecorder(ctx, pair, opts, exec.Command)
}

// runRecorder keeps process creation injectable for offline lifecycle tests.
func runRecorder(ctx context.Context, pair Pair, opts RecorderOptions, command func(string, ...string) *exec.Cmd) (result RecorderResult) {
	result = RecorderResult{Status: "failed", Reason: "invalid_window", ExitCode: -1}
	defer func() { result.EndedAt = time.Now().UTC() }()
	now := time.Now().UTC()
	end, duration, clipped, valid := recorderWindow(pair, opts.StopAt, now)
	if !valid || pair.Fixture.ID <= 0 ||
		!regexp.MustCompile(`^[0-9]{1,20}$`).MatchString(pair.EventID) ||
		!regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,50}$`).MatchString(pair.LeagueSlug) ||
		strings.TrimSpace(pair.Fixture.Home.Name) == "" || strings.TrimSpace(pair.Fixture.Away.Name) == "" ||
		strings.TrimSpace(pair.ESPNHome) == "" || strings.TrimSpace(pair.ESPNAway) == "" {
		result.Status = "skipped"
		return result
	}
	if ctx.Err() != nil {
		result.Status, result.Reason = "interrupted", "canceled"
		return result
	}
	if opts.Binary == "" {
		opts.Binary = "/feed-compare"
	}
	if opts.FoundAPI == "" {
		opts.FoundAPI = "http://found-footy-prod-api:8081"
	}
	if opts.FoundNATS == "" {
		opts.FoundNATS = "nats://nats:4222"
	}
	if opts.FoundEnv == "" {
		opts.FoundEnv = "prod"
	}
	if opts.GracePeriod <= 0 {
		opts.GracePeriod = 10 * time.Second
	}
	if opts.GracePeriod > 10*time.Second {
		opts.GracePeriod = 10 * time.Second
	}
	segment, err := os.MkdirTemp(opts.EvidenceDir, fmt.Sprintf("fixture-%d-espn-%s-", pair.Fixture.ID, pair.EventID))
	if err != nil {
		result.Reason = "output_create_failed"
		return result
	}
	result.OutputDir = filepath.Join(segment, "recording")
	log, err := os.OpenFile(filepath.Join(segment, "recorder.log"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		result.Reason = "output_create_failed"
		return result
	}
	markers := &recorderOutput{file: log,
		startPrefix: fmt.Sprintf("started: fixture=%d espn=%s ", pair.Fixture.ID, pair.EventID),
		onStarted: func(at time.Time) {
			if opts.OnStarted != nil {
				opts.OnStarted(result.OutputDir, at)
			}
		},
	}
	cmd := command(opts.Binary,
		"-espn-source=fastcast", "-found-api="+opts.FoundAPI, "-found-nats="+opts.FoundNATS,
		"-found-env="+opts.FoundEnv, "-fixture="+strconv.FormatInt(pair.Fixture.ID, 10),
		"-event="+pair.EventID, "-league="+pair.LeagueSlug,
		"-home="+pair.ESPNHome, "-away="+pair.ESPNAway,
		"-found-home="+pair.Fixture.Home.Name, "-found-away="+pair.Fixture.Away.Name,
		"-date="+pair.Fixture.Kickoff.UTC().Format("20060102"),
		"-duration="+duration.String(), "-interval=5s", "-out="+result.OutputDir)
	cmd.Stdout, cmd.Stderr = markers, markers
	cmd.WaitDelay = opts.GracePeriod
	env := cmd.Env
	if env == nil {
		env = os.Environ()
	}
	cmd.Env = recorderEnvironment(env)
	if err := cmd.Start(); err != nil {
		_ = log.Close()
		result.Reason = "start_failed"
		return result
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	childCtx, cancel := context.WithDeadline(ctx, end)
	defer cancel()
	var processErr error
	interrupted := false
	select {
	case processErr = <-done:
	case <-childCtx.Done():
		interrupted = true
		_ = cmd.Process.Signal(syscall.SIGTERM)
		timer := time.NewTimer(opts.GracePeriod)
		select {
		case processErr = <-done:
			timer.Stop()
		case <-timer.C:
			_ = cmd.Process.Kill()
			processErr = <-done
		}
	}
	result.ExitCode = cmd.ProcessState.ExitCode()
	markers.mu.Lock()
	result.Started, result.Finished = markers.started, markers.finished
	result.StartedAt, result.LogTruncated = markers.startedAt, markers.truncated
	logErr := markers.err
	markers.mu.Unlock()
	if closeErr := log.Close(); logErr == nil {
		logErr = closeErr
	}
	report, reportErr := readRecorderReport(filepath.Join(result.OutputDir, "report.json"))
	result.Observations = report.Count
	switch {
	case result.ExitCode == recorderAccessRestrictedExitCode || report.Status == "stopped: public endpoint access restricted":
		result.Reason = "access_restricted"
	case report.Status == "stopped: 64 MiB recording limit":
		result.Reason = "output_limit"
	case logErr != nil:
		result.Reason = "log_write_failed"
	case ctx.Err() != nil || (interrupted && clipped):
		result.Status, result.Reason = "interrupted", "canceled"
		if clipped && !time.Now().Before(opts.StopAt) {
			result.Reason = "campaign_deadline"
		}
	case !result.Started:
		result.Reason = "no_started_marker"
	case reportErr != nil:
		result.Reason = "invalid_report"
	case !result.Finished:
		result.Reason = "no_finished_marker"
	case processErr != nil:
		result.Reason = "recorder_exit"
	case report.Pair == nil || report.Pair.Found.ID != strconv.FormatInt(pair.Fixture.ID, 10) || report.Pair.ESPN.ID != pair.EventID:
		result.Reason = "report_identity_mismatch"
	case report.Status != "stopped: duration reached or interrupted" || report.Count <= 0:
		result.Reason = "invalid_report"
	case time.Now().Before(end):
		result.Reason = "early_exit"
	case clipped:
		result.Status, result.Reason = "interrupted", "campaign_deadline"
	default:
		result.Status, result.Reason = "complete", "duration_reached"
	}
	return result
}

// recorderEnvironment prevents a coordinator heap/CPU setting from multiplying
// into every child and removes duplicate inherited settings before replacement.
func recorderEnvironment(env []string) []string {
	result := make([]string, 0, len(env)+2)
	for _, entry := range env {
		if !strings.HasPrefix(entry, "GOMEMLIMIT=") && !strings.HasPrefix(entry, "GOMAXPROCS=") {
			result = append(result, entry)
		}
	}
	return append(result, "GOMEMLIMIT=192MiB", "GOMAXPROCS=1")
}

// readRecorderReport bounds malformed/oversized terminal output before parsing.
func readRecorderReport(path string) (recorderReport, error) {
	var report recorderReport
	file, err := os.Open(path)
	if err != nil {
		return report, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, recorderReportLimit+1))
	if err != nil || len(data) > recorderReportLimit {
		return report, fmt.Errorf("terminal report exceeds bound or cannot be read")
	}
	err = json.Unmarshal(data, &report)
	return report, err
}

// recorderOutput drains all child output while retaining a capped private log.
// Marker parsing continues after the log cap so truncation cannot hide exit.
type recorderOutput struct {
	mu          sync.Mutex
	file        io.Writer
	written     int
	truncated   bool
	err         error
	pending     string
	dropLine    bool
	startPrefix string
	started     bool
	finished    bool
	startedAt   time.Time
	onStarted   func(time.Time)
}

// Write serializes stdout/stderr, caps retained bytes and recognizes only an
// exact identity-bearing start marker from the unchanged recorder.
func (w *recorderOutput) Write(p []byte) (int, error) {
	w.mu.Lock()
	if len(p) > recorderLogLimit-w.written {
		w.truncated = true
	}
	if n := min(len(p), recorderLogLimit-w.written); n > 0 && w.err == nil {
		written, err := w.file.Write(p[:n])
		w.written += written
		w.err = err
		if written != n && err == nil {
			w.err = io.ErrShortWrite
		}
	}
	startedNow := false
	for _, part := range strings.SplitAfter(string(p), "\n") {
		if part == "" {
			continue
		}
		if !w.dropLine {
			if len(w.pending)+len(part) <= 4096 {
				w.pending += part
			} else {
				w.dropLine = true
				w.pending = ""
			}
		}
		if strings.HasSuffix(part, "\n") {
			if !w.dropLine {
				if !w.started && strings.HasPrefix(w.pending, w.startPrefix) {
					w.started, startedNow = true, true
					w.startedAt = time.Now().UTC()
				}
				if strings.HasPrefix(w.pending, "finished: status=") {
					w.finished = true
				}
			}
			w.pending, w.dropLine = "", false
		}
	}
	at := w.startedAt
	w.mu.Unlock()
	if startedNow && w.onStarted != nil {
		w.onStarted(at)
	}
	return len(p), nil
}
