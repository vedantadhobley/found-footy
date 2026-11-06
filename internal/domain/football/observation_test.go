// Observation regressions enforce source ownership, unknown values and explicit inventory availability offline.
package football

import (
	"encoding/json"
	"errors"
	"testing"
	"time"
)

// intValue gives nullable test facts an explicit known value, including zero.
func intValue(v int) *int { return &v }

// testObservation supplies synthetic surrounding match metadata, not a copied vendor document.
func testObservation() Observation {
	return Observation{
		Match: Match{
			Ref:     MatchRef{Source: SourceESPN, ID: "match-1"},
			Kickoff: time.Date(2026, 11, 5, 18, 0, 0, 0, time.UTC),
			Home:    Team{ID: "home", Name: "Home"}, Away: Team{ID: "away", Name: "Away"},
			Competition: Competition{ID: "league", Season: intValue(2026)},
			Phase:       PhasePlaying, Clock: Clock{Minute: intValue(0), Period: PeriodFirstHalf},
			Score: Score{Home: intValue(0), Away: intValue(0)},
		},
		Inventory: IncidentInventory{State: InventoryComplete, Incidents: []Incident{}},
	}
}

// testIncident is synthetic ordinary-play evidence used only to exercise contract rules.
func testIncident(ref MatchRef) Incident {
	return Incident{
		Ref: OccurrenceRef{Match: ref, PlayID: "play-1"}, State: IncidentConfirmed,
		Kind: KindGoal, Scope: ScopeMatch, TeamID: "home",
		Actor: &Actor{ID: "player-1", Name: "Player"},
		Clock: Clock{Minute: intValue(30), Period: PeriodFirstHalf}, GoalType: GoalNormal,
	}
}

// TestInventoryAvailability never treats absent, partial or cached data as complete empty evidence.
func TestInventoryAvailability(t *testing.T) {
	for _, tc := range []struct {
		name  string
		state InventoryState
		rows  []Incident
		valid bool
	}{
		{"complete explicit empty", InventoryComplete, []Incident{}, true},
		{"complete omitted", InventoryComplete, nil, false},
		{"partial empty", InventoryPartial, nil, true},
		{"unavailable empty", InventoryUnavailable, nil, true},
		{"zero state", "", nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o := testObservation()
			o.Inventory = IncidentInventory{State: tc.state, Incidents: tc.rows}
			err := o.Validate()
			if (err == nil) != tc.valid {
				t.Fatalf("Validate()=%v, valid=%v", err, tc.valid)
			}
		})
	}
	o := testObservation()
	o.Inventory = IncidentInventory{State: InventoryUnavailable, Incidents: []Incident{testIncident(o.Match.Ref)}}
	if !errors.Is(o.Validate(), ErrInvalidObservation) {
		t.Fatal("cached incident accepted as unavailable inventory")
	}
}

// TestObservationRejectsContradictions covers invalid aggregate identity and source evidence.
func TestObservationRejectsContradictions(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*Observation)
	}{
		{"source namespace", func(o *Observation) { o.Match.Ref.Source = "future-registry" }},
		{"missing kickoff", func(o *Observation) { o.Match.Kickoff = time.Time{} }},
		{"same participants", func(o *Observation) { o.Match.Away.ID = o.Match.Home.ID }},
		{"unsafe source ID", func(o *Observation) { o.Match.Ref.ID = "match id" }},
		{"zero phase", func(o *Observation) { o.Match.Phase = "" }},
		{"negative match clock", func(o *Observation) { o.Match.Clock.Minute = intValue(-1) }},
		{"added without base", func(o *Observation) { o.Match.Clock = Clock{Extra: intValue(2)} }},
		{"negative score", func(o *Observation) { o.Match.Score.Home = intValue(-1) }},
		{"negative shootout", func(o *Observation) { o.Match.Shootout.Away = intValue(-1) }},
		{"negative reported event score", func(o *Observation) { o.Inventory.Incidents[0].ScoreAfter.Home = intValue(-1) }},
		{"negative source collection position", func(o *Observation) { o.Inventory.Incidents[0].SourceOrder = intValue(-1) }},
		{"foreign winner", func(o *Observation) { o.Match.ReportedWinner = "third" }},
		{"duplicate play", func(o *Observation) { o.Inventory.Incidents = append(o.Inventory.Incidents, o.Inventory.Incidents[0]) }},
		{"foreign match", func(o *Observation) { o.Inventory.Incidents[0].Ref.Match.ID = "other-match" }},
		{"missing ESPN play", func(o *Observation) { o.Inventory.Incidents[0].Ref.PlayID = "" }},
		{"foreign incident side", func(o *Observation) { o.Inventory.Incidents[0].TeamID = "third" }},
		{"zero lifecycle", func(o *Observation) { o.Inventory.Incidents[0].State = "" }},
		{"unknown period enum", func(o *Observation) { o.Inventory.Incidents[0].Clock.Period = "future-period" }},
		{"in-play shootout period", func(o *Observation) { o.Inventory.Incidents[0].Clock.Period = PeriodShootout }},
		{"shootout in-play period", func(o *Observation) { o.Inventory.Incidents[0].Scope = ScopeShootout }},
		{"wrong added period", func(o *Observation) {
			o.Inventory.Incidents[0].Clock = Clock{Minute: intValue(45), Extra: intValue(2), Period: PeriodSecondHalf}
		}},
		{"second yellow goal", func(o *Observation) { o.Inventory.Incidents[0].DismissalType = DismissalSecondYellow }},
		{"unsafe actor text", func(o *Observation) { o.Inventory.Incidents[0].Actor.Name = "bad\x00name" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			o := testObservation()
			o.Inventory.Incidents = []Incident{testIncident(o.Match.Ref)}
			tc.mutate(&o)
			if err := o.Validate(); !errors.Is(err, ErrInvalidObservation) {
				t.Fatalf("expected typed invalid observation, got %v", err)
			}
		})
	}
}

