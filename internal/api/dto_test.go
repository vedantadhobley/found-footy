// dto_test.go — mapper unit tests (no HTTP, no DB).
package api

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/vedantadhobley/found-footy/internal/contract/eventpresentation"
	"github.com/vedantadhobley/found-footy/internal/domain/event"
	"github.com/vedantadhobley/found-footy/internal/domain/fixture"
)

// TestDeriveLastActivity — last_activity_at is max(activation, first terminal
// observation, latest known-scorer event); direct-complete legacy rows fall back
// to completed_at and unknown-scorer placeholders stay excluded.
func TestDeriveLastActivity(t *testing.T) {
	t0 := time.Date(2026, 8, 14, 15, 0, 0, 0, time.UTC)
	tGoal := t0.Add(20 * time.Minute)
	tLaterUnknown := t0.Add(50 * time.Minute)
	tDone := t0.Add(100 * time.Minute)
	tRetired := tDone.Add(time.Hour)

	id, name := 7, "Scorer"
	known := func(fs time.Time) *event.Event {
		return &event.Event{Player: event.Player{ID: &id, Name: &name}, FirstSeenAt: fs}
	}
	unknown := func(fs time.Time) *event.Event {
		return &event.Event{Player: event.Player{}, FirstSeenAt: fs}
	}
	fActive := &fixture.Fixture{ActivatedAt: &t0}

	// staging (no activation, no events) → nil
	if got := deriveLastActivity(&fixture.Fixture{}, nil); got != nil {
		t.Errorf("staging: got %v, want nil", got)
	}
	// activated, no events → activation time (the floor)
	if got := deriveLastActivity(fActive, nil); got == nil || !got.Equal(t0) {
		t.Errorf("activated-only: got %v, want %v", got, t0)
	}
	// activated + a known goal → the goal's first-seen
	if got := deriveLastActivity(fActive, []*event.Event{known(tGoal)}); got == nil || !got.Equal(tGoal) {
		t.Errorf("known goal: got %v, want %v", got, tGoal)
	}
	// a LATER unknown-scorer placeholder must NOT count → still the known goal
	if got := deriveLastActivity(fActive, []*event.Event{known(tGoal), unknown(tLaterUnknown)}); got == nil || !got.Equal(tGoal) {
		t.Errorf("unknown excluded: got %v, want %v", got, tGoal)
	}
	// Graceful completion keeps terminal observation as recency even though the
	// process row moves to completed an hour later.
	fDone := &fixture.Fixture{
		State: fixture.StateCompleted, ActivatedAt: &t0,
		TerminalObservedAt: &tDone, CompletedAt: &tRetired,
	}
	if got := deriveLastActivity(fDone, []*event.Event{known(tGoal)}); got == nil || !got.Equal(tDone) {
		t.Errorf("graceful completion: got %v, want %v", got, tDone)
	}
	fDone.LastActivityAt = &t0
	if got := deriveLastActivity(fDone, []*event.Event{known(tGoal)}); got == nil || !got.Equal(tGoal) {
		t.Errorf("archive recovery: got %v, want surviving goal %v", got, tGoal)
	}
	if got := deriveLastActivity(fDone, nil); got == nil || !got.Equal(t0) {
		t.Errorf("archive recovery without goals: got %v, want activation %v", got, t0)
	}
	// Fresh historical and pre-migration completed rows have no observation.
	fLegacy := &fixture.Fixture{State: fixture.StateCompleted, ActivatedAt: &t0, CompletedAt: &tDone}
	if got := deriveLastActivity(fLegacy, nil); got == nil || !got.Equal(tDone) {
		t.Errorf("legacy completion: got %v, want %v", got, tDone)
	}
}

// TestToPenaltyDTO — a shootout maps to {home, away} only when BOTH sides have
// a penalty score; anything else (no shootout, or a half-populated poll) is nil.
func TestToPenaltyDTO(t *testing.T) {
	p := func(n int) *int { return &n }

	if got := toPenaltyDTO(nil, nil); got != nil {
		t.Errorf("no shootout → nil, got %+v", got)
	}
	if got := toPenaltyDTO(p(5), nil); got != nil {
		t.Errorf("home-only → nil, got %+v", got)
	}
	if got := toPenaltyDTO(nil, p(6)); got != nil {
		t.Errorf("away-only → nil, got %+v", got)
	}
	got := toPenaltyDTO(p(5), p(6))
	if got == nil || got.Home != 5 || got.Away != 6 {
		t.Errorf("shootout → {5,6}, got %+v", got)
	}
}

