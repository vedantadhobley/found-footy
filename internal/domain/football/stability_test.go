// Stability tests exercise continuous source evidence without polling counts, local clocks or external effects.
package football

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"
	"time"
)

// stabilityStart supplies one explicit receipt instant for deterministic source episodes.
func stabilityStart() time.Time { return time.Date(2026, 11, 15, 12, 0, 0, 0, time.UTC) }

// stabilityInput models a ready, independently trusted inventory observation.
func stabilityInput(i *Incident, at time.Time) IncidentEvidenceInput {
	return IncidentEvidenceInput{Match: testObservation().Match, Incident: i, Inventory: InventoryComplete,
		Ready: true, DestructiveAllowed: true, OmissionAllowed: true, At: at}
}

// advanceStability keeps test traces compact while preserving the explicit supplied timestamp.
func advanceStability(t *testing.T, previous IncidentEvidence, in IncidentEvidenceInput) IncidentEvidence {
	t.Helper()
	ref := testIncident(in.Match.Ref).Ref
	evidence, err := AdvanceIncidentEvidence(previous, ref, in)
	if err != nil {
		t.Fatal(err)
	}
	if err := evidence.Validate(); err != nil {
		t.Fatalf("reducer returned invalid evidence: %+v, %v", evidence, err)
	}
	return evidence
}

// requireStabilityInstant compares instants rather than Go location identities.
func requireStabilityInstant(t *testing.T, got *time.Time, want time.Time) {
	t.Helper()
	if got == nil || !got.Equal(want) {
		t.Fatalf("instant=%v, want %v", got, want)
	}
}

