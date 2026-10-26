// dismissal_observations_test.go pins the bounded duplicate projection and
// metadata-only corrections without replacing production identity or policy.
package monitor

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/vedantadhobley/found-footy/internal/domain/event"
	"github.com/vedantadhobley/found-footy/internal/domain/providerintegrity"
	"github.com/vedantadhobley/found-footy/internal/infra/apifootball"
)

// dismissalCard creates typed provider rows without deriving subtype from prose.
func dismissalCard(detail apifootball.APIEventDetail, playerID int, minute int, extra *int) apifootball.APIFixtureEvent {
	card := mkAPIGoal(40, playerID, minute)
	card.Type, card.Detail, card.Time.Extra = apifootball.EventTypeCard, detail, extra
	return card
}

// TestDismissalObservationsPreserveRowsAndInput checks both provider orders and
// verifies that coalescing one pair never mutates the input's shared backing array.
func TestDismissalObservationsPreserveRowsAndInput(t *testing.T) {
	for _, combinedFirst := range []bool{false, true} {
		t.Run(fmt.Sprintf("combined_first_%t", combinedFirst), func(t *testing.T) {
			generic := dismissalCard(apifootball.DetailRedCard, 111, 30, nil)
			combined := dismissalCard(apifootball.DetailYellowRedCard, 111, 30, pi(0))
			combined.Comments = stringp("source annotation retained")
			goal, yellow := mkAPIGoal(40, 222, 12), dismissalCard(apifootball.DetailYellowCard, 111, 30, nil)
			input, want := []apifootball.APIFixtureEvent{goal, generic, yellow, combined}, []apifootball.APIFixtureEvent{goal, yellow, combined}
			if combinedFirst {
				input, want = []apifootball.APIFixtureEvent{combined, goal, generic, yellow}, []apifootball.APIFixtureEvent{combined, goal, yellow}
			}
			before := append([]apifootball.APIFixtureEvent(nil), input...)
			got := dismissalObservations(input)
			require.Equal(t, want, got)
			require.Equal(t, before, input)
			got[0].Detail = apifootball.DetailMissedPenalty
			require.Equal(t, before, input, "projected slice must not alias the input array")
		})
	}
}

// TestDismissalCompanionPreservesKnownName ensures an incomplete combined row
// cannot replace searchable attribution with an unknown-player placeholder.
func TestDismissalCompanionPreservesKnownName(t *testing.T) {
	for _, combinedFirst := range []bool{false, true} {
		t.Run(fmt.Sprintf("combined_first_%t", combinedFirst), func(t *testing.T) {
			generic := dismissalCard(apifootball.DetailRedCard, 111, 30, nil)
			combined := dismissalCard(apifootball.DetailYellowRedCard, 111, 30, nil)
			combined.Player.Name = nil
			input := []apifootball.APIFixtureEvent{generic, combined}
			if combinedFirst {
				input[0], input[1] = combined, generic
			}
			before := append([]apifootball.APIFixtureEvent(nil), input...)
			got := dismissalObservations(input)
			require.Len(t, got, 1)
			require.Equal(t, apifootball.DetailYellowRedCard, got[0].Detail)
			require.Equal(t, generic.Player.Name, got[0].Player.Name)
			require.Equal(t, before, input)
		})
	}
}

