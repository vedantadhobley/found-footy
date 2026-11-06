// Change regressions retain occurrence identity without conflating attribution, lifecycle or application generations.
package football

import (
	"errors"
	"testing"
)

// TestActorChangeEvidence distinguishes enrichment, correction, ambiguity and evidence loss.
func TestActorChangeEvidence(t *testing.T) {
	for _, tc := range []struct {
		name          string
		before, after *Actor
		want          ActorChange
		semantic      bool
	}{
		{"unchanged", &Actor{ID: "1", Name: "Player"}, &Actor{ID: "1", Name: "Player"}, ActorUnchanged, false},
		{"new name", nil, &Actor{Name: "Player"}, ActorRefined, false},
		{"ID fills", &Actor{Name: "Player"}, &Actor{ID: "1", Name: "Player"}, ActorRefined, false},
		{"name fills", &Actor{ID: "1"}, &Actor{ID: "1", Name: "Player"}, ActorRefined, false},
		{"same ID spelling", &Actor{ID: "1", Name: "Player"}, &Actor{ID: "1", Name: "P. Player"}, ActorRefined, false},
		{"different ID", &Actor{ID: "1", Name: "Player"}, &Actor{ID: "2", Name: "Player"}, ActorReplaced, true},
		{"name only changes", &Actor{Name: "Player"}, &Actor{Name: "Other"}, ActorAmbiguous, false},
		{"ID and conflicting name arrive", &Actor{Name: "Player"}, &Actor{ID: "1", Name: "Other"}, ActorAmbiguous, false},
		{"source drops actor", &Actor{ID: "1", Name: "Player"}, nil, ActorUnavailable, false},
		{"source drops ID", &Actor{ID: "1", Name: "Player"}, &Actor{Name: "Player"}, ActorUnavailable, false},
		{"source drops name", &Actor{ID: "1", Name: "Player"}, &Actor{ID: "1"}, ActorUnavailable, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := testIncident(testObservation().Match.Ref)
			after := before
			before.Actor = tc.before
			after.Actor = tc.after
			change, err := CompareIncident(before, after)
			if err != nil {
				t.Fatal(err)
			}
			if change.Actor != tc.want || change.SemanticChanged != tc.semantic {
				t.Fatalf("got %+v, actor=%s semantic=%v", change, tc.want, tc.semantic)
			}
		})
	}
}

// TestOccurrenceNeverMatchesByNameOrClock keeps source, match and play ownership correlated.
func TestOccurrenceNeverMatchesByNameOrClock(t *testing.T) {
	for _, mutate := range []func(*Incident){func(i *Incident) { i.Ref.PlayID = "different" }, func(i *Incident) { i.Ref.Match.ID = "different" }, func(i *Incident) { i.Ref.Match.Source = SourceAPIFootball }} {
		before := testIncident(testObservation().Match.Ref)
		after := before
		mutate(&after)
		if _, err := CompareIncident(before, after); !errors.Is(err, ErrDifferentOccurrence) {
			t.Fatalf("matched unproven occurrence: %v", err)
		}
	}
}

// TestSimultaneousLifecycleAndSemanticChange prevents confirmation from hiding a correction.
func TestSimultaneousLifecycleAndSemanticChange(t *testing.T) {
	before := testIncident(testObservation().Match.Ref)
	before.State = IncidentProvisional
	after := before
	after.State = IncidentConfirmed
	after.Actor = &Actor{ID: "replacement", Name: "Other"}
	after.TeamID = "away"
	change, err := CompareIncident(before, after)
	if err != nil {
		t.Fatal(err)
	}
	if !change.LifecycleChanged || !change.SemanticChanged || change.Actor != ActorReplaced {
		t.Fatalf("lost simultaneous evidence: %+v", change)
	}
}

