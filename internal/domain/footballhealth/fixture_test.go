// Native health regressions distinguish source corrections from corruption, preserve original baselines and require measured recovery rather than packet counts.
package footballhealth

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/vedantadhobley/found-footy/internal/domain/football"
	"github.com/vedantadhobley/found-footy/internal/domain/providerintegrity"
)

// integer makes nullable synthetic sporting facts without invented missing precision.
func integer(n int) *int { return &n }

// healthObservation is a complete same-source inventory with a named-independent goal.
func healthObservation(minute, score int) football.Observation {
	ref := football.MatchRef{Source: football.SourceESPN, ID: "match"}
	return football.Observation{Match: football.Match{Ref: ref, Kickoff: time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC),
		Home: football.Team{ID: "home"}, Away: football.Team{ID: "away"}, Competition: football.Competition{ID: "league"},
		Phase: football.PhasePlaying, Clock: football.Clock{Minute: integer(minute), Period: football.PeriodFirstHalf}, Score: football.Score{Home: integer(score), Away: integer(0)}},
		Inventory: football.IncidentInventory{State: football.InventoryComplete, Incidents: []football.Incident{{Ref: football.OccurrenceRef{Match: ref, PlayID: "goal"}, State: football.IncidentConfirmed, Kind: football.KindGoal, Scope: football.ScopeMatch, TeamID: "home", Clock: football.Clock{Minute: integer(5), Period: football.PeriodFirstHalf}}}}}
}

// stableGoal supplies immutable source occurrence identity instead of a player natural key.
func stableGoal() []Play {
	return []Play{{ID: "goal", TeamID: "home", Kind: football.KindGoal, Clock: football.Clock{Minute: integer(5), Period: football.PeriodFirstHalf}}}
}

// observeTest applies one real logical delivery with a fixed test-owned lineage.
func observeTest(t *testing.T, previous State, at time.Time, observation football.Observation, stable []Play) State {
	t.Helper()
	next, err := Observe(previous, Input{At: at, Ready: true, Generation: 1, Continuity: 1, Observation: &observation, Stable: stable})
	require.NoError(t, err)
	require.NoError(t, next.Validate())
	return next
}

// hasCause checks independent durable restrictions without relying on slice order.
func hasCause(state State, kind CauseKind) bool {
	for _, c := range state.Causes {
		if c.Kind == kind {
			return true
		}
	}
	return false
}

// TestPartialInventoryAndExplicitWithdrawalAreIndependent permits supported
// negatives while partial omission itself remains no disappearance evidence.
func TestPartialInventoryAndExplicitWithdrawalAreIndependent(t *testing.T) {
	at := time.Date(2026, 11, 16, 12, 40, 0, 0, time.UTC)
	o := healthObservation(40, 1)
	s := observeTest(t, State{}, at, o, stableGoal())
	o.Inventory.State = football.InventoryPartial
	o.Inventory.Incidents = nil
	s = observeTest(t, s, at.Add(30*time.Second), o, stableGoal())
	require.Equal(t, providerintegrity.PolicyTrusted, s.Policy())
	require.False(t, s.Complete)
	require.False(t, hasCause(s, CauseMissing))
	o.Match.Score.Home = integer(0)
	o.Inventory.Incidents = []football.Incident{{Ref: football.OccurrenceRef{Match: o.Match.Ref, PlayID: "goal"}, State: football.IncidentWithdrawn}}
	s = observeTest(t, s, at.Add(time.Minute), o, stableGoal())
	require.Equal(t, providerintegrity.PolicyTrusted, s.Policy())
	require.Equal(t, 0, *s.Match.Score.Home)
	o.Inventory.State = football.InventoryComplete
	o.Inventory.Incidents = []football.Incident{}
	s = observeTest(t, s, at.Add(90*time.Second), o, stableGoal())
	require.Equal(t, providerintegrity.PolicyTrusted, s.Policy(), "later omission cannot forget an explicit cancellation")
	require.Len(t, s.Corrections, 1)
}

