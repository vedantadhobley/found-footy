// The bounded campaign coordinator owns discovery and existing-recorder lifetimes, never production writes.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

// campaignConfig pins the finite workload so a restart cannot silently change its scope.
type campaignConfig struct {
	Version      int           `json:"version"`
	StopAt       time.Time     `json:"stop_at"`
	Image        string        `json:"image"`
	EvidenceDir  string        `json:"evidence_dir"`
	FoundAPI     string        `json:"found_api"`
	FoundNATS    string        `json:"found_nats"`
	Recorder     string        `json:"recorder"`
	PollInterval time.Duration `json:"poll_interval_ns"`
	MaxParallel  int           `json:"max_parallel"`
	MaxCaptures  int           `json:"max_captures"`
	MaxBytes     int64         `json:"max_bytes"`
}

// validate enforces declared resource and time bounds before any request or child process.
func (c campaignConfig) validate(now time.Time) error {
	if c.Version != 1 || c.StopAt.IsZero() || c.StopAt.After(now.Add(14*24*time.Hour)) {
		return errors.New("campaign stop must be explicit and within fourteen days")
	}
	if c.Image == "" || c.EvidenceDir == "" || c.Recorder == "" || c.FoundAPI == "" || c.FoundNATS == "" {
		return errors.New("campaign image, evidence, recorder and read endpoints are required")
	}
	if c.PollInterval < 30*time.Second || c.PollInterval > 10*time.Minute || c.MaxParallel < 1 || c.MaxParallel > 32 {
		return errors.New("campaign polling or concurrency exceeds declared bounds")
	}
	if c.MaxCaptures < 1 || c.MaxCaptures > 512 || c.MaxBytes < 64<<20 || c.MaxBytes > 16<<30 {
		return errors.New("campaign capture or storage budget exceeds declared bounds")
	}
	return nil
}

// run coordinates a finite observation job; check mode discovers once without starting recorders.
func run() error {
	c := campaignConfig{Version: 1}
	var stop string
	var check bool
	flag.StringVar(&stop, "stop-at", "", "absolute RFC3339 campaign end, required")
	flag.StringVar(&c.Image, "image", "", "immutable recorder/coordinator image identity, required")
	flag.StringVar(&c.EvidenceDir, "out", "/evidence", "private campaign directory")
	flag.StringVar(&c.FoundAPI, "found-api", "http://found-footy-prod-api:8081", "existing read-only REST endpoint")
	flag.StringVar(&c.FoundNATS, "found-nats", "nats://nats:4222", "existing read-only event subscription endpoint")
	flag.StringVar(&c.Recorder, "recorder", "/feed-compare", "existing validated per-fixture recorder")
	flag.DurationVar(&c.PollInterval, "poll-interval", time.Minute, "fixture-discovery cadence; ESPN has a separate cache")
	flag.IntVar(&c.MaxParallel, "max-parallel", 32, "maximum simultaneous recorder processes")
	flag.IntVar(&c.MaxCaptures, "max-captures", 512, "campaign-wide recorder-attempt budget")
	flag.Int64Var(&c.MaxBytes, "max-bytes", 16<<30, "campaign evidence stop threshold; active sessions are then canceled")
	flag.BoolVar(&check, "check", false, "discover once without writing evidence or starting recorders")
	flag.Parse()
	var err error
	c.StopAt, err = time.Parse(time.RFC3339, stop)
	if err != nil {
		return errors.New("stop-at must be RFC3339 with a timezone")
	}
	if err = c.validate(time.Now()); err != nil {
		return err
	}
	ctx, stopSignals := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer stopSignals()
	client := &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	discovery, err := NewDiscovery(c.FoundAPI, client)
	if err != nil {
		return err
	}
	if check {
		now := time.Now().UTC()
		if !now.Before(c.StopAt) {
			fmt.Println("campaign check: deadline already reached; no requests made")
			return nil
		}
		ctx, cancelCheck := context.WithDeadline(ctx, c.StopAt)
		defer cancelCheck()
		result, err := discovery.Discover(ctx, now.Add(-5*time.Hour), minTime(now.Add(24*time.Hour), c.StopAt))
		if err != nil {
			return err
		}
		fmt.Printf("campaign check: pairs=%d gaps=%d stop_at=%s\n", len(result.Pairs), len(result.Gaps), c.StopAt.Format(time.RFC3339))
		return nil
	}
	return runCampaign(ctx, c, discovery.Discover, RunRecorder)
}

// main reports a failed coordinator independently from a completed campaign or partial recording.
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// minTime keeps child and discovery windows inside the absolute campaign boundary.
func minTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}
