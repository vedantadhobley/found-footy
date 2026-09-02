// event_identity_v2_characterization_test.go — pre-FF-076 behavior at the
// player-evidence and clock-tolerance boundaries that Event Identity v2 replaces.
package monitor

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/vedantadhobley/found-footy/internal/domain/event"
	"github.com/vedantadhobley/found-footy/internal/infra/apifootball"
)

func eventIdentityFixture(id int64, goal apifootball.APIFixtureEvent) apifootball.APIFixture {
	return apifootball.APIFixture{
		Fixture: apifootball.APIFixtureFixture{
			ID: id, Status: apifootball.APIFixtureStatus{Short: "1h"},
		},
		Teams: apifootball.APIFixtureTeams{
			Home: apifootball.APIFixtureTeam{ID: 40, Name: "Home Canonical"},
			Away: apifootball.APIFixtureTeam{ID: 42, Name: "Away Canonical"},
		},
		Goals:  apifootball.APIFixtureGoals{Home: pi(1), Away: pi(0)},
		Events: []apifootball.APIFixtureEvent{goal},
	}
}

func goalWithPlayerEvidence(teamID int, playerID *int, playerName string, minute int) apifootball.APIFixtureEvent {
	name := playerName
	return apifootball.APIFixtureEvent{
		Time:   apifootball.APIFixtureEventTime{Elapsed: minute},
		Team:   apifootball.APIFixtureTeam{ID: teamID, Name: "Nested Event Team"},
		Player: apifootball.APIFixturePlayerRef{ID: playerID, Name: &name},
		Type:   apifootball.EventTypeGoal,
		Detail: apifootball.DetailNormalGoal,
	}
}

func reconcileIdentityPoll(
	t *testing.T,
	acts *Activities,
	fixturePoll apifootball.APIFixture,
	workflowID string,
) ReconcileFixtureOutput {
	t.Helper()
	out, err := acts.ReconcileFixture(context.Background(), ReconcileFixtureInput{
		APIFixture: fixturePoll,
		WorkflowID: workflowID,
	})
	if err != nil {
		t.Fatalf("ReconcileFixture(%s): %v", workflowID, err)
	}
	return out
}

func fixtureEventHistory(t *testing.T, repo *fakeEventRepo, fixtureID int64) []*event.Event {
	t.Helper()
	events, err := repo.ListAllByFixture(context.Background(), fixtureID)
	if err != nil {
		t.Fatalf("ListAllByFixture(%d): %v", fixtureID, err)
	}
	return events
}

// TestCurrentIdentity_NameWithoutPlayerIDStaysAtDebounceZero pins FF-076's
// production behavior. The name is stored, but Player.Known rejects the row,
// so it casts no presence vote and does not warm or start discovery.
func TestCurrentIdentity_NameWithoutPlayerIDStaysAtDebounceZero(t *testing.T) {
	kickoff := time.Date(2026, 9, 2, 18, 0, 0, 0, time.UTC)
	fixtureID := int64(1_600_761)
	fRepo := newFakeFixtureRepo()
	_ = fRepo.Upsert(context.Background(), mkActiveFixture(fixtureID, kickoff))
	eRepo := newFakeEventRepo()
	acts := newActs(&fakeFetcher{}, fRepo, eRepo, kickoff.Add(35*time.Minute))
	poll := eventIdentityFixture(
		fixtureID,
		goalWithPlayerEvidence(40, nil, "Vakoun Bayo", 34),
	)

	first := reconcileIdentityPoll(t, acts, poll, "name-only-1")
	second := reconcileIdentityPoll(t, acts, poll, "name-only-2")
	if first.NewEventsDetected != 1 || len(first.NewNamedEventIDs) != 0 {
		t.Fatalf("first poll = new %d named %v, want one placeholder and no warmup",
			first.NewEventsDetected, first.NewNamedEventIDs)
	}
	if second.NewEventsDetected != 0 || len(second.EventsBecameStable) != 0 {
		t.Fatalf("second poll = new %d stable %v, want unchanged placeholder",
			second.NewEventsDetected, second.EventsBecameStable)
	}

	history := fixtureEventHistory(t, eRepo, fixtureID)
	if len(history) != 1 {
		t.Fatalf("history rows = %d, want one", len(history))
	}
	stored := history[0]
	if stored.NaturalKey != "40_unknown_goal_1" || stored.DebounceCount != 0 || stored.DownstreamTriggered {
		t.Fatalf("stored = key %q count %d triggered %v, want unknown key/0/false",
			stored.NaturalKey, stored.DebounceCount, stored.DownstreamTriggered)
	}
	if stored.Player.Name == nil || *stored.Player.Name != "Vakoun Bayo" {
		t.Fatalf("stored player name = %v, want retained name", stored.Player.Name)
	}
}

