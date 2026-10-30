// Campaign tests prove finite collection, honest recovery, resource bounds and rescheduling without network calls.
package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// testCampaign supplies a finite local-only configuration; no production endpoints are contacted.
func testCampaign(t *testing.T, stop time.Time) campaignConfig {
	t.Helper()
	return campaignConfig{Version: 1, StopAt: stop.UTC(), Image: "test:immutable", EvidenceDir: t.TempDir(),
		FoundAPI: "http://example.invalid", FoundNATS: "nats://example.invalid:4222", Recorder: "/unused",
		PollInterval: time.Hour, MaxParallel: 1, MaxCaptures: 2, MaxBytes: 64 << 20}
}

// campaignPair fixes identities while allowing a test to control only the match window.
func campaignPair(id int64, kickoff time.Time) Pair {
	return Pair{Fixture: FoundFixture{ID: id, Kickoff: kickoff.UTC(), Home: Team{ID: 1, Name: "Home"}, Away: Team{ID: 2, Name: "Away"}, League: League{ID: 39, Name: "League"}},
		EventID: "123", LeagueSlug: "eng.1", ESPNHome: "Home", ESPNAway: "Away"}
}

// readCampaign reads persisted terminal proof rather than assuming process completion meant success.
func readCampaign(t *testing.T, c campaignConfig) *campaignState {
	t.Helper()
	state, err := loadCampaign(c, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	return state
}

// TestExpiredCampaignMakesNoRequests pins the absolute stop including coordinator restart.
func TestExpiredCampaignMakesNoRequests(t *testing.T) {
	c := testCampaign(t, time.Now().Add(-time.Second))
	discover := func(context.Context, time.Time, time.Time) (DiscoveryResult, error) {
		t.Fatal("expired campaign discovered fixtures")
		return DiscoveryResult{}, nil
	}
	if err := runCampaign(context.Background(), c, discover, nil); err != nil {
		t.Fatal(err)
	}
	state := readCampaign(t, c)
	if state.State != "complete" || state.Reason != "deadline_reached" || state.Attempts != 0 {
		t.Fatalf("bad terminal state: %+v", state)
	}
}

// TestCampaignDeadlineDrainsRecorder keeps the campaign endpoint distinct from full-match success.
func TestCampaignDeadlineDrainsRecorder(t *testing.T) {
	c := testCampaign(t, time.Now().Add(150*time.Millisecond))
	pair := campaignPair(1, time.Now())
	discover := func(context.Context, time.Time, time.Time) (DiscoveryResult, error) {
		return DiscoveryResult{Pairs: []Pair{pair}}, nil
	}
	finished := make(chan struct{})
	record := func(ctx context.Context, _ Pair, options RecorderOptions) RecorderResult {
		options.OnStarted("test-segment", time.Now().UTC())
		<-ctx.Done()
		close(finished)
		return RecorderResult{Status: "interrupted", Reason: "campaign_deadline", Started: true, Finished: true}
	}
	if err := runCampaign(context.Background(), c, discover, record); err != nil {
		t.Fatal(err)
	}
	select {
	case <-finished:
	default:
		t.Fatal("recorder was not drained")
	}
	state := readCampaign(t, c)
	if state.State != "complete" || state.Attempts != 1 || len(state.Captures[1].Segments) != 1 || state.Captures[1].State != "interrupted" {
		t.Fatalf("partial capture misreported: %+v", state)
	}
}

// TestCampaignAccessDenialStopsAndCannotResume refuses source-denial retry loops across restarts.
func TestCampaignAccessDenialStopsAndCannotResume(t *testing.T) {
	c := testCampaign(t, time.Now().Add(time.Hour))
	discover := func(context.Context, time.Time, time.Time) (DiscoveryResult, error) {
		return DiscoveryResult{}, ErrDiscoveryAccessRestricted
	}
	if err := runCampaign(context.Background(), c, discover, nil); err != nil {
		t.Fatal(err)
	}
	if state := readCampaign(t, c); state.State != "stopped" || state.Reason != "access_restricted" {
		t.Fatalf("bad denial state: %+v", state)
	}
	if err := runCampaign(context.Background(), c, func(context.Context, time.Time, time.Time) (DiscoveryResult, error) {
		t.Fatal("denied campaign restarted requests")
		return DiscoveryResult{}, nil
	}, nil); err != nil {
		t.Fatal(err)
	}
}

// TestCampaignBudgetStopsBeforeDiscovery prevents incidental network work after a resource stop.
func TestCampaignBudgetStopsBeforeDiscovery(t *testing.T) {
	c := testCampaign(t, time.Now().Add(time.Hour))
	c.MaxBytes = 1
	if err := runCampaign(context.Background(), c, func(context.Context, time.Time, time.Time) (DiscoveryResult, error) {
		t.Fatal("storage-limited campaign discovered")
		return DiscoveryResult{}, nil
	}, nil); err != nil {
		t.Fatal(err)
	}
	if state := readCampaign(t, c); state.Reason != "storage_budget" {
		t.Fatalf("bad storage state: %+v", state)
	}
}

// TestCampaignResumePreservesInterruptedBaseline refuses to concatenate timing across a process gap.
func TestCampaignResumePreservesInterruptedBaseline(t *testing.T) {
	c := testCampaign(t, time.Now().Add(time.Hour))
	state, err := loadCampaign(c, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	state.Captures[1] = &captureState{Pair: campaignPair(1, time.Now()), Generation: 1, State: "running", OutputDir: "prior-segment"}
	if err := saveCampaign(state); err != nil {
		t.Fatal(err)
	}
	resumed := readCampaign(t, c)
	if got := resumed.Captures[1]; got.State != "waiting" || len(got.Segments) != 1 || got.Segments[0].Result.Reason != "coordinator_restart" {
		t.Fatalf("gap lost: %+v", got)
	}
	changed := c
	changed.Image = "other:source"
	if _, err := loadCampaign(changed, time.Now()); err == nil {
		t.Fatal("accepted changed source identity")
	}
}

// TestRescheduleDoesNotLetOldRecorderOverwriteNewPair keeps delayed completion tied to its generation.
func TestRescheduleDoesNotLetOldRecorderOverwriteNewPair(t *testing.T) {
	now := time.Now().UTC()
	c := testCampaign(t, now.Add(3*time.Hour))
	state, _ := loadCampaign(c, now)
	old := campaignPair(1, now)
	mergeDiscovery(state, DiscoveryResult{Pairs: []Pair{old}}, nil, now)
	state.Captures[1].State = "running"
	canceled := false
	active := map[int64]activeCapture{1: {generation: 1, cancel: func() { canceled = true }}}
	updated := old
	updated.Fixture.Kickoff = now.Add(2 * time.Hour)
	mergeDiscovery(state, DiscoveryResult{Pairs: []Pair{updated}}, active, now)
	result := RecorderResult{Status: "interrupted", Reason: "canceled"}
	handleNotice(state, active, recorderNotice{fixtureID: 1, generation: 1, pair: old, result: &result})
	if got := state.Captures[1]; !canceled || got.Generation != 2 || got.State != "waiting" || !got.Pair.Fixture.Kickoff.Equal(updated.Fixture.Kickoff) || len(got.Segments) != 1 {
		t.Fatalf("reschedule lost: %+v", got)
	}
}

// TestFreshAmbiguityBlocksAnEarlierPair prevents stale planned identities from bypassing discovery.
func TestFreshAmbiguityBlocksAnEarlierPair(t *testing.T) {
	now := time.Now().UTC()
	c := testCampaign(t, now.Add(time.Hour))
	state, _ := loadCampaign(c, now)
	pair := campaignPair(1, now)
	mergeDiscovery(state, DiscoveryResult{Pairs: []Pair{pair}}, nil, now)
	mergeDiscovery(state, DiscoveryResult{Gaps: []DiscoveryGap{{FixtureID: 1, Reason: "ambiguous_match"}}}, nil, now)
	active := map[int64]activeCapture{}
	notices := make(chan recorderNotice, 2)
	startDue(context.Background(), state, active, notices, func(context.Context, Pair, RecorderOptions) RecorderResult {
		t.Error("ambiguous pair started recorder")
		return RecorderResult{}
	}, now)
	if state.Attempts != 0 || len(active) != 0 || state.Captures[1].Reason != "discovery_gap" {
		t.Fatalf("stale pair remained eligible: %+v", state)
	}
	changed := pair
	changed.ESPNHome = "Refined Name"
	mergeDiscovery(state, DiscoveryResult{Pairs: []Pair{changed}}, nil, now)
	if state.Captures[1].Generation != 2 || state.Gaps[1].ResolvedAt.IsZero() {
		t.Fatal("participant refinement did not start a fresh identity baseline")
	}
}

// TestRecorderAccessDenialCancelsSlowDiscoveryAndSiblings proves source refusal is immediate and campaign-wide.
func TestRecorderAccessDenialCancelsSlowDiscoveryAndSiblings(t *testing.T) {
	now := time.Now().UTC()
	c := testCampaign(t, now.Add(time.Hour))
	c.MaxParallel, c.PollInterval = 2, 5*time.Millisecond
	blocked, discoveryCanceled, siblingCanceled := make(chan struct{}), make(chan struct{}), make(chan struct{})
	calls := 0
	discover := func(ctx context.Context, _, _ time.Time) (DiscoveryResult, error) {
		calls++
		if calls == 1 {
			return DiscoveryResult{Pairs: []Pair{campaignPair(1, now), campaignPair(2, now)}}, nil
		}
		close(blocked)
		<-ctx.Done()
		close(discoveryCanceled)
		return DiscoveryResult{}, ctx.Err()
	}
	record := func(ctx context.Context, pair Pair, _ RecorderOptions) RecorderResult {
		if pair.Fixture.ID == 1 {
			<-blocked
			return RecorderResult{Status: "failed", Reason: "access_restricted"}
		}
		<-ctx.Done()
		close(siblingCanceled)
		return RecorderResult{Status: "interrupted", Reason: "canceled"}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := runCampaign(ctx, c, discover, record); err != nil {
		t.Fatal(err)
	}
	select {
	case <-discoveryCanceled:
	default:
		t.Fatal("slow discovery continued after source refusal")
	}
	select {
	case <-siblingCanceled:
	default:
		t.Fatal("sibling recorder continued after source refusal")
	}
	state := readCampaign(t, c)
	if state.State != "stopped" || state.Reason != "access_restricted" {
		t.Fatalf("access stop overwritten during drain: %+v", state)
	}
}

// TestCampaignConfigurationBounds pins the resource contract and the following-Monday absolute endpoint.
func TestCampaignConfigurationBounds(t *testing.T) {
	now := time.Date(2026, 10, 30, 8, 0, 0, 0, time.UTC)
	c := testCampaign(t, time.Date(2026, 11, 10, 5, 0, 0, 0, time.UTC))
	c.PollInterval = time.Minute
	if err := c.validate(now); err != nil {
		t.Fatal(err)
	}
	c.MaxParallel = 33
	if err := c.validate(now); err == nil {
		t.Fatal("accepted excess concurrency")
	}
	c.MaxParallel = 1
	c.StopAt = now.Add(15 * 24 * time.Hour)
	if err := c.validate(now); err == nil {
		t.Fatal("accepted unbounded campaign")
	}
}

// TestCampaignBytesRejectsSymlinks proves disk accounting cannot silently follow outside files.
func TestCampaignBytesRejectsSymlinks(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "data"), []byte("known"), 0600); err != nil {
		t.Fatal(err)
	}
	if n, err := campaignBytes(root); err != nil || n != 5 {
		t.Fatalf("bytes=%d err=%v", n, err)
	}
	if err := os.Symlink("/outside", filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	if _, err := campaignBytes(root); err == nil {
		t.Fatal("followed evidence symlink")
	}
}

// TestRateLimitPreservesPartialDiscovery records gaps without launching new requests against a closed allowance.
func TestRateLimitPreservesPartialDiscovery(t *testing.T) {
	c := testCampaign(t, time.Now().Add(100*time.Millisecond))
	discover := func(context.Context, time.Time, time.Time) (DiscoveryResult, error) {
		return DiscoveryResult{Gaps: []DiscoveryGap{{FixtureID: 1, Reason: "rate_limited"}}}, &DiscoveryHTTPError{StatusCode: 429, RetryAfter: time.Hour, Source: "espn"}
	}
	if err := runCampaign(context.Background(), c, discover, func(context.Context, Pair, RecorderOptions) RecorderResult {
		t.Fatal("rate limit started recorder")
		return RecorderResult{}
	}); err != nil {
		t.Fatal(err)
	}
	state := readCampaign(t, c)
	if state.Gaps[1].Reason != "rate_limited" || state.DiscoveryBlockedUntil.IsZero() || state.Attempts != 0 {
		t.Fatalf("lost quota evidence: %+v", state)
	}
}