// planStability evaluates the approved minute windows without accessing a clock.
func planStability(t *testing.T, current *IncidentGeneration, evidence IncidentEvidence, at time.Time) IncidentTransition {
	t.Helper()
	plan, err := PlanIncidentTransition(current, evidence, at, time.Minute, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	return plan
}

// TestIncidentStabilityConfirmsByElapsedTimeNotMessageCount permits healthy quiet time but not instant packet votes.
func TestIncidentStabilityConfirmsByElapsedTimeNotMessageCount(t *testing.T) {
	at := stabilityStart()
	i := testIncident(testObservation().Match.Ref)
	evidence := advanceStability(t, IncidentEvidence{}, stabilityInput(&i, at))
	if plan := planStability(t, nil, evidence, at); plan.Action != IncidentCreate {
		t.Fatalf("initial action=%s", plan.Action)
	}
	current := &IncidentGeneration{Incident: cloneStabilityIncident(&i)}
	for _, seconds := range []int{0, 1, 2, 30, 59} {
		evidence = advanceStability(t, evidence, stabilityInput(&i, at.Add(time.Duration(seconds)*time.Second)))
		plan := planStability(t, current, evidence, evidence.UpdatedAt)
		if plan.Action != IncidentNoop {
			t.Fatalf("%d seconds action=%s", seconds, plan.Action)
		}
		requireStabilityInstant(t, plan.Deadline, at.Add(time.Minute))
	}
	if plan := planStability(t, current, evidence, at.Add(time.Minute)); plan.Action != IncidentConfirm || plan.Deadline != nil {
		t.Fatalf("elapsed minute did not confirm: %+v", plan)
	}
	current.Triggered = true
	if plan := planStability(t, current, evidence, at.Add(2*time.Minute)); plan.Action != IncidentNoop || plan.Deadline != nil {
		t.Fatal("confirmed generation requested a second search")
	}
}

// TestIncidentStabilityRetainsProvisionalAndUnknownFirstSeen keeps tweet cutoff independent of later confirmation readiness.
func TestIncidentStabilityRetainsProvisionalAndUnknownFirstSeen(t *testing.T) {
	for _, name := range []string{"provisional", "unknown actor"} {
		t.Run(name, func(t *testing.T) {
			at := stabilityStart()
			i := testIncident(testObservation().Match.Ref)
			if name == "provisional" {
				i.State = IncidentProvisional
			} else {
				i.Actor = nil
			}
			evidence := advanceStability(t, IncidentEvidence{}, stabilityInput(&i, at))
			requireStabilityInstant(t, evidence.FirstSeenAt, at)
			if evidence.Since != nil {
				t.Fatal("unqualified source observation earned confirmation time")
			}
			plan := planStability(t, nil, evidence, at)
			want := IncidentNoop
			if name == "unknown actor" {
				want = IncidentCreate
			}
			if plan.Action != want || plan.Deadline != nil {
				t.Fatalf("unqualified creation=%+v, want %s", plan, want)
			}
			i = testIncident(i.Ref.Match)
			evidence = advanceStability(t, evidence, stabilityInput(&i, at.Add(20*time.Second)))
			requireStabilityInstant(t, evidence.FirstSeenAt, at)
			requireStabilityInstant(t, evidence.Since, at.Add(20*time.Second))
		})
	}
}

// TestIncidentStabilityCatchingUpRetainsLocalFirstSeen preserves checkpoint
// receipt without mistaking source replay or recovery for healthy elapsed time.
func TestIncidentStabilityCatchingUpRetainsLocalFirstSeen(t *testing.T) {
	for _, state := range []IncidentState{IncidentConfirmed, IncidentProvisional} {
		t.Run(string(state), func(t *testing.T) {
			at := stabilityStart()
			i := testIncident(testObservation().Match.Ref)
			i.State = state
			in := stabilityInput(&i, at)
			in.Ready = false
			evidence := advanceStability(t, IncidentEvidence{}, in)
			requireStabilityInstant(t, evidence.FirstSeenAt, at)
			if evidence.Incident == nil || evidence.State != EvidenceUncertain || evidence.Since != nil || evidence.DestructiveSince != nil {
				t.Fatal("catching-up checkpoint lost facts or earned eligible time")
			}
			if plan := planStability(t, nil, evidence, at); plan.Action != IncidentNoop || plan.Deadline != nil {
				t.Fatal("catching-up checkpoint authorized canonical creation")
			}
			in.Incident, in.Inventory, in.At = nil, InventoryUnavailable, at.Add(5*time.Second)
			evidence = advanceStability(t, evidence, in)
			requireStabilityInstant(t, evidence.FirstSeenAt, at)
			if evidence.Incident == nil {
				t.Fatal("unready control message erased retained positive facts")
			}
			i.State = IncidentConfirmed
			in = stabilityInput(&i, at.Add(10*time.Second))
			evidence = advanceStability(t, evidence, in)
			requireStabilityInstant(t, evidence.FirstSeenAt, at)
			requireStabilityInstant(t, evidence.Since, in.At)
			requireStabilityInstant(t, evidence.DestructiveSince, in.At)
			if plan := planStability(t, nil, evidence, in.At); plan.Action != IncidentCreate {
				t.Fatal("ready current source facts did not permit fresh detection")
			}
		})
	}
}

// TestIncidentStabilityTransientContradictionCannotDisappear preserves a reset even if the owner sees only restored final facts.
func TestIncidentStabilityTransientContradictionCannotDisappear(t *testing.T) {
	for _, name := range []string{"withdrawal", "omission", "different actor", "different name only"} {
		t.Run(name, func(t *testing.T) {
			at := stabilityStart()
			i := testIncident(testObservation().Match.Ref)
			evidence := advanceStability(t, IncidentEvidence{}, stabilityInput(&i, at))
			changed := cloneStabilityIncident(&i)
			switch name {
			case "withdrawal":
				changed = &Incident{Ref: i.Ref, State: IncidentWithdrawn}
			case "omission":
				changed = nil
			case "different actor":
				changed.Actor.ID, changed.Actor.Name = "replacement", "Replacement"
			case "different name only":
				changed.Actor.ID, changed.Actor.Name = "", "Replacement"
			}
			evidence = advanceStability(t, evidence, stabilityInput(changed, at.Add(20*time.Second)))
			evidence = advanceStability(t, evidence, stabilityInput(&i, at.Add(40*time.Second)))
			if !reflect.DeepEqual(evidence.Incident, &i) {
				t.Fatal("test did not return to identical source facts")
			}
			requireStabilityInstant(t, evidence.Since, at.Add(40*time.Second))
			requireStabilityInstant(t, evidence.FirstSeenAt, at.Add(40*time.Second))
			plan := planStability(t, &IncidentGeneration{Incident: &i}, evidence, at.Add(time.Minute))
			if plan.Action != IncidentNoop {
				t.Fatal("owner incorrectly cashed in hidden contradictory time")
			}
			requireStabilityInstant(t, plan.Deadline, at.Add(100*time.Second))
		})
	}
}

// TestIncidentStabilityMetadataDoesNotRestart pins clock, assist, subtype and proven actor enrichment independently of search identity.
func TestIncidentStabilityMetadataDoesNotRestart(t *testing.T) {
	for _, name := range []string{"clock", "assist", "subtype", "known ID spelling", "ID arrives", "ID disappears"} {
		t.Run(name, func(t *testing.T) {
			at := stabilityStart()
			before := testIncident(testObservation().Match.Ref)
			if name == "ID arrives" {
				before.Actor.ID = ""
			}
			evidence := advanceStability(t, IncidentEvidence{}, stabilityInput(&before, at))
			after := cloneStabilityIncident(&before)
			switch name {
			case "clock":
				after.Clock.Minute = intValue(29)
			case "assist":
				after.Assist = &Actor{ID: "assist", Name: "Assist"}
			case "subtype":
				after.GoalType = GoalPenalty
			case "known ID spelling":
				after.Actor.Name = "P. Player"
			case "ID arrives":
				after.Actor.ID = "player-1"
			case "ID disappears":
				after.Actor.ID = ""
			}
			evidence = advanceStability(t, evidence, stabilityInput(after, at.Add(40*time.Second)))
			requireStabilityInstant(t, evidence.FirstSeenAt, at)
			requireStabilityInstant(t, evidence.Since, at)
			if name == "ID disappears" && evidence.Incident.Actor.ID != before.Actor.ID {
				t.Fatal("source ID omission erased known identity")
			}
			if plan := planStability(t, &IncidentGeneration{Incident: &before}, evidence, at.Add(time.Minute)); plan.Action != IncidentConfirm {
				t.Fatalf("metadata blocked confirmation: %+v", plan)
			}
		})
	}
}

// TestIncidentStabilityUncertaintyAndRecoveryResetOnlyPendingTime never converts offline time into positive/negative credit.
func TestIncidentStabilityUncertaintyAndRecoveryResetOnlyPendingTime(t *testing.T) {
	for _, name := range []string{"not ready", "continuity changed", "provisional", "name lost", "partial omitted", "unavailable inventory"} {
		t.Run(name, func(t *testing.T) {
			at := stabilityStart()
			i := testIncident(testObservation().Match.Ref)
			evidence := advanceStability(t, IncidentEvidence{}, stabilityInput(&i, at))
			changed := cloneStabilityIncident(&i)
			in := stabilityInput(changed, at.Add(50*time.Second))
			switch name {
			case "not ready":
				in.Ready = false
			case "continuity changed":
				in.ContinuityChanged = true
			case "provisional":
				in.Incident.State = IncidentProvisional
			case "name lost":
				in.Incident.Actor.Name = ""
			case "partial omitted":
				in.Incident, in.Inventory = nil, InventoryPartial
			case "unavailable inventory":
				in.Incident, in.Inventory = nil, InventoryUnavailable
			}
			evidence = advanceStability(t, evidence, in)
			stable := &IncidentGeneration{Incident: &i, Triggered: true}
			if plan := planStability(t, stable, evidence, at.Add(time.Minute)); plan.Action != IncidentNoop || plan.Deadline != nil {
				t.Fatal("interruption removed or restarted an already triggered event")
			}
			evidence = advanceStability(t, evidence, stabilityInput(&i, at.Add(70*time.Second)))
			requireStabilityInstant(t, evidence.FirstSeenAt, at)
			if name == "continuity changed" {
				requireStabilityInstant(t, evidence.Since, at.Add(50*time.Second))
			} else {
				requireStabilityInstant(t, evidence.Since, at.Add(70*time.Second))
			}
		})
	}
}

// TestIncidentStabilityNegativeEvidenceNeedsPermissions keeps partial omission, parity holds and semantic recovery out of removal time.
func TestIncidentStabilityNegativeEvidenceNeedsPermissions(t *testing.T) {
	at := stabilityStart()
	i := testIncident(testObservation().Match.Ref)
	base := advanceStability(t, IncidentEvidence{}, stabilityInput(&i, at))
	for _, name := range []string{"partial", "unavailable", "parity hold", "policy hold", "withdrawal policy hold"} {
		t.Run(name, func(t *testing.T) {
			in := stabilityInput(nil, at.Add(20*time.Second))
			switch name {
			case "partial":
				in.Inventory = InventoryPartial
			case "unavailable":
				in.Inventory = InventoryUnavailable
			case "parity hold":
				in.OmissionAllowed = false
			case "policy hold":
				in.DestructiveAllowed = false
			case "withdrawal policy hold":
				in.DestructiveAllowed = false
				in.Incident = &Incident{Ref: i.Ref, State: IncidentWithdrawn}
			}
			evidence := advanceStability(t, base, in)
			if evidence.State != EvidenceUncertain || evidence.Since != nil {
				t.Fatal("uncertain negative evidence acquired removal credit")
			}
			in = stabilityInput(nil, at.Add(90*time.Second))
			evidence = advanceStability(t, evidence, in)
			requireStabilityInstant(t, evidence.Since, in.At)
		})
	}
	partialPositive := stabilityInput(&i, at)
	partialPositive.Inventory = InventoryPartial
	positive := advanceStability(t, IncidentEvidence{}, partialPositive)
	requireStabilityInstant(t, positive.Since, at)
}

// TestIncidentStabilityDistinctNegativeCausesAndRemoval retains explicit reclassification instead of mislabeling it as omission or VAR evidence.
func TestIncidentStabilityDistinctNegativeCausesAndRemoval(t *testing.T) {
	for _, name := range []string{"withdrawal", "omission", "red to yellow", "penalty to shootout"} {
		t.Run(name, func(t *testing.T) {
			at := stabilityStart()
			i := testIncident(testObservation().Match.Ref)
			if name == "red to yellow" {
				i.Kind, i.GoalType = KindDismissal, GoalUnspecified
			}
			if name == "penalty to shootout" {
				i.Kind, i.GoalType = KindMissedPenalty, GoalUnspecified
			}
			evidence := advanceStability(t, IncidentEvidence{}, stabilityInput(&i, at))
			current := &IncidentGeneration{Incident: &i, Triggered: true}
			changed := cloneStabilityIncident(&i)
			want := EvidenceReclassified
			switch name {
			case "withdrawal":
				changed = &Incident{Ref: i.Ref, State: IncidentWithdrawn}
				want = EvidenceWithdrawn
			case "omission":
				changed = nil
				want = EvidenceOmitted
			case "red to yellow":
				changed.Kind = KindOther
			case "penalty to shootout":
				changed.Scope, changed.Clock.Period = ScopeShootout, PeriodShootout
			}
			evidence = advanceStability(t, evidence, stabilityInput(changed, at.Add(10*time.Second)))
			if evidence.State != want {
				t.Fatalf("state=%s, want %s", evidence.State, want)
			}
			plan := planStability(t, current, evidence, at.Add(69*time.Second))
			if plan.Action != IncidentNoop {
				t.Fatal("removed before a full minute")
			}
			requireStabilityInstant(t, plan.Deadline, at.Add(70*time.Second))
			if plan := planStability(t, current, evidence, at.Add(70*time.Second)); plan.Action != IncidentRemove {
				t.Fatal("negative minute did not remove")
			}
			current.Removed = true
			if plan := planStability(t, current, evidence, at.Add(90*time.Second)); plan.Action != IncidentNoop || plan.Deadline != nil {
				t.Fatal("removed generation was removed twice")
			}
			evidence = advanceStability(t, evidence, stabilityInput(&i, at.Add(100*time.Second)))
			if plan := planStability(t, current, evidence, evidence.UpdatedAt); plan.Action != IncidentCreate {
				t.Fatal("return revived the old generation instead of requesting creation")
			}
			requireStabilityInstant(t, evidence.FirstSeenAt, at.Add(100*time.Second))
		})
	}
}

// TestIncidentStabilityRemovedReturnAfterGapStartsFresh pins retired-cutoff loss across replay and old-envelope recovery.
func TestIncidentStabilityRemovedReturnAfterGapStartsFresh(t *testing.T) {
	for _, negative := range []IncidentEvidenceState{EvidenceWithdrawn, EvidenceOmitted, EvidenceReclassified} {
		for _, legacy := range []bool{false, true} {
			name := string(negative)
			if legacy {
				name += "/legacy_cutoff"
			}
			t.Run(name, func(t *testing.T) {
				at := stabilityStart()
				i := testIncident(testObservation().Match.Ref)
				evidence := advanceStability(t, IncidentEvidence{}, stabilityInput(&i, at))
				var changed *Incident
				switch negative {
				case EvidenceWithdrawn:
					changed = &Incident{Ref: i.Ref, State: IncidentWithdrawn}
				case EvidenceReclassified:
					changed = cloneStabilityIncident(&i)
					changed.Kind, changed.GoalType = KindOther, GoalUnspecified
				}
				evidence = advanceStability(t, evidence, stabilityInput(changed, at.Add(10*time.Second)))
				if evidence.State != negative || evidence.FirstSeenAt != nil || evidence.Incident == nil {
					t.Fatal("trusted negative did not retire the cutoff while retaining diagnostic facts")
				}
				current := &IncidentGeneration{Incident: &i, Triggered: true, Removed: true}
				if legacy {
					evidence.FirstSeenAt = &at // Persisted before retired cutoffs were cleared.
				}
				gap := stabilityInput(nil, at.Add(80*time.Second))
				gap.Ready, gap.Inventory, gap.ContinuityChanged = false, InventoryUnavailable, true
				evidence = advanceStability(t, evidence, gap)
				if evidence.FirstSeenAt != nil || evidence.Incident == nil || evidence.State != EvidenceUncertain {
					t.Fatal("gap revived the retired candidate cutoff or erased diagnostic facts")
				}
				in := stabilityInput(&i, at.Add(100*time.Second))
				in.Ready = false
				evidence = advanceStability(t, evidence, in)
				requireStabilityInstant(t, evidence.FirstSeenAt, in.At)
				if evidence.Since != nil || planStability(t, current, evidence, in.At).Action != IncidentNoop {
					t.Fatal("catching-up return earned confirmation or revived a removed event")
				}
				in.Ready, in.At = true, at.Add(110*time.Second)
				evidence = advanceStability(t, evidence, in)
				requireStabilityInstant(t, evidence.FirstSeenAt, at.Add(100*time.Second))
				requireStabilityInstant(t, evidence.Since, in.At)
				if planStability(t, current, evidence, in.At).Action != IncidentCreate {
					t.Fatal("ready return must request a new generation")
				}
				fresh := &IncidentGeneration{Incident: &i}
				if plan := planStability(t, fresh, evidence, at.Add(169*time.Second)); plan.Action != IncidentNoop {
					t.Fatal("return confirmed before a full current-ready minute")
				}
				if plan := planStability(t, fresh, evidence, at.Add(170*time.Second)); plan.Action != IncidentConfirm {
					t.Fatal("fresh return failed to confirm after a full current-ready minute")
				}
			})
		}
	}
}

// TestIncidentStabilityDiagnosticFactsDoNotRequireCutoff keeps negative/uncertain retention distinct from a positive candidate.
func TestIncidentStabilityDiagnosticFactsDoNotRequireCutoff(t *testing.T) {
	at := stabilityStart()
	i := testIncident(testObservation().Match.Ref)
	base := advanceStability(t, IncidentEvidence{}, stabilityInput(&i, at))
	for _, state := range []IncidentEvidenceState{EvidenceWithdrawn, EvidenceOmitted, EvidenceReclassified, EvidenceUncertain} {
		evidence := base
		evidence.State, evidence.FirstSeenAt, evidence.DestructiveSince = state, nil, nil
		if state == EvidenceUncertain {
			evidence.Since = nil
		}
		if err := evidence.Validate(); err != nil {
			t.Fatalf("diagnostic %s facts required a candidate cutoff: %v", state, err)
		}
	}
	bad := base
	bad.Incident, bad.State, bad.Since, bad.DestructiveSince = nil, EvidenceUncertain, nil, nil
	if bad.Validate() == nil {
		t.Fatal("cutoff without an incident was accepted")
	}
}

// TestIncidentStabilityCorrectionWaitsBeforeAtomicReplacement retains original public attribution while the new search context qualifies.
func TestIncidentStabilityCorrectionWaitsBeforeAtomicReplacement(t *testing.T) {
	for _, name := range []string{"different ID", "name-only change", "ID with conflicting name", "team", "kind"} {
		t.Run(name, func(t *testing.T) {
			at := stabilityStart()
			before := testIncident(testObservation().Match.Ref)
			if name == "name-only change" || name == "ID with conflicting name" {
				before.Actor.ID = ""
			}
			evidence := advanceStability(t, IncidentEvidence{}, stabilityInput(&before, at))
			after := cloneStabilityIncident(&before)
			switch name {
			case "different ID":
				after.Actor.ID = "different"
			case "name-only change":
				after.Actor.Name = "Other"
			case "ID with conflicting name":
				after.Actor.ID, after.Actor.Name = "player-2", "Other"
			case "team":
				after.TeamID = "away"
			case "kind":
				after.Kind, after.GoalType = KindMissedPenalty, GoalUnspecified
			}
			evidence = advanceStability(t, evidence, stabilityInput(after, at.Add(20*time.Second)))
			current := &IncidentGeneration{Incident: &before, Triggered: true}
			plan := planStability(t, current, evidence, at.Add(79*time.Second))
			if plan.Action != IncidentNoop {
				t.Fatal("correction replaced or refined canonical attribution early")
			}
			requireStabilityInstant(t, plan.Deadline, at.Add(80*time.Second))
			if plan := planStability(t, current, evidence, at.Add(80*time.Second)); plan.Action != IncidentReplace || plan.Deadline != nil {
				t.Fatal("stable correction did not request atomic replacement")
			}
		})
	}
}

// TestIncidentStabilityCorrectionCannotCashUntrustedTime keeps positive search
// eligibility separate from the permission to retire a live generation.
func TestIncidentStabilityCorrectionCannotCashUntrustedTime(t *testing.T) {
	at := stabilityStart()
	before := testIncident(testObservation().Match.Ref)
	evidence := advanceStability(t, IncidentEvidence{}, stabilityInput(&before, at))
	after := cloneStabilityIncident(&before)
	after.Actor.ID, after.Actor.Name = "replacement", "Replacement"
	in := stabilityInput(after, at.Add(20*time.Second))
	in.DestructiveAllowed = false
	evidence = advanceStability(t, evidence, in)
	current := &IncidentGeneration{Incident: &before, Triggered: true}
	plan := planStability(t, current, evidence, at.Add(90*time.Second))
	if plan.Action != IncidentNoop || plan.Deadline != nil || evidence.DestructiveSince != nil {
		t.Fatal("held correction acquired a destructive timer or expired wake loop")
	}
	in.DestructiveAllowed, in.At = true, at.Add(100*time.Second)
	evidence = advanceStability(t, evidence, in)
	requireStabilityInstant(t, evidence.Since, at.Add(20*time.Second))
	requireStabilityInstant(t, evidence.DestructiveSince, at.Add(100*time.Second))
	plan = planStability(t, current, evidence, at.Add(159*time.Second))
	if plan.Action != IncidentNoop {
		t.Fatal("policy recovery cashed untrusted correction time")
	}
	requireStabilityInstant(t, plan.Deadline, at.Add(160*time.Second))
	if plan := planStability(t, current, evidence, at.Add(160*time.Second)); plan.Action != IncidentReplace {
		t.Fatal("trusted correction minute did not replace")
	}
	// A genuinely new generation may still use qualified positive evidence while
	// destructive policy is held; no prior event is being retired in that case.
	in.DestructiveAllowed, in.At = false, at.Add(170*time.Second)
	evidence = advanceStability(t, evidence, in)
	if plan := planStability(t, &IncidentGeneration{Incident: after}, evidence, in.At); plan.Action != IncidentConfirm {
		t.Fatal("positive-only policy incorrectly blocked a new confirmation")
	}
}

// TestIncidentStabilityRejectsMalformedAndBackwardEvidence rejects forged persistence and misowned input, not only source parser failures.
func TestIncidentStabilityRejectsMalformedAndBackwardEvidence(t *testing.T) {
	at := stabilityStart()
	i := testIncident(testObservation().Match.Ref)
	base := advanceStability(t, IncidentEvidence{}, stabilityInput(&i, at))
	for _, mutate := range []func(*IncidentEvidence){
		func(e *IncidentEvidence) { e.State = "future-state" },
		func(e *IncidentEvidence) { e.Since = nil },
		func(e *IncidentEvidence) { future := at.Add(time.Minute); e.Since = &future },
		func(e *IncidentEvidence) { e.FirstSeenAt = nil },
		func(e *IncidentEvidence) { e.Incident.Ref.PlayID = "foreign" },
		func(e *IncidentEvidence) { e.Incident.Actor.Name = "bad\x00name" },
		func(e *IncidentEvidence) { e.Incident.GoalType = "unknown-subtype" },
	} {
		bad := base
		bad.Incident = cloneStabilityIncident(base.Incident)
		mutate(&bad)
		if bad.Validate() == nil {
			t.Fatal("malformed persisted evidence accepted")
		}
	}
	for _, mutate := range []func(*IncidentEvidenceInput){
		func(in *IncidentEvidenceInput) { in.At = at.Add(-time.Second) },
		func(in *IncidentEvidenceInput) { in.Incident.Ref.PlayID = "foreign" },
		func(in *IncidentEvidenceInput) { in.Inventory = InventoryUnavailable },
	} {
		in := stabilityInput(cloneStabilityIncident(&i), at)
		mutate(&in)
		if _, err := AdvanceIncidentEvidence(base, i.Ref, in); !errors.Is(err, ErrInvalidStability) {
			t.Fatalf("invalid input accepted: %v", err)
		}
	}
	if _, err := PlanIncidentTransition(nil, base, at.Add(-time.Second), time.Minute, time.Minute); !errors.Is(err, ErrInvalidStability) {
		t.Fatal("backward planning clock accepted")
	}
	if _, err := PlanIncidentTransition(nil, base, at, 0, time.Minute); !errors.Is(err, ErrInvalidStability) {
		t.Fatal("zero confirmation window accepted")
	}
}

// TestIncidentStabilitySerializationAndOwnership keeps evidence durable and detached from reused source snapshots.
func TestIncidentStabilitySerializationAndOwnership(t *testing.T) {
	at := stabilityStart()
	i := testIncident(testObservation().Match.Ref)
	i.Assist, i.SourceOrder, i.ScoreAfter.Home = &Actor{Name: "Assist"}, intValue(0), intValue(0)
	first := advanceStability(t, IncidentEvidence{}, stabilityInput(&i, at))
	second := advanceStability(t, first, stabilityInput(&i, at.Add(time.Second)))
	*second.Incident.Clock.Minute = 99
	second.Incident.Actor.Name, second.Incident.Assist.Name = "Changed", "Changed"
	*second.Incident.SourceOrder, *second.Incident.ScoreAfter.Home = 9, 9
	if *first.Incident.Clock.Minute != 30 || first.Incident.Actor.Name != "Player" || first.Incident.Assist.Name != "Assist" || *i.SourceOrder != 0 || *i.ScoreAfter.Home != 0 {
		t.Fatal("reducer aliased mutable source state")
	}
	encoded, err := json.Marshal(first)
	if err != nil {
		t.Fatal(err)
	}
	var decoded IncidentEvidence
	if err := json.Unmarshal(encoded, &decoded); err != nil || decoded.Validate() != nil || !reflect.DeepEqual(decoded, first) {
		t.Fatalf("evidence did not roundtrip: %v", err)
	}
}