// TestDismissalObservationsDoNotResolveAmbiguity refuses broad repeated-card,
// clock-distance, unknown-identity, yellow-history or comment-based matching.
func TestDismissalObservationsDoNotResolveAmbiguity(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*apifootball.APIFixtureEvent, *apifootball.APIFixtureEvent) []apifootball.APIFixtureEvent
	}{
		{"other player", func(g, c *apifootball.APIFixtureEvent) []apifootball.APIFixtureEvent {
			c.Player.ID = pi(222)
			return nil
		}},
		{"other team", func(g, c *apifootball.APIFixtureEvent) []apifootball.APIFixtureEvent { c.Team.ID = 42; return nil }},
		{"other elapsed", func(g, c *apifootball.APIFixtureEvent) []apifootball.APIFixtureEvent { c.Time.Elapsed++; return nil }},
		{"other extra", func(g, c *apifootball.APIFixtureEvent) []apifootball.APIFixtureEvent {
			c.Time.Extra = pi(1)
			return nil
		}},
		{"equal ordinal is not exact clock", func(g, c *apifootball.APIFixtureEvent) []apifootball.APIFixtureEvent {
			g.Time.Elapsed, g.Time.Extra, c.Time.Elapsed = 45, pi(1), 46
			return nil
		}},
		{"nil player", func(g, c *apifootball.APIFixtureEvent) []apifootball.APIFixtureEvent {
			g.Player.ID, c.Player.ID = nil, nil
			return nil
		}},
		{"zero player", func(g, c *apifootball.APIFixtureEvent) []apifootball.APIFixtureEvent {
			g.Player.ID, c.Player.ID = pi(0), pi(0)
			return nil
		}},
		{"negative player", func(g, c *apifootball.APIFixtureEvent) []apifootball.APIFixtureEvent {
			g.Player.ID, c.Player.ID = pi(-1), pi(-1)
			return nil
		}},
		{"zero team", func(g, c *apifootball.APIFixtureEvent) []apifootball.APIFixtureEvent {
			g.Team.ID, c.Team.ID = 0, 0
			return nil
		}},
		{"negative team", func(g, c *apifootball.APIFixtureEvent) []apifootball.APIFixtureEvent {
			g.Team.ID, c.Team.ID = -1, -1
			return nil
		}},
		{"negative clock", func(g, c *apifootball.APIFixtureEvent) []apifootball.APIFixtureEvent {
			g.Time.Extra, c.Time.Extra = pi(-1), pi(-1)
			return nil
		}},
		{"two generic", func(g, c *apifootball.APIFixtureEvent) []apifootball.APIFixtureEvent {
			return []apifootball.APIFixtureEvent{*g}
		}},
		{"two combined", func(g, c *apifootball.APIFixtureEvent) []apifootball.APIFixtureEvent {
			return []apifootball.APIFixtureEvent{*c}
		}},
		{"repeated generic only", func(g, c *apifootball.APIFixtureEvent) []apifootball.APIFixtureEvent { c.Detail = g.Detail; return nil }},
		{"repeated combined only", func(g, c *apifootball.APIFixtureEvent) []apifootball.APIFixtureEvent { g.Detail = c.Detail; return nil }},
		{"yellow history", func(g, c *apifootball.APIFixtureEvent) []apifootball.APIFixtureEvent {
			c.Detail = apifootball.DetailYellowCard
			return []apifootball.APIFixtureEvent{*c}
		}},
		{"comment cannot infer subtype", func(g, c *apifootball.APIFixtureEvent) []apifootball.APIFixtureEvent {
			g.Comments = stringp("Second Yellow Card")
			c.Detail = apifootball.DetailYellowCard
			return nil
		}},
		{"other event type", func(g, c *apifootball.APIFixtureEvent) []apifootball.APIFixtureEvent {
			c.Type = apifootball.EventTypeGoal
			return nil
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			generic, combined := dismissalCard(apifootball.DetailRedCard, 111, 30, nil), dismissalCard(apifootball.DetailYellowRedCard, 111, 30, nil)
			extra := tc.change(&generic, &combined)
			input := append([]apifootball.APIFixtureEvent{generic, combined}, extra...)
			require.Equal(t, input, dismissalObservations(input))
		})
	}
	require.Nil(t, dismissalObservations(nil))
	require.Empty(t, dismissalObservations([]apifootball.APIFixtureEvent{}))
}

// dismissalFixtureObservation keeps all unrelated fixture fields stable so
// notification assertions measure only the event metadata correction.
func dismissalFixtureObservation(events []apifootball.APIFixtureEvent) apifootball.APIFixture {
	return apifootball.APIFixture{
		Fixture: apifootball.APIFixtureFixture{ID: 777, Status: apifootball.APIFixtureStatus{Short: apifootball.StatusFirstHalf, Long: "First Half", Elapsed: pi(31)}},
		Teams:   apifootball.APIFixtureTeams{Home: apifootball.APIFixtureTeam{ID: 40, Name: "Liverpool"}, Away: apifootball.APIFixtureTeam{ID: 42, Name: "Arsenal"}},
		League:  apifootball.APIFixtureLeague{ID: 39, Name: "Premier League", Season: 2026},
		Goals:   apifootball.APIFixtureGoals{Home: pi(0), Away: pi(0)}, Events: events,
	}
}

