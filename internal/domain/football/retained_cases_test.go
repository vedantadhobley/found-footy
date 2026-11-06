// Retained-case targets pin normalized sporting facts, not an implemented ESPN JSON decoder.
package football

import "testing"

// retainedObservation supplies synthetic surrounding metadata around verified source match/team IDs.
func retainedObservation(id MatchID, home, away TeamID) Observation {
	o := testObservation()
	o.Match.Ref.ID = id
	o.Match.Home.ID = home
	o.Match.Away.ID = away
	o.Match.Score = Score{}
	return o
}

// TestRetainedIncidentTargets records hand-authored expectations from the documented private corpus.
// No raw vendor export is redistributed. Native payload decoding is a later adapter test boundary.
func TestRetainedIncidentTargets(t *testing.T) {
	for _, tc := range []struct {
		name             string
		match            MatchID
		home, away, team TeamID
		play             PlayID
		actor            PlayerID
		actorName        string
		actorTeam        TeamID
		kind             Kind
		goal             GoalType
		dismissal        DismissalType
		clock            Clock
		rawType          string
	}{
		{"Lukeba own goal", "401915306", "11420", "382", "382", "54809249", "319100", "Castello Lukeba", "11420", KindGoal, GoalOwn, DismissalUnspecified, Clock{Minute: intValue(37), Period: PeriodFirstHalf}, "own-goal"},
		{"McGinn missed penalty", "401879250", "362", "370", "362", "54591776", "162843", "John McGinn", "362", KindMissedPenalty, GoalUnspecified, DismissalUnspecified, Clock{Minute: intValue(16), Period: PeriodFirstHalf}, "penalty---missed"},
		{"Musa saved penalty in second half stoppage", "761928", "186", "185", "185", "54599261", "277128", "Petar Musa", "185", KindMissedPenalty, GoalUnspecified, DismissalUnspecified, Clock{Minute: intValue(90), Extra: intValue(7), Period: PeriodSecondHalf}, "penalty---saved"},
		{"Miller first half stoppage goal", "761928", "186", "185", "186", "54589059", "286804", "Jansen Miller", "186", KindGoal, GoalNormal, DismissalUnspecified, Clock{Minute: intValue(45), Extra: intValue(2), Period: PeriodFirstHalf}, "goal---header"},
		{"Elliott explicit second yellow", "401882827", "94", "102", "94", "54196979", "280806", "Harvey Elliott", "94", KindDismissal, GoalUnspecified, DismissalSecondYellow, Clock{Minute: intValue(89), Period: PeriodSecondHalf}, "red-card"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o := retainedObservation(tc.match, tc.home, tc.away)
			i := Incident{Ref: OccurrenceRef{Match: o.Match.Ref, PlayID: tc.play}, State: IncidentConfirmed, Kind: tc.kind, Scope: ScopeMatch, TeamID: tc.team, Actor: &Actor{ID: tc.actor, Name: tc.actorName, TeamID: tc.actorTeam}, Clock: tc.clock, GoalType: tc.goal, DismissalType: tc.dismissal, RawType: tc.rawType}
			o.Inventory.Incidents = []Incident{i}
			if err := o.Validate(); err != nil {
				t.Fatal(err)
			}
			if !i.HasSearchInputs() {
				t.Fatal("lost required discovery inputs")
			}
			if tc.goal == GoalOwn && i.Actor.TeamID == i.TeamID {
				t.Fatal("own-goal beneficiary collapsed into actor team")
			}
		})
	}
}

