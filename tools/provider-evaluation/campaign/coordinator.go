// Coordinator state preserves skipped identities, interrupted segments and finite campaign completion.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"sync/atomic"
	"syscall"
	"time"
)

type discoverFunc func(context.Context, time.Time, time.Time) (DiscoveryResult, error)
type recordFunc func(context.Context, Pair, RecorderOptions) RecorderResult

// campaignSegment keeps the original pair attached to each independent timing baseline.
type campaignSegment struct {
	Generation int            `json:"generation"`
	Pair       Pair           `json:"pair"`
	Result     RecorderResult `json:"result"`
}

type captureState struct {
	Pair       Pair              `json:"pair"`
	Generation int               `json:"generation"`
	State      string            `json:"state"`
	Reason     string            `json:"reason,omitempty"`
	OutputDir  string            `json:"output_dir,omitempty"`
	StartedAt  time.Time         `json:"started_at,omitempty"`
	Segments   []campaignSegment `json:"segments,omitempty"`
}

type gapState struct {
	Reason     string    `json:"reason"`
	FirstSeen  time.Time `json:"first_seen"`
	LastSeen   time.Time `json:"last_seen"`
	ResolvedAt time.Time `json:"resolved_at,omitempty"`
}

// campaignState is a bounded, atomic operator snapshot, not a new application database.
type campaignState struct {
	Config                campaignConfig          `json:"config"`
	State                 string                  `json:"state"`
	Reason                string                  `json:"reason,omitempty"`
	StartedAt             time.Time               `json:"started_at"`
	UpdatedAt             time.Time               `json:"updated_at"`
	LastDiscoveryAt       time.Time               `json:"last_discovery_at,omitempty"`
	LastGoodDiscoveryAt   time.Time               `json:"last_good_discovery_at,omitempty"`
	LastDiscoveryReason   string                  `json:"last_discovery_reason,omitempty"`
	DiscoveryBlockedUntil time.Time               `json:"discovery_blocked_until,omitempty"`
	Attempts              int                     `json:"attempts"`
	EvidenceBytes         int64                   `json:"evidence_bytes"`
	Captures              map[int64]*captureState `json:"captures"`
	Gaps                  map[int64]gapState      `json:"gaps"`
}

type activeCapture struct {
	generation int
	cancel     context.CancelFunc
}

type recorderNotice struct {
	fixtureID  int64
	generation int
	pair       Pair
	output     string
	startedAt  time.Time
	result     *RecorderResult
}

// discoveryNotice keeps potentially slow HTTP outside the recorder-control loop.
type discoveryNotice struct {
	startedAt time.Time
	result    DiscoveryResult
	err       error
}

// loadCampaign refuses changed configuration and preserves crash gaps on an approved restart.
func loadCampaign(c campaignConfig, now time.Time) (*campaignState, error) {
	file, err := os.Open(filepath.Join(c.EvidenceDir, "campaign.json"))
	if errors.Is(err, os.ErrNotExist) {
		return &campaignState{Config: c, State: "running", StartedAt: now, Captures: map[int64]*captureState{}, Gaps: map[int64]gapState{}}, nil
	}
	if err != nil {
		return nil, errors.New("cannot open campaign state")
	}
	defer file.Close()
	var state campaignState
	if err = json.NewDecoder(io.LimitReader(file, 4<<20)).Decode(&state); err != nil || !reflect.DeepEqual(state.Config, c) || state.Captures == nil || state.Gaps == nil {
		return nil, errors.New("invalid campaign state or changed configuration")
	}
	for _, capture := range state.Captures {
		if capture.State == "starting" || capture.State == "running" {
			capture.Segments = append(capture.Segments, campaignSegment{Generation: capture.Generation, Pair: capture.Pair,
				Result: RecorderResult{Status: "interrupted", Reason: "coordinator_restart", OutputDir: capture.OutputDir, StartedAt: capture.StartedAt, EndedAt: now}})
			capture.State, capture.Reason = "waiting", "coordinator_restart"
		}
	}
	if state.State != "complete" && state.State != "stopped" {
		state.State, state.Reason = "running", ""
	}
	return &state, nil
}