// TestUnexplainedLossRetainsBaselineUntilNativeProof prevents shadow canonical
// changes or quiet repeated bad snapshots from self-certifying recovery.
func TestUnexplainedLossRetainsBaselineUntilNativeProof(t *testing.T) {
	at := time.Date(2026, 11, 16, 12, 40, 0, 0, time.UTC)
	o := healthObservation(40, 1)
	s := observeTest(t, State{}, at, o, stableGoal())
	o.Match.Score.Home = integer(0)
	o.Inventory.Incidents = []football.Incident{}
	s = observeTest(t, s, at.Add(30*time.Second), o, stableGoal())
	require.True(t, hasCause(s, CauseMissing))
	require.True(t, hasCause(s, CauseScore))
	require.Equal(t, 1, *s.Match.Score.Home)
	onset := s.Causes[0].Since
	s = observeTest(t, s, at.Add(time.Minute), o, nil)
	require.Equal(t, providerintegrity.PolicyPositiveOnly, s.Policy())
	require.Equal(t, onset, s.Causes[0].Since)
	o.Inventory.State = football.InventoryPartial
	o.Inventory.Incidents = []football.Incident{{Ref: football.OccurrenceRef{Match: o.Match.Ref, PlayID: "goal"}, State: football.IncidentWithdrawn}}
	s = observeTest(t, s, at.Add(90*time.Second), o, stableGoal())
	require.Equal(t, providerintegrity.PolicyTrusted, s.Policy(), "explicit late withdrawal resolves the retained missing and score baselines")
}

// TestRecentCoherentSingleGoalOmissionRetainsVARAllowance requires exact score,
// same-period clocks and one missing play; old/multiple losses remain anomalies.
func TestRecentCoherentSingleGoalOmissionRetainsVARAllowance(t *testing.T) {
	at := time.Date(2026, 11, 16, 12, 10, 0, 0, time.UTC)
	o := healthObservation(10, 1)
	s := observeTest(t, State{}, at, o, stableGoal())
	o.Match.Score.Home = integer(0)
	o.Inventory.Incidents = []football.Incident{}
	s = observeTest(t, s, at.Add(30*time.Second), o, stableGoal())
	require.Equal(t, providerintegrity.PolicyTrusted, s.Policy())
	require.Equal(t, 0, *s.Match.Score.Home)
}

// TestWithdrawalAndScoreCanArriveIndependently retains usable cancellation
// proof until the scoreboard catches up rather than requiring lockstep updates.
func TestWithdrawalAndScoreCanArriveIndependently(t *testing.T) {
	at := time.Date(2026, 11, 16, 12, 40, 0, 0, time.UTC)
	o := healthObservation(40, 1)
	s := observeTest(t, State{}, at, o, stableGoal())
	o.Inventory.State = football.InventoryPartial
	o.Inventory.Incidents = []football.Incident{{Ref: football.OccurrenceRef{Match: o.Match.Ref, PlayID: "goal"}, State: football.IncidentWithdrawn}}
	s = observeTest(t, s, at.Add(30*time.Second), o, stableGoal())
	require.Equal(t, providerintegrity.PolicyTrusted, s.Policy())
	o.Match.Score.Home = integer(0)
	o.Inventory.State = football.InventoryComplete
	o.Inventory.Incidents = []football.Incident{}
	s = observeTest(t, s, at.Add(time.Minute), o, stableGoal())
	require.Equal(t, providerintegrity.PolicyTrusted, s.Policy())
	require.Equal(t, 0, *s.Match.Score.Home)
}

// TestPendingGoalWithdrawalPrecedesScore keeps a sparse away-side tombstone
// usable after it disappears, but not after a positive return.
func TestPendingGoalWithdrawalPrecedesScore(t *testing.T) {
	at := time.Date(2026, 12, 19, 14, 17, 0, 0, time.UTC)
	o := healthObservation(6, 0)
	o.Match.Score.Away = integer(1)
	o.Inventory.Incidents[0].TeamID = "away"
	goal := o.Inventory.Incidents[0]
	s := observeTest(t, State{}, at, o, nil)
	in := Input{At: at.Add(time.Second), Generation: 1, Continuity: 1, Ready: true, Observation: &o,
		PendingGoals: []Play{{ID: goal.Ref.PlayID, TeamID: goal.TeamID, Kind: goal.Kind, Clock: goal.Clock}}}
	o.Inventory.Incidents = []football.Incident{{Ref: goal.Ref, State: football.IncidentWithdrawn}}
	withdrawn, err := Observe(s, in)
	require.NoError(t, err)
	require.Len(t, withdrawn.Corrections, 1)
	require.False(t, withdrawn.Corrections[0].Applied)

	in.At = at.Add(2 * time.Second)
	o.Inventory.Incidents = []football.Incident{goal}
	returned, err := Observe(withdrawn, in)
	require.NoError(t, err)
	require.Empty(t, returned.Corrections)

	in.At = at.Add(3 * time.Second)
	o.Inventory.Incidents = []football.Incident{}
	o.Match.Score.Away = integer(0)
	next, err := Observe(withdrawn, in)
	require.NoError(t, err)
	require.Equal(t, providerintegrity.PolicyTrusted, next.Policy())
	require.Len(t, next.Corrections, 1)
	require.True(t, next.Corrections[0].Applied)
	held, err := Observe(returned, in)
	require.NoError(t, err)
	require.True(t, hasCause(held, CauseScore))
	require.False(t, hasCause(held, CauseMissing))
}