// TestUntrackedRowsDoNotRequirePeriod permits explicit non-searchable source markers without inventing scope.
func TestUntrackedRowsDoNotRequirePeriod(t *testing.T) {
	o := testObservation()
	i := testIncident(o.Match.Ref)
	i.Kind, i.GoalType, i.Scope, i.TeamID, i.Clock = KindOther, GoalUnspecified, ScopeUnknown, "", Clock{}
	o.Inventory.Incidents = []Incident{i}
	if err := o.Validate(); err != nil {
		t.Fatal(err)
	}
}

// TestIncidentSourceContextIsNotIdentity preserves order and score corrections as optional metadata only.
func TestIncidentSourceContextIsNotIdentity(t *testing.T) {
	before := testIncident(testObservation().Match.Ref)
	after := before
	after.SourceOrder = intValue(0)
	after.ScoreAfter = Score{Home: intValue(0), Away: intValue(1)}
	change, err := CompareIncident(before, after)
	if err != nil || !change.MetadataChanged || change.SemanticChanged || change.LifecycleChanged || change.Actor != ActorUnchanged {
		t.Fatalf("source context changed occurrence semantics: %+v, %v", change, err)
	}
	data, err := json.Marshal(after)
	if err != nil {
		t.Fatal(err)
	}
	var got Incident
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	if got.SourceOrder == nil || *got.SourceOrder != 0 || got.ScoreAfter.Home == nil || *got.ScoreAfter.Home != 0 || before.SourceOrder != nil || before.ScoreAfter.Home != nil {
		t.Fatal("unknown/known-zero source context lost")
	}
}

// TestUnknownIncidentCannotClaimCompleteness preserves unresolved potentially tracked source rows.
func TestUnknownIncidentCannotClaimCompleteness(t *testing.T) {
	for _, mutate := range []func(*Incident){func(i *Incident) { i.Kind = KindUnknown; i.GoalType = GoalUnspecified }, func(i *Incident) { i.Scope = ScopeUnknown }, func(i *Incident) { i.TeamID = "" }} {
		o := testObservation()
		i := testIncident(o.Match.Ref)
		mutate(&i)
		o.Inventory.Incidents = []Incident{i}
		if o.Validate() == nil {
			t.Fatal("unresolved confirmed incident claimed complete inventory")
		}
		o.Inventory.State = InventoryPartial
		if err := o.Validate(); err != nil {
			t.Fatalf("partial evidence lost: %v", err)
		}
	}
}

// TestLegacyInputDoesNotInventPlayIDs permits the transitional source without an ESPN-shaped fake key.
func TestLegacyInputDoesNotInventPlayIDs(t *testing.T) {
	o := testObservation()
	o.Match.Ref.Source = SourceAPIFootball
	i := testIncident(o.Match.Ref)
	i.Ref.PlayID = ""
	o.Inventory.Incidents = []Incident{i, i}
	if err := o.Validate(); err != nil {
		t.Fatal(err)
	}
	if _, err := CompareIncident(i, i); !errors.Is(err, ErrDifferentOccurrence) {
		t.Fatalf("missing IDs established occurrence identity: %v", err)
	}
}