// TestRetainedProvisionalConfirmationAndAssist models play54102429 at native messages635/639/642.
// The verified unknown→named transition coincides with confirmation; it is not evidence of a confirmed-unknown delay.
func TestRetainedProvisionalConfirmationAndAssist(t *testing.T) {
	o := retainedObservation("401884761", "134", "268")
	provisional := Incident{Ref: OccurrenceRef{Match: o.Match.Ref, PlayID: "54102429"}, State: IncidentProvisional, Kind: KindGoal, Scope: ScopeMatch, TeamID: "134", RawType: "temp-goal"}
	o.Inventory = IncidentInventory{State: InventoryPartial, Incidents: []Incident{provisional}}
	if err := o.Validate(); err != nil {
		t.Fatal(err)
	}
	if provisional.HasSearchInputs() {
		t.Fatal("provisional play could enter discovery")
	}
	confirmed := provisional
	confirmed.State = IncidentConfirmed
	confirmed.Actor = &Actor{ID: "269136", Name: "Ermedin Demirovic", TeamID: "134"}
	confirmed.Clock = Clock{Minute: intValue(83), Period: PeriodSecondHalf}
	confirmed.GoalType = GoalNormal
	confirmed.RawType = "goal---header"
	o.Inventory = IncidentInventory{State: InventoryComplete, Incidents: []Incident{confirmed}}
	if err := o.Validate(); err != nil {
		t.Fatal(err)
	}
	change, err := CompareIncident(provisional, confirmed)
	if err != nil {
		t.Fatal(err)
	}
	if !change.LifecycleChanged || change.SemanticChanged || change.Actor != ActorRefined || !confirmed.HasSearchInputs() {
		t.Fatalf("confirmation invented a different occurrence: %+v", change)
	}
	attributed := confirmed
	attributed.Assist = &Actor{ID: "290811", Name: "Jamie Leweling", TeamID: "134"}
	change, err = CompareIncident(confirmed, attributed)
	if err != nil {
		t.Fatal(err)
	}
	if change.SemanticChanged || change.LifecycleChanged || !change.MetadataChanged || attributed.Ref != provisional.Ref {
		t.Fatalf("assist changed occurrence: %+v", change)
	}
}

// TestRetainedSparseWithdrawal models Todibo's same play ID after deleted-after-review removed key-event membership.
func TestRetainedSparseWithdrawal(t *testing.T) {
	o := retainedObservation("401876427", "175", "6851")
	i := Incident{Ref: OccurrenceRef{Match: o.Match.Ref, PlayID: "54205828"}, State: IncidentWithdrawn, RawType: "deleted-after-review"}
	o.Inventory.Incidents = []Incident{i}
	if err := o.Validate(); err != nil {
		t.Fatal(err)
	}
	if i.HasSearchInputs() {
		t.Fatal("withdrawn entity mistaken for active incident")
	}
}

// TestSyntheticShootoutAndConfirmedUnknownCases marks cases without retained native examples explicitly synthetic.
func TestSyntheticShootoutAndConfirmedUnknownCases(t *testing.T) {
	o := testObservation()
	i := testIncident(o.Match.Ref)
	i.Kind = KindMissedPenalty
	i.GoalType = GoalUnspecified
	i.Scope = ScopeShootout
	i.Clock = Clock{Period: PeriodShootout}
	o.Match.Phase = PhaseShootout
	o.Match.Shootout = Score{Home: intValue(4), Away: intValue(3)}
	o.Inventory.Incidents = []Incident{i}
	if err := o.Validate(); err != nil {
		t.Fatal(err)
	}
	if i.HasSearchInputs() {
		t.Fatal("shootout entered in-play discovery")
	}
	i = testIncident(o.Match.Ref)
	i.Actor = nil
	o.Match.Phase = PhasePlaying
	o.Inventory.Incidents = []Incident{i}
	if err := o.Validate(); err != nil {
		t.Fatal(err)
	}
	if i.HasSearchInputs() {
		t.Fatal("unknown actor was searchable")
	}
	named := i
	named.Actor = &Actor{Name: "Named without source ID"}
	change, err := CompareIncident(i, named)
	if err != nil {
		t.Fatal(err)
	}
	if change.Actor != ActorRefined || change.SemanticChanged || !named.HasSearchInputs() {
		t.Fatalf("name-only enrichment lost: %+v", change)
	}
}
