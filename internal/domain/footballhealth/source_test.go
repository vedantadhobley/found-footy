// Source-wide health tests require distinct authority onsets and actual peer evidence rather than one stream's message rate.
package footballhealth

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/vedantadhobley/found-footy/internal/domain/providerintegrity"
)

// coverageState supplies a current ready fixture without using network or scheduler state.
func coverageState(t *testing.T, at time.Time, conflict bool) State {
	t.Helper()
	o := healthObservation(40, 1)
	s := observeTest(t, State{}, at, o, stableGoal())
	if conflict {
		s.Causes = []Cause{{Kind: CauseMissing, Since: at, Baseline: cloneMatch(&o.Match), Missing: stableGoal()}}
	}
	return s
}

// sourceRound makes the advanced/error contract explicit in deterministic tests.
func sourceRound(t *testing.T, previous SourceState, at time.Time, coverage []Coverage) SourceState {
	t.Helper()
	for i := range coverage {
		if coverage[i].Ready && coverage[i].AcceptedAt.IsZero() {
			coverage[i].AcceptedAt = coverage[i].State.LastAt
		}
	}
	next, advanced, err := AssessSource(previous, at, coverage)
	require.NoError(t, err)
	require.True(t, advanced)
	require.NoError(t, next.Validate())
	return next
}

// TestSourceCorrelationRequiresDistinctFixturesAndSpacedRounds ignores packet
// floods, preserves generation during repeated restrictions and separates peers.
func TestSourceCorrelationRequiresDistinctFixturesAndSpacedRounds(t *testing.T) {
	at := time.Date(2026, 11, 16, 12, 40, 0, 0, time.UTC)
	coverage := []Coverage{{FixtureID: 1, Epoch: 1, Ready: true, State: coverageState(t, at, true)}}
	s := sourceRound(t, SourceState{}, at, coverage)
	require.Equal(t, providerintegrity.PolicyTrusted, s.Policy)
	for i := 1; i < 30; i++ {
		next, advanced, err := AssessSource(s, at.Add(time.Duration(i)*time.Second), coverage)
		require.NoError(t, err)
		require.False(t, advanced)
		require.Equal(t, s, next)
	}
	coverage = append(coverage, Coverage{FixtureID: 2, Epoch: 1, Ready: true, State: coverageState(t, at.Add(30*time.Second), true)})
	s = sourceRound(t, s, at.Add(30*time.Second), coverage)
	require.Equal(t, providerintegrity.PolicyPositiveOnly, s.Policy)
	require.EqualValues(t, 1, s.Generation)
	require.Equal(t, 2, s.Requested)
	require.Equal(t, 2, s.Ready)
	_, _, err := AssessSource(s, at.Add(time.Minute), []Coverage{{FixtureID: 1, Epoch: 1}, {FixtureID: 1, Epoch: 2}})
	require.Error(t, err)
}

// TestSourceRecoveryRequiresIndependentDocuments retains fixture-local
// causes while expired topics and partial finals no longer deadlock recovery.
func TestSourceRecoveryRequiresIndependentDocuments(t *testing.T) {
	at := time.Date(2026, 11, 16, 12, 40, 0, 0, time.UTC)
	coverage := []Coverage{{FixtureID: 1, Epoch: 1, Ready: true, State: coverageState(t, at, true)}, {FixtureID: 2, Epoch: 1, Ready: true, State: coverageState(t, at, true)}}
	s := sourceRound(t, SourceState{}, at, coverage)
	coverage = append(coverage,
		Coverage{FixtureID: 3, Epoch: 1, TerminalEpisode: true},
		Coverage{FixtureID: 4, Epoch: 1, Ready: true},
		Coverage{FixtureID: 5, Epoch: 1, Ready: true, TerminalEpisode: true})
	for i := 1; i <= 3; i++ {
		now := at.Add(time.Duration(i) * 30 * time.Second)
		for _, j := range []int{0, 1, 3, 4} {
			coverage[j].State = coverageState(t, now, false)
			coverage[j].AcceptedAt = now
			coverage[j].DocumentAt = now
		}
		coverage[1].DocumentAt = at // only heartbeats since the incident
		coverage[3].State.Complete = false
		s = sourceRound(t, s, now, coverage)
		require.Equal(t, providerintegrity.PolicyPositiveOnly, s.Policy)
		require.Empty(t, s.Probes)
	}
	for i := 4; i <= 6; i++ {
		now := at.Add(time.Duration(i) * 30 * time.Second)
		for _, j := range []int{0, 1, 3, 4} {
			coverage[j].State = coverageState(t, now, j == 1)
			coverage[j].AcceptedAt = now
			coverage[j].DocumentAt = now
			if j == 1 {
				coverage[j].State.Causes[0].Since = at
			}
		}
		s = sourceRound(t, s, now, coverage)
		if i < 6 {
			require.Len(t, s.Probes, i-3)
			require.Equal(t, 2, s.Probes[0].Witnesses)
		}
	}
	require.Equal(t, providerintegrity.PolicyTrusted, s.Policy)
	require.EqualValues(t, 2, s.Generation)
	require.Equal(t, providerintegrity.PolicyPositiveOnly, coverage[1].State.Policy(), "old fixture-local causes stay independent of provider recovery")
}