// TestPendingGoalsRequireExplicitProof keeps early detections out of the
// stable omission allowance, even with a recent goal and coherent totals.
func TestPendingGoalsRequireExplicitProof(t *testing.T) {
	at := time.Date(2026, 12, 10, 19, 29, 0, 0, time.UTC)
	o := healthObservation(6, 1)
	s := observeTest(t, State{}, at, o, nil)
	ref := o.Inventory.Incidents[0].Ref
	other := ref
	other.PlayID = "unrelated"
	o.Match.Score.Home = integer(0)
	in := Input{At: at.Add(time.Second), Generation: 1, Continuity: 1, Ready: true, Observation: &o, PendingGoals: stableGoal()}
	for name, incidents := range map[string][]football.Incident{
		"omission":   {},
		"other play": {{Ref: other, State: football.IncidentWithdrawn}},
		"other side": {{Ref: ref, State: football.IncidentWithdrawn, TeamID: "away"}},
	} {
		t.Run(name, func(t *testing.T) {
			o.Inventory.Incidents = incidents
			next, err := Observe(s, in)
			require.NoError(t, err)
			require.Empty(t, next.Corrections)
			require.True(t, hasCause(next, CauseScore))
			require.False(t, hasCause(next, CauseMissing))
		})
	}
	in.Stable = stableGoal()
	_, err := Observe(s, in)
	require.ErrorIs(t, err, ErrInvalid, "a play cannot belong to both sets")
}

// TestScoreRecoveryRequiresOnlyPreviouslyKnownSides does not turn an absent
// opposing scoreboard value into a permanent restoration requirement.
func TestScoreRecoveryRequiresOnlyPreviouslyKnownSides(t *testing.T) {
	at := time.Date(2026, 11, 16, 12, 40, 0, 0, time.UTC)
	o := healthObservation(40, 1)
	o.Match.Score.Away = nil
	s := observeTest(t, State{}, at, o, nil)
	o.Match.Score.Home = integer(0)
	s = observeTest(t, s, at.Add(30*time.Second), o, nil)
	require.True(t, hasCause(s, CauseScore))
	o.Match.Score.Home = integer(1)
	s = observeTest(t, s, at.Add(time.Minute), o, nil)
	require.False(t, hasCause(s, CauseScore))
}

// TestShootoutRollbackCannotUseOrdinaryGoalCancellation keeps both result
// scoreboards independent and requires restoration of known shootout values.
func TestShootoutRollbackCannotUseOrdinaryGoalCancellation(t *testing.T) {
	at := time.Date(2026, 11, 16, 12, 40, 0, 0, time.UTC)
	o := healthObservation(40, 1)
	o.Match.Phase = football.PhaseShootout
	o.Match.Clock = football.Clock{Period: football.PeriodShootout}
	o.Match.Shootout = football.Score{Home: integer(4), Away: integer(3)}
	s := observeTest(t, State{}, at, o, stableGoal())
	o.Match.Shootout.Home = integer(2)
	s = observeTest(t, s, at.Add(30*time.Second), o, stableGoal())
	require.True(t, hasCause(s, CauseScore))
	require.Equal(t, 4, *s.Match.Shootout.Home)
	o.Match.Shootout.Home = integer(4)
	s = observeTest(t, s, at.Add(time.Minute), o, stableGoal())
	require.False(t, hasCause(s, CauseScore))
	o.Match.Shootout = football.Score{}
	s = observeTest(t, s, at.Add(90*time.Second), o, stableGoal())
	require.Equal(t, 4, *s.Match.Shootout.Home)
	require.False(t, hasCause(s, CauseScore))
}

