// Feed policy tests pin bounded delayed-kickoff tracking and positive historical evidence.
package football

import (
	"testing"
	"time"
)

// TestFeedPolicyBoundsDelayedKickoff treats the six-hour boundary as inclusive.
func TestFeedPolicyBoundsDelayedKickoff(t *testing.T) {
	kickoff := time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		offset time.Duration
		due    bool
	}{
		{-6 * time.Minute, false}, {-5 * time.Minute, true}, {0, true},
		{6 * time.Hour, true}, {6*time.Hour + time.Nanosecond, false},
	} {
		policy := FeedPolicy{At: kickoff.Add(tc.offset), ActivationWindow: 5 * time.Minute, UnstartedGrace: DefaultUnstartedGrace}
		if policy.Validate() != nil || policy.UnstartedDue(kickoff) != tc.due {
			t.Fatalf("offset %s: unexpected eligibility", tc.offset)
		}
	}
	if (FeedPolicy{}).Validate() == nil {
		t.Fatal("empty policy accepted")
	}
}

// TestFeedRouteUsesReviewedTopicSyntax rejects URLs, shorthand and fabricated source IDs.
func TestFeedRouteUsesReviewedTopicSyntax(t *testing.T) {
	ref := MatchRef{Source: SourceESPN, ID: "401999999"}
	for _, route := range []string{"eng.1", "fifa.friendly", "uefa.champions", "esp.copa_del_rey"} {
		if !ValidFeedRoute(ref, route) {
			t.Fatalf("valid route rejected: %s", route)
		}
	}
	for _, route := range []string{"", "eng", "https://espn.com", "eng.1/x", "eng.1\n", "ENG.1"} {
		if ValidFeedRoute(ref, route) {
			t.Fatalf("unsafe route accepted: %q", route)
		}
	}
	if ValidFeedRoute(MatchRef{Source: SourceESPN, ID: "canonical-42"}, "eng.1") || ValidFeedRoute(MatchRef{Source: SourceAPIFootball, ID: "401999999"}, "eng.1") {
		t.Fatal("non-native reader identity accepted")
	}
}

// TestFeedPlayProofDoesNotDependOnCurrentHeader preserves a scoreless played match and positive incidents.
func TestFeedPlayProofDoesNotDependOnCurrentHeader(t *testing.T) {
	zero, one := 0, 1
	m := Match{Phase: PhasePostponed, Score: Score{Home: &zero, Away: &zero}, Clock: Clock{Minute: &zero}}
	if MatchProvesPlay(m) {
		t.Fatal("zero or postponed status invented played evidence")
	}
	for _, phase := range []Phase{PhasePlaying, PhaseInterval, PhaseShootout, PhaseFinished} {
		m.Phase = phase
		if !MatchProvesPlay(m) {
			t.Fatalf("explicit positive phase lost: %s", phase)
		}
	}
	m.Phase, m.Score.Home = PhaseScheduled, &one
	if !MatchProvesPlay(m) {
		t.Fatal("positive score lost")
	}
	m.Score.Home = &zero
	o := Observation{Match: m, Inventory: IncidentInventory{Incidents: []Incident{{Kind: KindGoal, Scope: ScopeMatch, State: IncidentConfirmed}}}}
	if !ObservationProvesPlay(o) {
		t.Fatal("positive incident lost while header lagged")
	}
	o.Inventory.Incidents[0].State = IncidentWithdrawn
	if ObservationProvesPlay(o) {
		t.Fatal("withdrawn incident asserted play")
	}
}