// TestRecoveryCannotReusePacketsOrIgnoreLiveOutages exercises an expired
// topic returning to live status, stale probes and new cross-match conflicts.
func TestRecoveryCannotReusePacketsOrIgnoreLiveOutages(t *testing.T) {
	at := time.Date(2026, 12, 17, 20, 0, 0, 0, time.UTC)
	s := SourceState{Version: Version, Generation: 1, Policy: providerintegrity.PolicyPositiveOnly,
		LastAt: at, IncidentAt: at, Probes: []Probe{{At: at}}}
	step := func(i int, fresh, terminal, conflict bool) {
		now := at.Add(time.Duration(i) * RoundInterval)
		doc := now
		if !fresh {
			doc = now.Add(-RoundInterval)
		}
		s = sourceRound(t, s, now, []Coverage{
			{FixtureID: 1, Epoch: 1, Ready: true, AcceptedAt: now, DocumentAt: doc, State: coverageState(t, now, false)},
			{FixtureID: 2, Epoch: 1, Ready: true, AcceptedAt: now, DocumentAt: doc, State: coverageState(t, now, false)},
			{FixtureID: 3, Epoch: 1, TerminalEpisode: terminal},
			{FixtureID: 4, Epoch: 1, Ready: true, AcceptedAt: now, DocumentAt: doc, State: coverageState(t, now, conflict)},
		})
		require.Equal(t, providerintegrity.PolicyPositiveOnly, s.Policy)
	}
	step(1, true, true, false)
	require.Len(t, s.Probes, 1, "legacy probe is discarded")
	step(2, false, true, false)
	require.Len(t, s.Probes, 1, "same document cannot vote again")
	step(3, true, false, false)
	require.Empty(t, s.Probes, "unavailable nonterminal reader")
	step(4, true, true, false)
	step(5, true, true, true)
	require.Empty(t, s.Probes, "new conflict")
	step(6, true, true, false)
	step(10, true, true, false)
	require.Len(t, s.Probes, 1, "expired sequence")
}

// TestAbandonedClockCannotHoldRecovery distinguishes a lingering 90+5
// warning from a recently resumed match or an unrelated connectivity gap.
func TestAbandonedClockCannotHoldRecovery(t *testing.T) {
	at := time.Date(2026, 12, 16, 20, 0, 0, 0, time.UTC)
	c := Coverage{FixtureID: 1, Epoch: 1, State: coverageState(t, at, false)}
	require.True(t, c.blocksRecovery(at.Add(24*time.Hour)), "age alone is not proof")
	c.State.Causes = []Cause{{Kind: CauseBoundary, Since: at, Baseline: cloneMatch(c.State.Match)}}
	require.True(t, c.blocksRecovery(at.Add(isolatedStallAge-time.Second)))
	require.False(t, c.blocksRecovery(at.Add(isolatedStallAge)))
	require.False(t, c.recoveryWitness(at.Add(isolatedStallAge), at))
	c.State.ProgressAt = at.Add(isolatedStallAge)
	require.True(t, c.blocksRecovery(at.Add(isolatedStallAge)))
}

// TestSourceMissingCoverageAndStallsDoNotFabricateRecovery keeps empty/initial
// readers explicit and clock-stall scope local rather than global integrity.
func TestSourceMissingCoverageAndStallsDoNotFabricateRecovery(t *testing.T) {
	at := time.Date(2026, 11, 16, 12, 40, 0, 0, time.UTC)
	coverage := []Coverage{{FixtureID: 1, Epoch: 1, Ready: true, State: coverageState(t, at, true)}, {FixtureID: 2, Epoch: 1, Ready: true, State: coverageState(t, at, true)}}
	s := sourceRound(t, SourceState{}, at, coverage)
	for i := 1; i <= 3; i++ {
		s = sourceRound(t, s, at.Add(time.Duration(i)*30*time.Second), []Coverage{{FixtureID: 1, Epoch: 1}})
	}
	require.Equal(t, providerintegrity.PolicyPositiveOnly, s.Policy)
	require.Zero(t, s.Ready)
	for i := range coverage {
		coverage[i].State = coverageState(t, at, false)
		coverage[i].State.Causes = []Cause{{Kind: CauseStalled, Since: at, Baseline: cloneMatch(coverage[i].State.Match)}}
	}
	s = sourceRound(t, SourceState{}, at, coverage)
	require.Equal(t, providerintegrity.PolicyTrusted, s.Policy)
	require.Empty(t, s.Recent)
	_, _, err := AssessSource(SourceState{Version: 99}, at, coverage)
	require.Error(t, err)
	require.NoError(t, (SourceState{}).Validate())
}

// TestOldAuthorityCannotCorrelateWithItsSuccessor removes obsolete scope before
// evaluating current coverage, rather than counting one fixture twice.
func TestOldAuthorityCannotCorrelateWithItsSuccessor(t *testing.T) {
	at := time.Date(2026, 11, 16, 12, 40, 0, 0, time.UTC)
	s := sourceRound(t, SourceState{}, at, []Coverage{{FixtureID: 1, Epoch: 1, Ready: true, State: coverageState(t, at, true)}})
	s = sourceRound(t, s, at.Add(30*time.Second), []Coverage{{FixtureID: 1, Epoch: 2, Ready: true, State: coverageState(t, at.Add(30*time.Second), true)}})
	require.Equal(t, providerintegrity.PolicyTrusted, s.Policy)
	require.Len(t, s.Recent, 1)
	require.EqualValues(t, 2, s.Recent[0].Epoch)
}