// saveCampaign publishes complete snapshots, never partially written JSON after interruption.
func saveCampaign(state *campaignState) error {
	state.UpdatedAt = time.Now().UTC()
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil || len(data) > 4<<20 {
		return errors.New("campaign snapshot exceeds its bounded format")
	}
	temporary, err := os.CreateTemp(state.Config.EvidenceDir, ".campaign-*.tmp")
	if err != nil {
		return errors.New("cannot create campaign snapshot")
	}
	name := temporary.Name()
	defer os.Remove(name)
	if _, err = temporary.Write(data); err == nil {
		err = temporary.Sync()
	}
	if closeErr := temporary.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(name, filepath.Join(state.Config.EvidenceDir, "campaign.json"))
	}
	if err != nil {
		return errors.New("cannot commit campaign snapshot")
	}
	return nil
}

// campaignBytes measures only the private mount; symlinks cannot escape its accounting.
func campaignBytes(root string) (int64, error) {
	var total int64
	err := filepath.WalkDir(root, func(_ string, entry fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return errors.New("symlink in campaign evidence")
		}
		if !entry.IsDir() {
			info, err := entry.Info()
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			if err != nil {
				return err
			}
			total += info.Size()
		}
		return nil
	})
	return total, err
}

// mergeDiscovery retains coverage gaps and treats a large reschedule as a new recording baseline.
func mergeDiscovery(state *campaignState, found DiscoveryResult, active map[int64]activeCapture, now time.Time) {
	for _, gap := range found.Gaps {
		if _, exists := state.Gaps[gap.FixtureID]; !exists && len(state.Gaps) >= 1024 {
			continue
		}
		previous := state.Gaps[gap.FixtureID]
		if previous.FirstSeen.IsZero() {
			previous.FirstSeen = now
		}
		previous.Reason, previous.LastSeen, previous.ResolvedAt = gap.Reason, now, time.Time{}
		state.Gaps[gap.FixtureID] = previous
	}
	for _, pair := range found.Pairs {
		if gap, exists := state.Gaps[pair.Fixture.ID]; exists {
			gap.ResolvedAt = now
			state.Gaps[pair.Fixture.ID] = gap
		}
		capture, exists := state.Captures[pair.Fixture.ID]
		if !exists {
			if len(state.Captures) >= 512 {
				continue
			}
			state.Captures[pair.Fixture.ID] = &captureState{Pair: pair, Generation: 1, State: "waiting"}
			continue
		}
		changed := pair.EventID != capture.Pair.EventID || pair.LeagueSlug != capture.Pair.LeagueSlug ||
			pair.Fixture.Home != capture.Pair.Fixture.Home || pair.Fixture.Away != capture.Pair.Fixture.Away ||
			pair.ESPNHome != capture.Pair.ESPNHome || pair.ESPNAway != capture.Pair.ESPNAway ||
			pair.Fixture.League.ID != capture.Pair.Fixture.League.ID ||
			pair.Fixture.Kickoff.Sub(capture.Pair.Fixture.Kickoff).Abs() > 15*time.Minute
		if changed {
			if running, ok := active[pair.Fixture.ID]; ok {
				running.cancel()
			}
			capture.Generation++
			capture.State, capture.Reason, capture.OutputDir, capture.StartedAt = "waiting", "identity_or_schedule_changed", "", time.Time{}
		}
		capture.Pair = pair
	}
}

// handleNotice verifies real recorder startup and preserves each terminal segment before reuse.
func handleNotice(state *campaignState, active map[int64]activeCapture, notice recorderNotice) bool {
	capture := state.Captures[notice.fixtureID]
	if capture == nil {
		return false
	}
	if notice.result == nil {
		if capture.Generation == notice.generation {
			capture.State, capture.OutputDir, capture.StartedAt = "running", notice.output, notice.startedAt
			fmt.Printf("recording verified: fixture=%d espn=%s\n", notice.fixtureID, notice.pair.EventID)
		}
		return false
	}
	if running, exists := active[notice.fixtureID]; exists && running.generation == notice.generation {
		delete(active, notice.fixtureID)
	}
	capture.Segments = append(capture.Segments, campaignSegment{Generation: notice.generation, Pair: notice.pair, Result: *notice.result})
	if capture.Generation == notice.generation {
		capture.State, capture.Reason, capture.OutputDir = notice.result.Status, notice.result.Reason, notice.result.OutputDir
	}
	fmt.Printf("recording terminal: fixture=%d status=%s reason=%s\n", notice.fixtureID, notice.result.Status, notice.result.Reason)
	return notice.result.Reason == "access_restricted"
}