// TestNullableFactsRoundTrip keeps explicit zero and complete-empty semantics through workflow JSON.
func TestNullableFactsRoundTrip(t *testing.T) {
	o := testObservation()
	o.Match.Phase = PhaseUnknown
	o.Match.Clock = Clock{}
	o.Match.Score = Score{Home: intValue(0)}
	b, err := json.Marshal(o)
	if err != nil {
		t.Fatal(err)
	}
	var got Observation
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	if err := got.Validate(); err != nil {
		t.Fatal(err)
	}
	if got.Match.Clock.Minute != nil || got.Match.Clock.Period != PeriodUnknown || got.Match.Score.Home == nil || *got.Match.Score.Home != 0 || got.Match.Score.Away != nil || got.Inventory.Incidents == nil {
		t.Fatalf("lost unknown/zero/empty semantics: %+v", got)
	}
	if got.Match.Shootout.Home != nil || got.Match.Shootout.Away != nil {
		t.Fatal("unknown shootout fabricated")
	}
}

// TestDiscoveryInputCompletenessIsNotIdentification separates usable attribution from actor IDs and source lifecycle.
func TestDiscoveryInputCompletenessIsNotIdentification(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(*Incident)
		want   bool
	}{
		{"named known actor", func(*Incident) {}, true},
		{"name only", func(i *Incident) { i.Actor.ID = "" }, true},
		{"ID only", func(i *Incident) { i.Actor.Name = "" }, false},
		{"blank name", func(i *Incident) { i.Actor.Name = " \t" }, false},
		{"unsafe name", func(i *Incident) { i.Actor.Name = "bad\x00name" }, false},
		{"unknown actor", func(i *Incident) { i.Actor = nil }, false},
		{"provisional", func(i *Incident) { i.State = IncidentProvisional }, false},
		{"withdrawn", func(i *Incident) { i.State = IncidentWithdrawn }, false},
		{"shootout", func(i *Incident) { i.Scope = ScopeShootout }, false},
		{"unknown scope", func(i *Incident) { i.Scope = ScopeUnknown }, false},
		{"untracked kind", func(i *Incident) { i.Kind = KindOther; i.GoalType = GoalUnspecified }, false},
		{"no clock", func(i *Incident) { i.Clock.Minute = nil }, true},
		{"unknown period", func(i *Incident) { i.Clock.Period = PeriodUnknown }, true},
		{"no incident side", func(i *Incident) { i.TeamID = "" }, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			i := testIncident(testObservation().Match.Ref)
			tc.mutate(&i)
			if got := i.HasSearchInputs(); got != tc.want {
				t.Fatalf("HasSearchInputs()=%v,want %v", got, tc.want)
			}
		})
	}
}

// TestSearchAndClockTargetsAreIndependent preserves unverified clips and dismissals during shootouts.
func TestSearchAndClockTargetsAreIndependent(t *testing.T) {
	i := testIncident(testObservation().Match.Ref)
	if !i.HasSearchInputs() || !i.HasClockTarget() {
		t.Fatal("ordinary known-clock context lost")
	}
	i.Clock = Clock{}
	if !i.HasSearchInputs() || i.HasClockTarget() {
		t.Fatal("missing clock blocked search or invented a validation target")
	}
	i.Kind = KindDismissal
	i.GoalType = GoalUnspecified
	i.Scope = ScopeShootout
	i.Clock = Clock{Period: PeriodShootout}
	o := testObservation()
	o.Inventory.Incidents = []Incident{i}
	if err := o.Validate(); err != nil {
		t.Fatal(err)
	}
	if !i.HasSearchInputs() || i.HasClockTarget() {
		t.Fatal("shootout dismissal treated like a penalty attempt")
	}
}

// TestSyntheticAddedPeriods pins expected normalized boundaries, not unobserved ESPN payloads.
func TestSyntheticAddedPeriods(t *testing.T) {
	for _, tc := range []struct {
		period Period
		base   int
	}{{PeriodFirstHalf, 45}, {PeriodSecondHalf, 90}, {PeriodExtraFirst, 105}, {PeriodExtraSecond, 120}} {
		o := testObservation()
		i := testIncident(o.Match.Ref)
		i.Clock = Clock{Minute: intValue(tc.base), Extra: intValue(2), Period: tc.period}
		o.Inventory.Incidents = []Incident{i}
		o.Match.Phase = PhaseInterval
		o.Match.Clock = i.Clock
		if err := o.Validate(); err != nil {
			t.Fatalf("%s stoppage rejected: %v", tc.period, err)
		}
		if !i.HasSearchInputs() {
			t.Fatalf("%s normalized stoppage lost discovery inputs", tc.period)
		}
	}
}