// TestDismissalLateDetailAndCompanionKeepIdentity exercises actual legacy
// reconciliation: one generation, ordinary three votes, then metadata refresh.
func TestDismissalLateDetailAndCompanionKeepIdentity(t *testing.T) {
	ctx := context.Background()
	kickoff := time.Date(2026, 10, 26, 15, 0, 0, 0, time.UTC)
	fixtures, events := newFakeFixtureRepo(), newFakeEventRepo()
	require.NoError(t, fixtures.Upsert(ctx, mkActiveN4Fixture(777, kickoff, 31, 0, 0)))
	acts := newActs(&fakeFetcher{}, fixtures, events, kickoff.Add(31*time.Minute))
	spawner := &recordingSpawner{}
	acts.Spawner = spawner
	generic, combined := dismissalCard(apifootball.DetailRedCard, 111, 30, nil), dismissalCard(apifootball.DetailYellowRedCard, 111, 30, nil)
	for cycle := 1; cycle <= 3; cycle++ {
		out, err := acts.ReconcileFixture(ctx, ReconcileFixtureInput{APIFixture: dismissalFixtureObservation([]apifootball.APIFixtureEvent{generic}), WorkflowID: fmt.Sprintf("initial-%d", cycle)})
		require.NoError(t, err)
		require.Empty(t, out.Errors)
		if cycle < 3 {
			require.Empty(t, out.EventsBecameStable)
		} else {
			require.Len(t, out.EventsBecameStable, 1)
		}
	}
	stored, err := events.GetByNaturalKey(ctx, 777, "40_111_card_1")
	require.NoError(t, err)
	id, key, firstSeen := stored.ID, stored.NaturalKey, stored.FirstSeenAt
	require.True(t, stored.DownstreamTriggered)
	require.Equal(t, 3, stored.DebounceCount)
	unnamedCombined := combined
	unnamedCombined.Player.Name = nil
	for cycle, rows := range [][]apifootball.APIFixtureEvent{{generic, unnamedCombined}, {combined}, {generic, combined}, {combined, generic}} {
		out, err := acts.ReconcileFixture(ctx, ReconcileFixtureInput{APIFixture: dismissalFixtureObservation(rows), WorkflowID: fmt.Sprintf("detail-%d", cycle)})
		require.NoError(t, err)
		require.Empty(t, out.Errors)
		require.Zero(t, out.NewEventsDetected)
		require.Empty(t, out.NewNamedEventIDs)
		require.Empty(t, out.EventsBecameStable)
		require.Empty(t, out.EventsRemovedIDs)
		if cycle == 0 {
			require.Equal(t, FixtureFeedUpdate, out.FeedAction)
		} else {
			require.Equal(t, FixtureFeedNone, out.FeedAction)
		}
		stored, err = events.Get(ctx, id)
		require.NoError(t, err)
		require.Equal(t, generic.Player.Name, stored.Player.Name)
		require.Equal(t, key, stored.NaturalKey)
		require.Equal(t, firstSeen, stored.FirstSeenAt)
		require.Equal(t, apifootball.DetailYellowRedCard, stored.Detail)
		require.Equal(t, 3, stored.DebounceCount)
		require.True(t, stored.DownstreamTriggered)
		require.Len(t, events.events, 1)
		require.Equal(t, "event-"+id.String(), spawner.workflowID)
	}
}

// TestDismissalCompanionsStartOnlyOneGeneration protects the first-observation
// path as well as late metadata: one insert, one seeded vote and one trigger.
func TestDismissalCompanionsStartOnlyOneGeneration(t *testing.T) {
	ctx := context.Background()
	kickoff := time.Date(2026, 10, 26, 15, 0, 0, 0, time.UTC)
	fixtures, events := newFakeFixtureRepo(), newFakeEventRepo()
	require.NoError(t, fixtures.Upsert(ctx, mkActiveN4Fixture(777, kickoff, 31, 0, 0)))
	acts := newActs(&fakeFetcher{}, fixtures, events, kickoff.Add(31*time.Minute))
	generic := dismissalCard(apifootball.DetailRedCard, 111, 30, nil)
	combined := dismissalCard(apifootball.DetailYellowRedCard, 111, 30, nil)
	combined.Player.Name = nil
	for cycle := 1; cycle <= 3; cycle++ {
		out, err := acts.ReconcileFixture(ctx, ReconcileFixtureInput{APIFixture: dismissalFixtureObservation([]apifootball.APIFixtureEvent{generic, combined}), WorkflowID: fmt.Sprintf("companions-%d", cycle)})
		require.NoError(t, err)
		require.Empty(t, out.Errors)
		if cycle == 1 {
			require.Equal(t, 1, out.NewEventsDetected)
			require.Len(t, out.NewNamedEventIDs, 1)
		} else {
			require.Zero(t, out.NewEventsDetected)
		}
		if cycle < 3 {
			require.Empty(t, out.EventsBecameStable)
		} else {
			require.Equal(t, []string{"40_111_card_1"}, out.EventsBecameStable)
		}
		require.Len(t, events.events, 1)
		stored, err := events.GetByNaturalKey(ctx, 777, "40_111_card_1")
		require.NoError(t, err)
		require.Equal(t, cycle, stored.DebounceCount)
		require.Equal(t, generic.Player.Name, stored.Player.Name)
		require.Equal(t, apifootball.DetailYellowRedCard, stored.Detail)
	}
}