// startDue uses kickoff order and finite attempt/concurrency budgets without inventing late coverage.
func startDue(ctx context.Context, state *campaignState, active map[int64]activeCapture, notices chan<- recorderNotice, record recordFunc, now time.Time) {
	ids := make([]int64, 0, len(state.Captures))
	for id := range state.Captures {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool {
		left, right := state.Captures[ids[i]].Pair.Fixture.Kickoff, state.Captures[ids[j]].Pair.Fixture.Kickoff
		if left.Equal(right) {
			return ids[i] < ids[j]
		}
		return left.Before(right)
	})
	for _, id := range ids {
		capture := state.Captures[id]
		if capture.State != "waiting" || !now.Before(state.Config.StopAt) {
			continue
		}
		if _, exists := active[id]; exists {
			continue
		}
		if gap, exists := state.Gaps[id]; exists && gap.ResolvedAt.IsZero() {
			capture.Reason = "discovery_gap"
			continue
		}
		start := capture.Pair.Fixture.Kickoff.Add(-10 * time.Minute)
		if now.Before(start) {
			continue
		}
		if !now.Before(start.Add(5 * time.Hour)) {
			capture.State, capture.Reason = "skipped", "recording_window_expired"
			continue
		}
		if state.Attempts >= state.Config.MaxCaptures {
			capture.State, capture.Reason = "skipped", "capture_budget"
			continue
		}
		if len(active) >= state.Config.MaxParallel {
			capture.Reason = "capacity_wait"
			continue
		}
		childCtx, cancel := context.WithCancel(ctx)
		pair, generation := capture.Pair, capture.Generation
		active[id] = activeCapture{generation: generation, cancel: cancel}
		capture.State, capture.Reason = "starting", ""
		state.Attempts++
		options := RecorderOptions{Binary: state.Config.Recorder, EvidenceDir: state.Config.EvidenceDir,
			FoundAPI: state.Config.FoundAPI, FoundNATS: state.Config.FoundNATS, FoundEnv: "prod", StopAt: state.Config.StopAt,
			OnStarted: func(dir string, at time.Time) {
				notices <- recorderNotice{fixtureID: id, generation: generation, pair: pair, output: dir, startedAt: at}
			}}
		go func() {
			defer cancel()
			result := record(childCtx, pair, options)
			notices <- recorderNotice{fixtureID: id, generation: generation, pair: pair, result: &result}
		}()
	}
}

