//go:build eventidentityv2

// event_identity_v2_target_test.go — opt-in RED tests for the accepted FF-076
// target; remove the build tag when the implementation lands.
package monitor

import (
	"context"
	"testing"
	"time"
)

// TestEventIdentityV2_NameOnlyPlayerDebounces requires a usable player name to
// drive ordinary presence votes even when API-Football supplies no player ID.
func TestEventIdentityV2_NameOnlyPlayerDebounces(t *testing.T) {
	kickoff := time.Date(2026, 9, 2, 18, 0, 0, 0, time.UTC)
	fixtureID := int64(1_610_761)
	fRepo := newFakeFixtureRepo()
	_ = fRepo.Upsert(context.Background(), mkActiveFixture(fixtureID, kickoff))
	eRepo := newFakeEventRepo()
	acts := newActs(&fakeFetcher{}, fRepo, eRepo, kickoff.Add(36*time.Minute))
	poll := eventIdentityFixture(
		fixtureID,
		goalWithPlayerEvidence(40, nil, "Vakoun Bayo", 34),
	)

	first := reconcileIdentityPoll(t, acts, poll, "v2-name-only-1")
	reconcileIdentityPoll(t, acts, poll, "v2-name-only-2")
	third := reconcileIdentityPoll(t, acts, poll, "v2-name-only-3")
	if len(first.NewNamedEventIDs) != 1 {
		t.Fatalf("first named IDs = %v, want Firefox warmup for name-only scorer", first.NewNamedEventIDs)
	}
	history := fixtureEventHistory(t, eRepo, fixtureID)
	if len(history) != 1 || history[0].DebounceCount != 3 || !history[0].DownstreamTriggered {
		t.Fatalf("history = %#v, want one confirmed discovery generation", history)
	}
	if len(third.EventsBecameStable) != 1 {
		t.Fatalf("third stable events = %v, want one", third.EventsBecameStable)
	}
}

// TestEventIdentityV2_LaterPlayerIDRetainsGeneration requires provider
// enrichment to update the existing row without resetting its debounce votes.
func TestEventIdentityV2_LaterPlayerIDRetainsGeneration(t *testing.T) {
	kickoff := time.Date(2026, 9, 2, 18, 0, 0, 0, time.UTC)
	fixtureID := int64(1_610_762)
	fRepo := newFakeFixtureRepo()
	_ = fRepo.Upsert(context.Background(), mkActiveFixture(fixtureID, kickoff))
	eRepo := newFakeEventRepo()
	acts := newActs(&fakeFetcher{}, fRepo, eRepo, kickoff.Add(35*time.Minute))
	poll := eventIdentityFixture(
		fixtureID,
		goalWithPlayerEvidence(40, nil, "Vakoun Bayo", 34),
	)

	reconcileIdentityPoll(t, acts, poll, "v2-id-enrichment-1")
	before := fixtureEventHistory(t, eRepo, fixtureID)
	if len(before) != 1 {
		t.Fatalf("initial history rows = %d, want one", len(before))
	}
	originalID := before[0].ID

	playerID := 37_5321
	poll.Events[0] = goalWithPlayerEvidence(40, &playerID, "Vakoun Bayo", 34)
	out := reconcileIdentityPoll(t, acts, poll, "v2-id-enrichment-2")
	after := fixtureEventHistory(t, eRepo, fixtureID)
	if out.NewEventsDetected != 0 || out.UnknownDropped != 0 {
		t.Fatalf("enrichment = new %d unknown_dropped %d, want 0/0",
			out.NewEventsDetected, out.UnknownDropped)
	}
	if len(after) != 1 || after[0].ID != originalID || after[0].DebounceCount != 2 ||
		after[0].Player.ID == nil || *after[0].Player.ID != playerID {
		t.Fatalf("post-enrichment history = %#v, want same enriched UUID at count two", after)
	}
}

// TestEventIdentityV2_MaterialScorerChangeStartsGeneration requires a changed
// search attribution to debounce independently even when the provider reuses
// the old player ID.
func TestEventIdentityV2_MaterialScorerChangeStartsGeneration(t *testing.T) {
	kickoff := time.Date(2026, 9, 2, 18, 0, 0, 0, time.UTC)
	fixtureID := int64(1_610_763)
	playerID := 111
	fRepo := newFakeFixtureRepo()
	_ = fRepo.Upsert(context.Background(), mkActiveFixture(fixtureID, kickoff))
	eRepo := newFakeEventRepo()
	acts := newActs(&fakeFetcher{}, fRepo, eRepo, kickoff.Add(35*time.Minute))
	poll := eventIdentityFixture(
		fixtureID,
		goalWithPlayerEvidence(40, &playerID, "First Attribution", 30),
	)

	for _, workflowID := range []string{"v2-scorer-1", "v2-scorer-2", "v2-scorer-3"} {
		reconcileIdentityPoll(t, acts, poll, workflowID)
	}
	before := fixtureEventHistory(t, eRepo, fixtureID)
	if len(before) != 1 || before[0].DebounceCount != 3 {
		t.Fatalf("original history = %#v, want one confirmed generation", before)
	}
	originalID := before[0].ID

	poll.Events[0] = goalWithPlayerEvidence(40, &playerID, "Corrected Attribution", 30)
	out := reconcileIdentityPoll(t, acts, poll, "v2-scorer-4")
	after := fixtureEventHistory(t, eRepo, fixtureID)
	if out.NewEventsDetected != 1 || len(after) != 2 {
		t.Fatalf("correction = new %d history %d, want one new generation beside old",
			out.NewEventsDetected, len(after))
	}
	for _, stored := range after {
		if stored.ID == originalID && stored.DebounceCount != 2 {
			t.Fatalf("old generation count = %d, want one absence vote to two", stored.DebounceCount)
		}
	}
}