// TestGapsPreserveCausesAndRevokeContinuity does not let a fresh reader token
// erase a prior source contradiction or count downtime as continuous evidence.
func TestGapsPreserveCausesAndRevokeContinuity(t *testing.T) {
	at := time.Date(2026, 11, 16, 12, 40, 0, 0, time.UTC)
	o := healthObservation(40, 1)
	s := observeTest(t, State{}, at, o, stableGoal())
	o.Match.Score.Home = integer(0)
	o.Inventory.Incidents = []football.Incident{}
	s = observeTest(t, s, at.Add(30*time.Second), o, stableGoal())
	onset := s.Causes[0].Since
	gapped, err := Observe(s, Input{At: at.Add(time.Minute), Ready: false, Generation: 2, Continuity: 0, Stable: stableGoal()})
	require.NoError(t, err)
	require.Equal(t, providerintegrity.PolicyRejected, gapped.Policy())
	require.True(t, gapped.ContinuousSince.IsZero())
	require.Equal(t, onset, gapped.Causes[0].Since)
	recovered, err := Observe(gapped, Input{At: at.Add(90 * time.Second), Ready: true, Generation: 2, Continuity: 1, Observation: &o, Stable: stableGoal()})
	require.NoError(t, err)
	require.False(t, hasCause(recovered, CauseUnavailable))
	require.True(t, hasCause(recovered, CauseMissing))
	require.Equal(t, at.Add(90*time.Second), recovered.ContinuousSince)
}

// stalledState proves continuous source delivery before declaring a frozen running clock.
func stalledState(t *testing.T, at time.Time, minute int, duration time.Duration) State {
	t.Helper()
	o := healthObservation(minute, 1)
	var s State
	for elapsed := time.Duration(0); elapsed <= duration; elapsed += 30 * time.Second {
		s = observeTest(t, s, at.Add(elapsed), o, stableGoal())
	}
	return s
}

// TestClockRecoveryNeedsRealProgressOrSpacedForwardPhase rejects packet floods,
// score edits and rollback-return oscillation as fake freshness evidence.
func TestClockRecoveryNeedsRealProgressOrSpacedForwardPhase(t *testing.T) {
	at := time.Date(2026, 11, 16, 12, 30, 0, 0, time.UTC)
	s := stalledState(t, at, 30, 3*time.Minute)
	require.True(t, hasCause(s, CauseStalled))
	o := healthObservation(30, 2)
	for i := 1; i <= 20; i++ {
		s = observeTest(t, s, at.Add(3*time.Minute+time.Duration(i)*time.Second), o, stableGoal())
	}
	require.True(t, hasCause(s, CauseStalled))
	o.Match.Clock.Minute = integer(20)
	s = observeTest(t, s, at.Add(210*time.Second), o, stableGoal())
	require.True(t, hasCause(s, CauseClock))
	o.Match.Clock.Minute = integer(30)
	s = observeTest(t, s, at.Add(240*time.Second), o, stableGoal())
	require.True(t, hasCause(s, CauseStalled))
	o.Match.Clock.Minute = integer(31)
	s = observeTest(t, s, at.Add(270*time.Second), o, stableGoal())
	require.True(t, hasCause(s, CauseStalled))
	o.Match.Clock.Minute = integer(32)
	s = observeTest(t, s, at.Add(300*time.Second), o, stableGoal())
	require.False(t, hasCause(s, CauseStalled))
	require.False(t, hasCause(s, CauseClock))
	s = stalledState(t, at, 30, 3*time.Minute)
	o = healthObservation(45, 1)
	o.Match.Phase = football.PhaseInterval
	s = observeTest(t, s, at.Add(181*time.Second), o, stableGoal())
	for i := 182; i < 200; i++ {
		s = observeTest(t, s, at.Add(time.Duration(i)*time.Second), o, stableGoal())
	}
	require.True(t, hasCause(s, CauseStalled))
	s = observeTest(t, s, at.Add(211*time.Second), o, stableGoal())
	require.True(t, hasCause(s, CauseStalled))
	s = observeTest(t, s, at.Add(241*time.Second), o, stableGoal())
	require.False(t, hasCause(s, CauseStalled))
}