// runCampaign owns one locked evidence directory and exits at the explicit stop even between matches.
func runCampaign(parent context.Context, c campaignConfig, discover discoverFunc, record recordFunc) error {
	if err := os.MkdirAll(c.EvidenceDir, 0700); err != nil {
		return errors.New("cannot create campaign directory")
	}
	lock, err := os.OpenFile(filepath.Join(c.EvidenceDir, ".campaign.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return errors.New("cannot open campaign lock")
	}
	defer lock.Close()
	if syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != nil {
		return errors.New("campaign already has a coordinator")
	}
	state, err := loadCampaign(c, time.Now().UTC())
	if err != nil {
		return err
	}
	if state.State == "complete" || state.State == "stopped" || !time.Now().Before(c.StopAt) {
		if !time.Now().Before(c.StopAt) && state.State != "stopped" {
			state.State, state.Reason = "complete", "deadline_reached"
		}
		if err := saveCampaign(state); err != nil {
			return err
		}
		fmt.Printf("campaign terminal: state=%s reason=%s attempts=%d\n", state.State, state.Reason, state.Attempts)
		return nil
	}
	ctx, cancel := context.WithDeadline(parent, c.StopAt)
	defer cancel()
	active := map[int64]activeCapture{}
	notices := make(chan recorderNotice, c.MaxParallel*2)
	discovered := make(chan discoveryNotice, 1)
	discoveryPending := false
	var accessDenied atomic.Bool
	guardedRecord := func(ctx context.Context, pair Pair, options RecorderOptions) RecorderResult {
		result := record(ctx, pair, options)
		if result.Reason == "access_restricted" {
			accessDenied.Store(true)
			cancel()
		}
		return result
	}
	ticker := time.NewTicker(c.PollInterval)
	defer ticker.Stop()
	tick := make(chan time.Time, 1)
	tick <- time.Now().UTC()
	if err := saveCampaign(state); err != nil {
		return err
	}
	fmt.Printf("campaign started: stop_at=%s max_parallel=%d max_captures=%d\n", c.StopAt.Format(time.RFC3339), c.MaxParallel, c.MaxCaptures)
	state.State, state.Reason = "running", ""
	running := true
	for running {
		select {
		case <-ctx.Done():
			if accessDenied.Load() {
				state.State, state.Reason = "stopped", "access_restricted"
			} else if !time.Now().Before(c.StopAt) {
				state.State, state.Reason = "complete", "deadline_reached"
			} else {
				state.State, state.Reason = "interrupted", "coordinator_canceled"
			}
			running = false
		case notice := <-notices:
			if handleNotice(state, active, notice) {
				state.State, state.Reason, running = "stopped", "access_restricted", false
			}
		case <-ticker.C:
			select {
			case tick <- time.Now().UTC():
			default:
			}
		case now := <-tick:
			state.EvidenceBytes, err = campaignBytes(c.EvidenceDir)
			if err != nil {
				state.State, state.Reason, running = "stopped", "evidence_unreadable", false
				break
			}
			if state.EvidenceBytes >= c.MaxBytes {
				state.State, state.Reason, running = "stopped", "storage_budget", false
				break
			}
			if discoveryPending || now.Before(state.DiscoveryBlockedUntil) {
				break
			}
			state.LastDiscoveryAt = now
			discoveryPending = true
			go func() {
				result, err := discover(ctx, now.Add(-5*time.Hour), minTime(now.Add(24*time.Hour), c.StopAt))
				if errors.Is(err, ErrDiscoveryAccessRestricted) {
					accessDenied.Store(true)
					cancel()
				}
				discovered <- discoveryNotice{startedAt: now, result: result, err: err}
			}()
		case observation := <-discovered:
			discoveryPending = false
			mergeDiscovery(state, observation.result, active, observation.startedAt)
			if observation.err != nil {
				state.LastDiscoveryReason = "discovery_unavailable"
				var response *DiscoveryHTTPError
				if errors.As(observation.err, &response) && response.StatusCode == 429 {
					delay := response.RetryAfter
					if delay <= 0 {
						delay = 15 * time.Minute
					}
					state.DiscoveryBlockedUntil = time.Now().UTC().Add(delay)
					state.LastDiscoveryReason = "rate_limited"
				}
				if errors.Is(observation.err, ErrDiscoveryAccessRestricted) {
					state.State, state.Reason, running = "stopped", "access_restricted", false
				}
			} else {
				state.LastGoodDiscoveryAt, state.LastDiscoveryReason = time.Now().UTC(), ""
				state.DiscoveryBlockedUntil = time.Time{}
			}
			if running && observation.err == nil {
				startDue(ctx, state, active, notices, guardedRecord, time.Now().UTC())
			}
			fmt.Printf("campaign observed: pairs=%d active=%d gaps=%d evidence_bytes=%d last_good=%s\n", len(state.Captures), len(active), len(state.Gaps), state.EvidenceBytes, state.LastGoodDiscoveryAt.Format(time.RFC3339))
		}
		if err := saveCampaign(state); err != nil {
			cancel()
			for len(active) > 0 {
				handleNotice(state, active, <-notices)
			}
			if discoveryPending {
				<-discovered
			}
			return err
		}
	}
	cancel()
	for len(active) > 0 {
		handleNotice(state, active, <-notices)
	}
	if discoveryPending {
		<-discovered
	}
	if accessDenied.Load() {
		state.State, state.Reason = "stopped", "access_restricted"
	}
	if err := saveCampaign(state); err != nil {
		return err
	}
	fmt.Printf("campaign terminal: state=%s reason=%s attempts=%d\n", state.State, state.Reason, state.Attempts)
	return nil
}