func TestToFixtureDTOEmbedsPresentationProjection(t *testing.T) {
	minute := 62
	f := fixture.New(
		1530158,
		fixture.APIStatus{Short: "2h", Long: "Second Half"},
		time.Date(2026, 8, 30, 18, 0, 0, 0, time.UTC),
		fixture.Team{ID: 1, Name: "Home"},
		fixture.Team{ID: 2, Name: "Away"},
		fixture.League{ID: 3, Name: "League", Season: 2026, Round: "Regular Season - 5"},
	)
	f.APIElapsed = &minute

	body, err := json.Marshal(toFixtureDTO(f, nil, nil))
	if err != nil {
		t.Fatalf("marshal fixture DTO: %v", err)
	}
	var got map[string]any
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("unmarshal fixture DTO: %v", err)
	}
	if got["presentation_state"] != "playing" || got["display"] != "clock" {
		t.Fatalf("presentation fields = state %v display %v, want playing/clock", got["presentation_state"], got["display"])
	}
	clock, ok := got["clock"].(map[string]any)
	if !ok || clock["minute"] != float64(62) {
		t.Fatalf("clock = %#v, want minute 62", got["clock"])
	}
	status, ok := got["status"].(map[string]any)
	if !ok || status["short"] != "2H" || status["long"] != "Second Half" {
		t.Fatalf("status = %#v, want normalized 2H/Second Half", got["status"])
	}
	if _, exists := status["elapsed"]; exists {
		t.Fatal("status retained legacy elapsed field; clock must be the only clock projection")
	}
	league, ok := got["league"].(map[string]any)
	if !ok || league["priority"] != float64(3) || league["round_label"] != "Matchweek 5" || league["round_kind"] != "regular_season" {
		t.Fatalf("league presentation = %#v, want priority 3 / Matchweek 5 / regular_season", got["league"])
	}
	f.League.Priority = 17
	if native := toFixtureDTO(f, nil, nil); native.League.Priority != 17 {
		t.Fatal("explicit competition priority was replaced with its canonical identity")
	}
}

// TestToEventDTO_Assist — the assister surfaces on the event DTO when present,
// null when the vendor reported none (independent of the scorer).
func TestToEventDTO_Assist(t *testing.T) {
	id, name := 7, "Scorer"
	aid, aname := 8, "Assister"
	base := func(assist event.Player) *event.Event {
		return &event.Event{
			FixtureID: 1, Type: event.Type("goal"),
			Player: event.Player{ID: &id, Name: &name}, Assist: assist,
		}
	}
	// with an assister → populated
	withAssist := base(event.Player{ID: &aid, Name: &aname})
	d := toEventDTO(withAssist, nil, false, eventpresentation.Basic(withAssist))
	if d.Assist == nil || d.Assist.ID == nil || *d.Assist.ID != 8 || d.Assist.Name != "Assister" {
		t.Errorf("with assist: got %+v, want {8, Assister}", d.Assist)
	}
	// no assister → nil
	withoutAssist := base(event.Player{})
	if d := toEventDTO(withoutAssist, nil, false, eventpresentation.Basic(withoutAssist)); d.Assist != nil {
		t.Errorf("no assist: got %+v, want nil", d.Assist)
	}
}

func TestToEventDTO_PresentationStateSeparatesUnknownFromConfirming(t *testing.T) {
	knownID, knownName := 7, "Scorer"
	known := &event.Event{Player: event.Player{ID: &knownID, Name: &knownName}}
	unknown := &event.Event{}

	knownDTO := toEventDTO(known, nil, false, eventpresentation.Basic(known))
	unknownDTO := toEventDTO(unknown, nil, false, eventpresentation.Basic(unknown))
	if knownDTO.Phase != "detected" || unknownDTO.Phase != "detected" {
		t.Fatalf("compatibility phases = known %q unknown %q, want detected/detected", knownDTO.Phase, unknownDTO.Phase)
	}
	if knownDTO.PresentationState != eventpresentation.StateConfirming ||
		unknownDTO.PresentationState != eventpresentation.StateUnidentified {
		t.Fatalf("presentation states = known %q unknown %q, want confirming/unidentified",
			knownDTO.PresentationState, unknownDTO.PresentationState)
	}
}