// TestCurrentIdentity_LaterPlayerIDReplacesNameOnlyRow pins the second half of
// FF-076. Adding an ID moves the same name into another natural-key group; the
// debounce-zero placeholder is hard-deleted and a new UUID starts at count one.
func TestCurrentIdentity_LaterPlayerIDReplacesNameOnlyRow(t *testing.T) {
	kickoff := time.Date(2026, 9, 2, 18, 0, 0, 0, time.UTC)
	fixtureID := int64(1_600_762)
	fRepo := newFakeFixtureRepo()
	_ = fRepo.Upsert(context.Background(), mkActiveFixture(fixtureID, kickoff))
	eRepo := newFakeEventRepo()
	acts := newActs(&fakeFetcher{}, fRepo, eRepo, kickoff.Add(35*time.Minute))
	poll := eventIdentityFixture(
		fixtureID,
		goalWithPlayerEvidence(40, nil, "Vakoun Bayo", 34),
	)

	reconcileIdentityPoll(t, acts, poll, "id-enrichment-1")
	before := fixtureEventHistory(t, eRepo, fixtureID)
	if len(before) != 1 {
		t.Fatalf("initial history rows = %d, want one", len(before))
	}
	placeholderID := before[0].ID

	playerID := 37_5321
	poll.Events[0] = goalWithPlayerEvidence(40, &playerID, "Vakoun Bayo", 34)
	out := reconcileIdentityPoll(t, acts, poll, "id-enrichment-2")
	if out.NewEventsDetected != 1 || out.UnknownDropped != 1 {
		t.Fatalf("enrichment = new %d unknown_dropped %d, want 1/1",
			out.NewEventsDetected, out.UnknownDropped)
	}
	after := fixtureEventHistory(t, eRepo, fixtureID)
	if len(after) != 1 || after[0].ID == placeholderID || after[0].DebounceCount != 1 {
		t.Fatalf("post-enrichment history = %#v, want one replacement UUID at count one", after)
	}
}

// TestCurrentIdentity_SixMinuteMoveStartsAnotherGeneration captures the exact
// boundary immediately above eventIdentityClockTolerance. It is evidence, not
// the target decision: the production audit determines the v2 ambiguity rule.
func TestCurrentIdentity_SixMinuteMoveStartsAnotherGeneration(t *testing.T) {
	kickoff := time.Date(2026, 9, 2, 18, 0, 0, 0, time.UTC)
	fixtureID := int64(1_600_763)
	playerID := 111
	fRepo := newFakeFixtureRepo()
	_ = fRepo.Upsert(context.Background(), mkActiveFixture(fixtureID, kickoff))
	eRepo := newFakeEventRepo()
	acts := newActs(&fakeFetcher{}, fRepo, eRepo, kickoff.Add(37*time.Minute))
	poll := eventIdentityFixture(
		fixtureID,
		goalWithPlayerEvidence(40, &playerID, "Player One", 30),
	)

	reconcileIdentityPoll(t, acts, poll, "clock-boundary-1")
	before := fixtureEventHistory(t, eRepo, fixtureID)
	if len(before) != 1 {
		t.Fatalf("initial history rows = %d, want one", len(before))
	}
	originalID := before[0].ID

	poll.Events[0] = goalWithPlayerEvidence(40, &playerID, "Player One", 36)
	out := reconcileIdentityPoll(t, acts, poll, "clock-boundary-2")
	if out.NewEventsDetected != 1 || len(out.EventsRemoved) != 1 {
		t.Fatalf("six-minute move = new %d removed %v, want one replacement and one removal",
			out.NewEventsDetected, out.EventsRemoved)
	}
	history := fixtureEventHistory(t, eRepo, fixtureID)
	if len(history) != 2 {
		t.Fatalf("history rows = %d, want two generations", len(history))
	}
	var foundOriginal, foundReplacement bool
	for _, stored := range history {
		if stored.ID == originalID {
			foundOriginal = stored.Removed
		} else if stored.ID != uuid.Nil && !stored.Removed && stored.Minute == 36 {
			foundReplacement = true
		}
	}
	if !foundOriginal || !foundReplacement {
		t.Fatalf("history did not retain removed original plus live replacement: %#v", history)
	}
}