// TestBoundaryAndPeriodPrecisionDoNotInventExtraTime keeps known boundary
// warnings, generic breaks and added-time transitions distinct.
func TestBoundaryAndPeriodPrecisionDoNotInventExtraTime(t *testing.T) {
	at := time.Date(2026, 11, 16, 12, 45, 0, 0, time.UTC)
	s := stalledState(t, at, 45, 10*time.Minute)
	require.True(t, hasCause(s, CauseBoundary))
	require.Equal(t, providerintegrity.PolicyTrusted, s.Policy())
	o := healthObservation(45, 1)
	o.Match.Phase = football.PhaseInterval
	o.Match.Clock.Period = football.PeriodUnknown
	s = observeTest(t, s, at.Add(630*time.Second), o, stableGoal())
	o.Match.Phase = football.PhasePlaying
	o.Match.Clock.Period = football.PeriodSecondHalf
	o.Match.Clock.Minute = integer(46)
	s = observeTest(t, s, at.Add(660*time.Second), o, stableGoal())
	require.False(t, hasCause(s, CausePhase))
	o = healthObservation(45, 1)
	o.Match.Clock.Extra = integer(7)
	s = observeTest(t, State{}, at, o, stableGoal())
	o.Match.Clock.Extra = nil
	s = observeTest(t, s, at.Add(30*time.Second), o, stableGoal())
	require.False(t, hasCause(s, CauseClock), "missing extra is not a seven-minute rollback")
	o.Match.Clock.Period = football.PeriodSecondHalf
	o.Match.Clock.Minute = integer(46)
	s = observeTest(t, s, at.Add(time.Minute), o, stableGoal())
	require.False(t, hasCause(s, CauseClock))
	require.False(t, hasCause(s, CausePhase))
}

// TestDBOnlyAssessmentsCannotAdvanceRecovery separates elapsed-time health
// checks from the fresh upstream samples required to close clock causes.
func TestDBOnlyAssessmentsCannotAdvanceRecovery(t *testing.T) {
	at := time.Date(2026, 11, 16, 12, 30, 0, 0, time.UTC)
	s := stalledState(t, at, 30, 3*time.Minute)
	o := healthObservation(45, 1)
	o.Match.Phase = football.PhaseInterval
	s = observeTest(t, s, at.Add(181*time.Second), o, stableGoal())
	for _, seconds := range []int{211, 241} {
		next, err := Observe(s, Input{At: at.Add(time.Duration(seconds) * time.Second), Ready: true, Generation: 1, Continuity: 1, Observation: &o, Stable: stableGoal(), AssessmentOnly: true})
		require.NoError(t, err)
		s = next
		require.True(t, hasCause(s, CauseStalled))
	}
	s = observeTest(t, s, at.Add(271*time.Second), o, stableGoal())
	require.True(t, hasCause(s, CauseStalled))
	s = observeTest(t, s, at.Add(301*time.Second), o, stableGoal())
	require.False(t, hasCause(s, CauseStalled))
}

// TestUnknownFactsAndInputMutationCannotEraseHealth checks nullable source facts
// and detached baselines rather than converting unknown precision to zero.
func TestUnknownFactsAndInputMutationCannotEraseHealth(t *testing.T) {
	at := time.Date(2026, 11, 16, 12, 40, 0, 0, time.UTC)
	o := healthObservation(40, 1)
	s := observeTest(t, State{}, at, o, stableGoal())
	*o.Match.Clock.Minute = 1
	require.Equal(t, 40, *s.Match.Clock.Minute)
	o = healthObservation(40, 1)
	o.Match.Score = football.Score{}
	o.Match.Clock = football.Clock{}
	o.Match.Phase = football.PhaseUnknown
	o.Inventory.State = football.InventoryUnavailable
	o.Inventory.Incidents = nil
	s = observeTest(t, s, at.Add(30*time.Second), o, stableGoal())
	require.Equal(t, providerintegrity.PolicyPositiveOnly, s.Policy())
	require.Equal(t, 1, *s.Match.Score.Home)
	require.Equal(t, 40, *s.Match.Clock.Minute)
}

// TestHealthValidationRejectsCorruption permits only a genuinely empty initial
// state and known bounded versions, lineage and source identities.
func TestHealthValidationRejectsCorruption(t *testing.T) {
	require.NoError(t, (State{}).Validate())
	require.Error(t, (State{Known: true}).Validate())
	at := time.Date(2026, 11, 16, 12, 40, 0, 0, time.UTC)
	o := healthObservation(40, 1)
	s := observeTest(t, State{}, at, o, nil)
	bad := s
	bad.Version = 99
	require.Error(t, bad.Validate())
	_, err := Observe(s, Input{At: at.Add(-time.Second), Ready: true, Generation: 1, Continuity: 1, Observation: &o})
	require.Error(t, err)
	bad = s
	bad.Causes = []Cause{{Kind: "invented", Since: at}}
	require.Error(t, bad.Validate())
}
