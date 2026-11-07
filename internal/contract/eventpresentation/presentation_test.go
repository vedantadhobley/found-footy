// Tests for provider-independent event presentation and timeline-derived score context.
package eventpresentation

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/vedantadhobley/found-footy/internal/domain/event"
	"github.com/vedantadhobley/found-footy/internal/domain/fixture"
	"github.com/vedantadhobley/found-footy/internal/infra/apifootball"
)

// TestDismissalTypeKeepsExplicitEvidenceAndNullability pins the canonical
// subtype independently of lifecycle, labels and the provider detail string.
func TestDismissalTypeKeepsExplicitEvidenceAndNullability(t *testing.T) {
	for _, tc := range []struct {
		name    string
		kind    event.Type
		detail  apifootball.APIEventDetail
		removed bool
		want    DismissalType
	}{
		{"second yellow", event.TypeCard, apifootball.DetailYellowRedCard, false, DismissalSecondYellow},
		{"generic red", event.TypeCard, apifootball.DetailRedCard, false, DismissalUnspecified},
		{"unknown card detail", event.TypeCard, apifootball.APIEventDetail("future card detail"), false, DismissalUnspecified},
		{"removed second yellow", event.TypeCard, apifootball.DetailYellowRedCard, true, DismissalSecondYellow},
		{"goal", event.TypeGoal, apifootball.DetailNormalGoal, false, ""},
		{"missed penalty", event.TypeMissedPenalty, apifootball.DetailMissedPenalty, false, ""},
		{"non-card cannot acquire subtype from detail", event.TypeGoal, apifootball.DetailYellowRedCard, false, ""},
		{"unknown event", event.Type("future"), apifootball.DetailYellowRedCard, false, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := makeEvent(1, tc.kind, tc.detail, 10, 30, nil, tc.removed)
			f := &fixture.Fixture{Home: fixture.Team{ID: 10}, Away: fixture.Team{ID: 20}}
			for path, projection := range map[string]Projection{"basic": Basic(e), "fixture": Build(f, []*event.Event{e})[e.ID]} {
				got := projection.Presentation.DismissalType
				if tc.want == "" {
					if got != nil {
						t.Fatalf("%s: non-dismissal has subtype %q", path, *got)
					}
				} else if got == nil || *got != tc.want {
					t.Fatalf("%s: dismissal type = %v, want %q", path, got, tc.want)
				}
				encoded, err := json.Marshal(projection.Presentation)
				if err != nil {
					t.Fatal(err)
				}
				var fields map[string]json.RawMessage
				if err := json.Unmarshal(encoded, &fields); err != nil {
					t.Fatal(err)
				}
				field, present := fields["dismissal_type"]
				if !present || (tc.want == "" && string(field) != "null") {
					t.Fatalf("%s: explicit dismissal_type/null missing from %s", path, encoded)
				}
			}
		})
	}
}

func TestBuildDerivesKindsLabelsSidesAndScores(t *testing.T) {
	homeScore, awayScore := 2, 1
	f := &fixture.Fixture{
		Home: fixture.Team{ID: 10, Name: "Home"}, Away: fixture.Team{ID: 20, Name: "Away"},
		HomeScore: &homeScore, AwayScore: &awayScore,
	}
	events := []*event.Event{
		makeEvent(3, event.TypeGoal, apifootball.DetailOwnGoal, 10, 45, intPointer(2), false),
		makeEvent(1, event.TypeGoal, apifootball.DetailNormalGoal, 10, 12, nil, false),
		makeEvent(4, event.TypeMissedPenalty, apifootball.DetailMissedPenalty, 20, 60, nil, false),
		makeEvent(2, event.TypeGoal, apifootball.DetailPenalty, 20, 30, nil, false),
		makeEvent(5, event.TypeCard, apifootball.DetailRedCard, 10, 70, nil, false),
	}

	got := Build(f, events)
	assertProjection(t, got[events[1].ID], KindGoal, "Goal", TeamSideHome, &Score{0, 0}, &Score{1, 0})
	assertProjection(t, got[events[3].ID], KindGoal, "Penalty Goal", TeamSideAway, &Score{1, 0}, &Score{1, 1})
	assertProjection(t, got[events[0].ID], KindGoal, "Own Goal", TeamSideHome, &Score{1, 1}, &Score{2, 1})
	assertProjection(t, got[events[2].ID], KindMissedPenalty, "Penalty Miss", TeamSideAway, nil, nil)
	assertProjection(t, got[events[4].ID], KindRedCard, "Red Card", TeamSideHome, nil, nil)
}

func TestBuildRemovedGoalIsTentativeAndDoesNotAdvanceLaterScore(t *testing.T) {
	homeScore, awayScore := 1, 1
	f := &fixture.Fixture{Home: fixture.Team{ID: 10}, Away: fixture.Team{ID: 20}, HomeScore: &homeScore, AwayScore: &awayScore}
	first := makeEvent(1, event.TypeGoal, apifootball.DetailNormalGoal, 10, 10, nil, false)
	removed := makeEvent(2, event.TypeGoal, apifootball.DetailNormalGoal, 10, 20, nil, true)
	last := makeEvent(3, event.TypeGoal, apifootball.DetailNormalGoal, 20, 30, nil, false)

	got := Build(f, []*event.Event{last, removed, first})
	assertProjection(t, got[removed.ID], KindGoal, "Goal", TeamSideHome, &Score{1, 0}, &Score{2, 0})
	assertProjection(t, got[last.ID], KindGoal, "Goal", TeamSideAway, &Score{1, 0}, &Score{1, 1})
}