// dismissalPlanCapture observes the real guarded planner, not SQL/policy logic.
type dismissalPlanCapture struct {
	providerintegrity.MutationStore
	plan providerintegrity.ActiveMutationPlan
}

// ApplyActive returns only the committed effects needed to test feed routing.
func (s *dismissalPlanCapture) ApplyActive(_ context.Context, plan providerintegrity.ActiveMutationPlan) (providerintegrity.MutationResult, error) {
	s.plan = plan
	return providerintegrity.MutationResult{Applied: true, Policy: providerintegrity.PolicyTrusted, Fixture: plan.Fixture, EventChanged: len(plan.Inserts)+len(plan.Updates) > 0}, nil
}

// TestDismissalCompanionProjectionPrecedesGuardedPlanningAndHealth checks the
// same reduced inventory reaches durable health and the immutable mutation plan.
func TestDismissalCompanionProjectionPrecedesGuardedPlanningAndHealth(t *testing.T) {
	ctx := context.Background()
	kickoff := time.Date(2026, 10, 26, 15, 0, 0, 0, time.UTC)
	now := kickoff.Add(31 * time.Minute)
	fixtures, events := newFakeFixtureRepo(), newFakeEventRepo()
	require.NoError(t, fixtures.Upsert(ctx, mkActiveN4Fixture(777, kickoff, 31, 0, 0)))
	card := dismissalCard(apifootball.DetailRedCard, 111, 30, nil)
	stored := event.New(777, event.Team{ID: 40, Name: "Liverpool"}, event.Player{ID: card.Player.ID, Name: card.Player.Name}, event.TypeCard, card.Detail, 30, nil, 1, now)
	require.NoError(t, events.Insert(ctx, stored, "seed"))
	events.events[stored.ID].DebounceCount, events.events[stored.ID].DownstreamTriggered = 3, true
	acts := newActs(&fakeFetcher{}, fixtures, events, now)
	capture := &dismissalPlanCapture{}
	acts.ProviderMutations = capture
	combined := card
	combined.Detail = apifootball.DetailYellowRedCard
	combined.Player.Name = nil
	observation := dismissalFixtureObservation([]apifootball.APIFixtureEvent{card, combined})
	before := append([]apifootball.APIFixtureEvent(nil), observation.Events...)
	health := acts.healthComparison(ctx, observation, now)
	require.Equal(t, providerintegrity.AvailabilityUsable, health.Availability)
	require.Len(t, health.Comparison.ObservedEvents, 1)
	require.Equal(t, stored.NaturalKey, health.Comparison.ObservedEvents[0].Key)
	require.Equal(t, string(combined.Detail), health.Comparison.ObservedEvents[0].Detail)
	out, err := acts.ReconcileFixture(ctx, ReconcileFixtureInput{APIFixture: observation, WorkflowID: "metadata", PollID: "poll", ObservedAt: now})
	require.NoError(t, err)
	require.Empty(t, out.Errors)
	require.Equal(t, before, observation.Events)
	require.Equal(t, providerintegrity.PolicyTrusted, capture.plan.LocalPolicy)
	require.Empty(t, capture.plan.Inserts)
	require.Empty(t, capture.plan.Absences)
	require.Len(t, capture.plan.Presences, 1)
	require.Equal(t, stored.ID, capture.plan.Presences[0].EventID)
	require.Len(t, capture.plan.Updates, 1)
	require.Equal(t, stored.ID, capture.plan.Updates[0].EventID)
	require.Equal(t, stored.NaturalKey, capture.plan.Updates[0].Fresh.NaturalKey)
	require.Equal(t, card.Player.Name, capture.plan.Updates[0].Fresh.Player.Name)
	require.Equal(t, combined.Detail, capture.plan.Updates[0].Fresh.Detail)
	require.Equal(t, FixtureFeedUpdate, out.FeedAction)
	require.Empty(t, out.EventsBecameStable)
	require.Empty(t, out.NewNamedEventIDs)
}