// TestMutableClockAssistAndSubtypeDoNotChangeOccurrence leaves generation policy outside source comparison.
func TestMutableClockAssistAndSubtypeDoNotChangeOccurrence(t *testing.T) {
	before := testIncident(testObservation().Match.Ref)
	after := before
	after.Clock.Minute = intValue(29)
	after.Assist = &Actor{ID: "assist", Name: "Assist"}
	after.GoalType = GoalPenalty
	change, err := CompareIncident(before, after)
	if err != nil {
		t.Fatal(err)
	}
	if change.SemanticChanged || change.LifecycleChanged || !change.MetadataChanged {
		t.Fatalf("mutable refinement became identity: %+v", change)
	}
	before.Kind = KindDismissal
	before.GoalType = GoalUnspecified
	after = before
	after.DismissalType = DismissalSecondYellow
	change, err = CompareIncident(before, after)
	if err != nil {
		t.Fatal(err)
	}
	if change.SemanticChanged || !change.MetadataChanged {
		t.Fatalf("dismissal refinement changed identity: %+v", change)
	}
}

// TestKnownKindAndScopeCorrectionsRemainVisible prevents old discovery inputs being silently reused.
func TestKnownKindAndScopeCorrectionsRemainVisible(t *testing.T) {
	for _, mutate := range []func(*Incident){func(i *Incident) { i.Kind = KindMissedPenalty; i.GoalType = GoalUnspecified }, func(i *Incident) { i.Scope = ScopeShootout }} {
		before := testIncident(testObservation().Match.Ref)
		after := before
		mutate(&after)
		change, err := CompareIncident(before, after)
		if err != nil {
			t.Fatal(err)
		}
		if !change.SemanticChanged {
			t.Fatalf("lost semantic correction: %+v", change)
		}
	}
}

// TestKnowledgeEnrichmentAndLossRemainVisible keeps unknown facts from becoming an invisible no-op.
func TestKnowledgeEnrichmentAndLossRemainVisible(t *testing.T) {
	for _, mutate := range []func(*Incident){func(i *Incident) { i.Kind = KindUnknown; i.GoalType = GoalUnspecified }, func(i *Incident) { i.Scope = ScopeUnknown }, func(i *Incident) { i.TeamID = "" }} {
		known := testIncident(testObservation().Match.Ref)
		known.GoalType = GoalUnspecified
		unknown := known
		mutate(&unknown)
		for _, pair := range [][2]Incident{{unknown, known}, {known, unknown}} {
			change, err := CompareIncident(pair[0], pair[1])
			if err != nil {
				t.Fatal(err)
			}
			if change.LifecycleChanged || change.SemanticChanged || !change.MetadataChanged {
				t.Fatalf("knowledge change disappeared or became correction: %+v", change)
			}
		}
	}
}

// TestSparseWithdrawalAndReturnDescribeLifecycleWithoutRevivingAnApplicationEvent is synthetic sparse-state policy.
func TestSparseWithdrawalAndReturnDescribeLifecycleWithoutRevivingAnApplicationEvent(t *testing.T) {
	o := testObservation()
	before := testIncident(o.Match.Ref)
	withdrawn := Incident{Ref: before.Ref, State: IncidentWithdrawn, RawType: "deleted-after-review"}
	o.Inventory.Incidents = []Incident{withdrawn}
	if err := o.Validate(); err != nil {
		t.Fatalf("sparse explicit withdrawal rejected: %v", err)
	}
	change, err := CompareIncident(before, withdrawn)
	if err != nil {
		t.Fatal(err)
	}
	if !change.LifecycleChanged || change.SemanticChanged || change.Actor != ActorUnavailable {
		t.Fatalf("withdrawal invented scorer correction: %+v", change)
	}
	change, err = CompareIncident(withdrawn, before)
	if err != nil {
		t.Fatal(err)
	}
	if !change.LifecycleChanged || change.Actor != ActorRefined {
		t.Fatalf("source return hidden: %+v", change)
	}
	if before.Ref != withdrawn.Ref {
		t.Fatal("application-generation decision altered source occurrence")
	}
}