func TestBuildSuppressesEqualClockGoalsButAdvancesTheirAggregate(t *testing.T) {
	homeScore, awayScore := 2, 1
	f := &fixture.Fixture{Home: fixture.Team{ID: 10}, Away: fixture.Team{ID: 20}, HomeScore: &homeScore, AwayScore: &awayScore}
	extra := 2
	homeTied := makeEvent(1, event.TypeGoal, apifootball.DetailNormalGoal, 10, 45, &extra, false)
	awayTied := makeEvent(2, event.TypeGoal, apifootball.DetailNormalGoal, 20, 45, &extra, false)
	later := makeEvent(3, event.TypeGoal, apifootball.DetailNormalGoal, 10, 60, nil, false)
	// Even different observation times cannot prove the real order of provider
	// events carrying the same displayed match clock.
	awayTied.FirstSeenAt = homeTied.FirstSeenAt.Add(time.Minute)

	got := Build(f, []*event.Event{later, awayTied, homeTied})
	for _, tied := range []*event.Event{homeTied, awayTied} {
		presentation := got[tied.ID].Presentation
		if presentation.ScoreBefore != nil || presentation.ScoreAfter != nil {
			t.Fatalf("equal-clock goal %s exposed arbitrary score context: %+v", tied.ID, presentation)
		}
	}
	assertProjection(t, got[later.ID], KindGoal, "Goal", TeamSideHome, &Score{1, 1}, &Score{2, 1})
}

// TestBuildScoresIgnoreAggregateArrivalOrder covers score-first, event-first and unknown scores.
func TestBuildScoresIgnoreAggregateArrivalOrder(t *testing.T) {
	goal := makeEvent(1, event.TypeGoal, apifootball.DetailNormalGoal, 10, 10, nil, false)
	for _, tc := range []struct {
		name       string
		home, away *int
	}{
		{"aggregate_ahead", intPointer(2), intPointer(0)},
		{"event_ahead", intPointer(0), intPointer(0)},
		{"aggregate_unknown", nil, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := &fixture.Fixture{Home: fixture.Team{ID: 10}, Away: fixture.Team{ID: 20}, HomeScore: tc.home, AwayScore: tc.away}
			projection := Build(f, []*event.Event{goal})[goal.ID]
			assertProjection(t, projection, KindGoal, "Goal", TeamSideHome, &Score{0, 0}, &Score{1, 0})
		})
	}
}

func TestBuildSuppressesUnknownTeamSide(t *testing.T) {
	homeScore, awayScore := 1, 0
	f := &fixture.Fixture{Home: fixture.Team{ID: 10}, Away: fixture.Team{ID: 20}, HomeScore: &homeScore, AwayScore: &awayScore}
	goal := makeEvent(1, event.TypeGoal, apifootball.DetailNormalGoal, 99, 10, nil, false)

	projection := Build(f, []*event.Event{goal})[goal.ID]
	if projection.Presentation.TeamSide != nil || projection.Presentation.ScoreAfter != nil {
		t.Fatalf("unknown event team exposed side/score: %+v", projection.Presentation)
	}
}

func TestDeriveState(t *testing.T) {
	knownID, knownName := 7, "Scorer"
	known := event.Player{ID: &knownID, Name: &knownName}
	for _, tc := range []struct {
		name              string
		event             *event.Event
		discoveryComplete bool
		want              State
	}{
		{"unknown player", &event.Event{}, false, StateUnidentified},
		{"known player debouncing", &event.Event{Player: known}, false, StateConfirming},
		{"search in flight", &event.Event{Player: known, DownstreamTriggered: true}, false, StateSearching},
		{"discovery complete", &event.Event{Player: known, DownstreamTriggered: true}, true, StateComplete},
		{"removed wins", &event.Event{Player: known, DownstreamTriggered: true, Removed: true}, true, StateRemoved},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := DeriveState(tc.event, tc.discoveryComplete); got != tc.want {
				t.Fatalf("DeriveState() = %q, want %q", got, tc.want)
			}
		})
	}
}

func makeEvent(sequence int, eventType event.Type, detail apifootball.APIEventDetail, teamID, minute int, extra *int, removed bool) *event.Event {
	return &event.Event{
		ID:   uuid.New(),
		Type: eventType, Detail: detail, Team: event.Team{ID: teamID}, Minute: &minute, Extra: extra,
		FirstSeenAt: time.Date(2026, 9, 18, 12, sequence, 0, 0, time.UTC), Removed: removed,
	}
}

func intPointer(value int) *int { return &value }

func assertProjection(t *testing.T, got Projection, kind Kind, label string, side TeamSide, before, after *Score) {
	t.Helper()
	if got.Kind != kind || got.Presentation.Label != label || got.Presentation.TeamSide == nil || *got.Presentation.TeamSide != side {
		t.Fatalf("projection = %+v, want kind=%s label=%s side=%s", got, kind, label, side)
	}
	if !scoresEqual(got.Presentation.ScoreBefore, before) || !scoresEqual(got.Presentation.ScoreAfter, after) {
		t.Fatalf("scores = before %+v after %+v, want before %+v after %+v", got.Presentation.ScoreBefore, got.Presentation.ScoreAfter, before, after)
	}
}

func scoresEqual(left, right *Score) bool {
	if left == nil || right == nil {
		return left == right
	}
	return *left == *right
}
